import assert from "node:assert/strict";
import { test } from "node:test";

import type { PairedPhone } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { confirmationWire } from "../testing/confirmkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createPairedPhones } from "./pairedphones.ts";

const page = installPage();

const alex: PairedPhone = { fingerprint: "SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG", comment: "alex-phone" };
const bare: PairedPhone = { fingerprint: "SHA256:ZYXWVUTSRQPONMLKJIHGFEDCBA9876543210zyxwvut", comment: "" };

type Rig = {
  node: TestElement;
  phones: { current: PairedPhone[] };
  load: () => Promise<void>;
  rows: () => TestElement[];
  trash: (name: string) => TestElement;
  commands: () => { type: string; payload: unknown }[];
};

function open(start: PairedPhone[], answers: Record<string, () => { status: number; body: unknown }> = {}): Rig {
  const phones = { current: start };
  page.reset({
    "/api/v1/snapshot/phones": () => ({ status: 200, body: { phones: phones.current } }),
    "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 1, open: [], recent: [] } }),
    "/api/v1/commands": () => {
      const type = JSON.parse(page.calls.at(-1)!.body).type as string;
      return (answers[type] ?? (() => ({ status: 200, body: { accepted: true, result: { removed: 1 } } })))();
    },
  });
  const store = new Store();
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const shelf = new TestElement("div", page.fake);
  shelf.setAttribute("id", "toasts");
  page.body.append(shelf);
  const view = createPairedPhones(store);
  page.body.append(view.node);
  const node = view.node as unknown as TestElement;
  return {
    node,
    phones,
    load: view.load,
    rows: () => node.find("li"),
    trash: (name) => node.find("button").find((button) => button.getAttribute("aria-label") === `Remove ${name}`)!,
    commands: () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: unknown }),
  };
}

const later = async () => {
  await page.settle();
  await new Promise((resolve) => setTimeout(resolve, 60));
};

test("with no phones paired the section says so and lists nothing", async () => {
  const rig = open([]);
  await rig.load();
  await later();
  assert.equal(rig.node.find("h3")[0].textContent, "Paired phones");
  assert.ok(rig.node.find("p").some((line) => line.textContent === "No phones paired." && !line.hidden));
  assert.equal(rig.rows().length, 0);
});

test("a paired phone is one row with its comment, a short fingerprint and a trash button", async () => {
  const rig = open([alex, bare]);
  await rig.load();
  await later();
  assert.equal(rig.rows().length, 2);
  assert.deepEqual(rig.rows()[0].find("span").map((span) => span.textContent), ["alex-phone", "SHA256:abcdefghijk…"]);
  assert.equal(rig.rows()[1].find("span")[0].textContent, "Phone");
  assert.ok(rig.trash("alex-phone"));
  assert.ok(rig.trash("Phone"));
  assert.ok(!rig.node.find("p").some((line) => line.textContent === "No phones paired." && !line.hidden));
});

test("the trash sends phone.remove with the fingerprint, opens the owner's card, and after Allow drops the row and says so once", async () => {
  const rig = open([alex], {
    "phone.remove": () => ({ status: 202, body: { accepted: false, code: "confirmation_required", confirmation: confirmationWire({ command: "phone.remove", text: "This removes a phone's key." }) } }),
    "confirmation.decide": () => ({ status: 200, body: { accepted: true, result: { removed: 1 } } }),
  });
  await rig.load();
  await later();
  rig.trash("alex-phone").click();
  await later();
  const sent = rig.commands().find((call) => call.type === "phone.remove")!;
  assert.deepEqual(sent.payload, { fingerprint: alex.fingerprint });
  const dialog = page.body.find("dialog")[0];
  assert.ok(dialog.textContent.includes("This removes a phone's key."));
  rig.phones.current = [];
  dialog.find("button").find((node) => node.textContent === "Allow")!.click();
  await later();
  assert.equal(rig.rows().length, 0);
  assert.equal(page.region.textContent, "Removed alex-phone.");
});

test("denying the card keeps the phone listed", async () => {
  const rig = open([alex], {
    "phone.remove": () => ({ status: 202, body: { accepted: false, code: "confirmation_required", confirmation: confirmationWire({ command: "phone.remove", text: "This removes a phone's key." }) } }),
    "confirmation.decide": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  await rig.load();
  await later();
  rig.trash("alex-phone").click();
  await later();
  page.body.find("dialog")[0].find("button").find((node) => node.textContent === "Deny")!.click();
  await later();
  assert.equal(rig.rows().length, 1);
});

test("a refusal of the removal shows the engine's sentence beside the list", async () => {
  const refusal = "No paired phone has that key.";
  const rig = open([alex], { "phone.remove": () => ({ status: 409, body: { error: { code: "conflict", message: refusal } } }) });
  await rig.load();
  await later();
  rig.trash("alex-phone").click();
  await later();
  const problem = rig.node.find("p").find((line) => line.className.split(" ").includes("field-error"))!;
  assert.equal(problem.textContent, refusal);
  assert.equal(problem.hidden, false);
});

test("a list that cannot be read says why and keeps the section usable", async () => {
  page.reset({ "/api/v1/snapshot/phones": () => ({ status: 500, body: { error: { code: "internal", message: "The key file is over 1 MiB." } } }) });
  const store = new Store();
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const view = createPairedPhones(store);
  page.body.append(view.node);
  await view.load();
  await later();
  const problem = (view.node as unknown as TestElement).find("p").find((line) => line.className.split(" ").includes("field-error"))!;
  assert.equal(problem.hidden, false);
  assert.notEqual(problem.textContent, "");
});
