import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { alreadyThereText } from "../phonemodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { confirmationWire } from "../testing/confirmkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createPhoneSection } from "./phonesettings.ts";

const page = installPage();

const goodKey = (JSON.parse(readFileSync(new URL("../../../domain/testdata/phone_keys.json", import.meta.url), "utf8")) as { line: string }[])[1].line;
const host = { port: 52000, command: "/Users/alex/.scv/bin/phone-gate" };

type Answer = { status: number; body: unknown };

function open(commands: (type: string) => Answer, snapshot: Answer = { status: 200, body: host }) {
  page.reset({
    "/api/v1/snapshot/phone-host": () => snapshot,
    "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 1, open: [], recent: [] } }),
    "/api/v1/commands": () => commands(JSON.parse(page.calls.at(-1)!.body).type),
  });
  const store = new Store();
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const shelf = new TestElement("div", page.fake);
  shelf.setAttribute("id", "toasts");
  const shown: string[] = [];
  const append = shelf.append.bind(shelf);
  shelf.append = (...nodes: Parameters<typeof append>) => {
    for (const node of nodes) shown.push((node as TestElement).find("p")[0].textContent);
    return append(...nodes);
  };
  page.body.append(shelf);
  const section = createPhoneSection(store);
  page.body.append(section.node);
  const node = section.node as unknown as TestElement;
  return {
    section: { node },
    shelf: { shown },
    field: node.find("textarea")[0] as TestElement & { value: string },
    add: node.find("button").find((button) => button.textContent === "Add this phone")! as TestElement & { disabled: boolean },
    problem: node.find("p").find((paragraph) => paragraph.className === "field-error")!,
    form: node.find("form")[0],
  };
}

const parkedAdd = (type: string): Answer =>
  type === "phone.authorize_key"
    ? { status: 202, body: { accepted: false, code: "confirmation_required", confirmation: confirmationWire({ command: "phone.authorize_key", text: "Add this line to ~/.ssh/authorized_keys." }) } }
    : { status: 200, body: { accepted: true, result: { added: true } } };

const later = async () => {
  await page.settle();
  await new Promise((resolve) => setTimeout(resolve, 60));
};

const allow = () => page.body.find("dialog")[0].find("button").find((node) => node.textContent === "Allow")!;

test("the section has a labelled field, an Add this phone button that waits for a key, and says nothing about an empty field", () => {
  const { field, add, problem, section } = open(parkedAdd);
  assert.equal(section.node.getAttribute("aria-labelledby"), "settings-phone");
  assert.equal(section.node.find("h2")[0].textContent, "Phone");
  assert.ok(section.node.textContent.includes("Remote Login must be on"));
  assert.equal(section.node.find("label")[0].textContent, "Paste the phone's key");
  assert.equal(section.node.find("label")[0].getAttribute("for"), field.id);
  assert.equal(add.disabled, true);
  assert.equal(problem.hidden, true);
});

test("a key that cannot be right shows what is wrong beside the field and keeps the button off, and a good key turns it on", () => {
  const { field, add, problem } = open(parkedAdd);
  field.value = "ssh-ed25519 AAAA";
  field.fire("input");
  assert.equal(problem.textContent, "The key must start with ecdsa-sha2-nistp256.");
  assert.equal(problem.hidden, false);
  assert.equal(field.getAttribute("aria-invalid"), "true");
  assert.equal(field.getAttribute("aria-describedby")?.includes(problem.id), true);
  assert.equal(add.disabled, true);
  field.value = `  ${goodKey}\n`;
  field.fire("input");
  assert.equal(problem.hidden, true);
  assert.equal(field.getAttribute("aria-invalid"), null);
  assert.equal(add.disabled, false);
});

test("Add this phone sends the key with the port and command the engine gave, opens the engine's confirmation, and says Added once when it is allowed", async () => {
  const { field, add, form, shelf } = open(parkedAdd);
  field.value = `${goodKey}\n`;
  field.fire("input");
  form.fire("submit");
  await page.settle();
  assert.equal(page.calls[0].path, "/api/v1/snapshot/phone-host");
  const sent = JSON.parse(page.commands()[0].body);
  assert.deepEqual(sent, { type: "phone.authorize_key", payload: { public_key: goodKey, port: host.port, command: host.command } });
  const dialog = page.body.find("dialog")[0];
  assert.ok(dialog.textContent.includes("Add this line to ~/.ssh/authorized_keys."));
  assert.equal(add.disabled, true);
  allow().fire("click");
  await later();
  assert.equal(JSON.parse(page.commands()[1].body).type, "confirmation.decide");
  assert.deepEqual(shelf.shown, ["Phone added."]);
  assert.equal(page.region.textContent, "Phone added.");
  assert.equal(field.value, "");
  assert.equal(add.disabled, true);
});

test("a key that was already there says so, with the specific reason it may still not connect", async () => {
  const { field, form, shelf } = open((type) => (type === "phone.authorize_key" ? parkedAdd(type) : { status: 200, body: { accepted: true, result: { added: false } } }));
  field.value = goodKey;
  field.fire("input");
  form.fire("submit");
  await page.settle();
  allow().fire("click");
  await later();
  assert.deepEqual(shelf.shown, [alreadyThereText]);
  assert.equal(page.body.find("div").find((node) => node.className === "toast")?.getAttribute("data-tone"), "info");
});

test("denying the confirmation says nothing and leaves the key in the field", async () => {
  const { field, add, form, shelf } = open((type) => (type === "phone.authorize_key" ? parkedAdd(type) : { status: 200, body: { accepted: true, result: {} } }));
  field.value = goodKey;
  field.fire("input");
  form.fire("submit");
  await page.settle();
  page.body.find("dialog")[0].find("button").find((node) => node.textContent === "Deny")!.fire("click");
  await page.settle();
  assert.deepEqual(shelf.shown, []);
  assert.equal(field.value, goodKey);
  assert.equal(add.disabled, false);
});

test("a refusal shows the engine's sentence beside the button, keeps the key, does not mark the key invalid and adds no toast", async () => {
  const { field, add, problem, form, shelf } = open(() => ({ status: 409, body: { error: { code: "conflict", message: "The engine's address changed, nothing was written." } } }));
  field.value = goodKey;
  field.fire("input");
  form.fire("submit");
  await page.settle();
  assert.equal(problem.textContent, "The engine's address changed, nothing was written.");
  assert.equal(problem.hidden, false);
  assert.equal(page.region.textContent, "The engine's address changed, nothing was written.");
  assert.equal(field.getAttribute("aria-invalid"), null);
  assert.deepEqual(shelf.shown, []);
  assert.equal(field.value, goodKey);
  assert.equal(add.disabled, false);
});

test("after an Allow the engine refused, closing the card shows its sentence beside the button, and the next try opens a new card under a new key", async () => {
  const refusal = "~/.ssh has mode 0775 and group or others can write it; run chmod go-w on it and try again.";
  const { field, problem, form } = open((type) => (type === "phone.authorize_key" ? parkedAdd(type) : { status: 409, body: { error: { code: "conflict", message: refusal } } }));
  field.value = goodKey;
  field.fire("input");
  form.fire("submit");
  await page.settle();
  allow().fire("click");
  await later();
  const dialog = page.body.find("dialog")[0];
  assert.ok(dialog.textContent.includes(refusal));
  (dialog as unknown as { close: () => void }).close();
  await later();
  assert.equal(problem.textContent, refusal);
  assert.equal(problem.hidden, false);
  assert.equal(field.getAttribute("aria-invalid"), null);
  assert.equal(field.value, goodKey);
  form.fire("submit");
  await page.settle();
  const adds = page.commands().filter((call) => JSON.parse(call.body).type === "phone.authorize_key");
  assert.equal(adds.length, 2);
  assert.notEqual(adds[1].key, adds[0].key);
  assert.equal(page.body.find("dialog").length, 1);
});

test("a failed read of the engine's address shows its sentence and sends no command", async () => {
  const { field, problem, form } = open(parkedAdd, { status: 500, body: { error: { code: "internal", message: "The phone address could not be read." } } });
  field.value = goodKey;
  field.fire("input");
  form.fire("submit");
  await page.settle();
  assert.equal(problem.textContent, "The phone address could not be read.");
  assert.equal(field.getAttribute("aria-invalid"), null);
  assert.equal(page.commands().length, 0);
});
