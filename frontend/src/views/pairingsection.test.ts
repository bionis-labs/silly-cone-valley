import assert from "node:assert/strict";
import { test } from "node:test";

import type { PairingWire } from "../pairingmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { confirmationWire } from "../testing/confirmkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createPhoneSection } from "./phonesettings.ts";

const page = installPage();

const host = { port: 52000, command: "/Users/alex/.scv/bin/phone-gate" };
const deadline = () => new Date(Date.now() + 161_000).toISOString();
const wire = (extra: Partial<PairingWire> = {}): PairingWire => ({ state: "off", session: "", code: "", port: 0, deadline: "", reason: "", peer: "", ...extra });
const listening = (extra: Partial<PairingWire> = {}) => wire({ state: "listening", session: "s1", port: 22822, deadline: deadline(), ...extra });

type Rig = {
  node: TestElement;
  said: string[];
  cleared: unknown[];
  snapshot: { current: PairingWire };
  stop: () => void;
  load: () => Promise<void>;
  button: (label: string) => (TestElement & { disabled: boolean }) | undefined;
  paragraph: (className: string) => TestElement | undefined;
  commands: () => string[];
  reads: () => number;
};

function open(start: PairingWire = wire(), answers: Record<string, () => { status: number; body: unknown }> = {}): Rig {
  const snapshot = { current: start };
  page.reset({
    "/api/v1/snapshot/phone-pairing": () => ({ status: 200, body: snapshot.current }),
    "/api/v1/snapshot/phone-host": () => ({ status: 200, body: host }),
    "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 1, open: [], recent: [] } }),
    "/api/v1/commands": () => {
      const type = JSON.parse(page.calls.at(-1)!.body).type as string;
      return (answers[type] ?? (() => ({ status: 200, body: { accepted: true, result: snapshot.current } })))();
    },
  });
  const said: string[] = [];
  let latest = "";
  Object.defineProperty(page.region, "textContent", {
    configurable: true,
    get: () => latest,
    set: (value: string) => {
      latest = value;
      if (value !== "") said.push(value);
    },
  });
  const cleared: unknown[] = [];
  (globalThis as unknown as { window: { clearInterval: (id: unknown) => void } }).window.clearInterval = (id) => void cleared.push(id);
  const store = new Store();
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const shelf = new TestElement("div", page.fake);
  shelf.setAttribute("id", "toasts");
  page.body.append(shelf);
  const section = createPhoneSection(store);
  page.body.append(section.node);
  const node = section.node as unknown as TestElement;
  void section.load();
  return {
    node,
    said,
    cleared,
    snapshot,
    stop: section.stop,
    load: section.load,
    button: (label) => node.find("button").find((candidate) => candidate.textContent === label && !candidate.hidden) as (TestElement & { disabled: boolean }) | undefined,
    paragraph: (className) => node.find("p").find((candidate) => candidate.className.split(" ").includes(className) && !candidate.hidden),
    commands: () => page.commands().map((call) => JSON.parse(call.body).type as string),
    reads: () => page.calls.filter((call) => call.path === "/api/v1/snapshot/phone-pairing").length,
  };
}

const later = async () => {
  await page.settle();
  await new Promise((resolve) => setTimeout(resolve, 60));
};

test("a closed window shows Pair a phone above the paste form, which is still there", async () => {
  const rig = open();
  await later();
  const headings = rig.node.find("h3").map((heading) => heading.textContent);
  assert.deepEqual(headings, ["Pair with a number", "Paste its key"]);
  assert.ok(rig.button("Pair a phone"));
  assert.equal(rig.button("Cancel"), undefined);
  assert.equal(rig.button("It matches"), undefined);
  assert.ok(rig.button("Add this phone"), "the paste flow stays");
  assert.ok(rig.node.find("textarea")[0], "and so does its field");
  const all = rig.node.find("*");
  assert.ok(all.indexOf(rig.node.find("h3")[0]) < all.indexOf(rig.node.find("textarea")[0]), "the block is above the form");
  assert.equal(page.intervals.length, 0, "nothing polls while the window is closed");
});

test("Pair a phone sends phone.pair_start, shows the waiting line with the port and a countdown, and starts one poll a second", async () => {
  const rig = open();
  rig.snapshot.current = listening();
  rig.button("Pair a phone")!.click();
  await later();
  assert.deepEqual(rig.commands(), ["phone.pair_start"]);
  assert.deepEqual(JSON.parse(page.commands()[0].body).payload, {});
  assert.equal(rig.paragraph("pair-status")!.textContent, "Waiting for your phone on port 22822.");
  assert.match(rig.paragraph("pair-left")!.textContent, /^Closes in 2:4\d$/);
  assert.equal(rig.button("Pair a phone"), undefined);
  assert.ok(rig.button("Cancel"));
  assert.equal(rig.button("It matches")?.disabled ?? true, true);
  assert.equal(page.intervals.length, 1);
  assert.deepEqual(rig.said, ["Waiting for your phone on port 22822."]);
});

test("the number is two groups of three, spoken in digits, and It matches stays off until the phone confirmed", async () => {
  const rig = open(listening());
  await later();
  rig.snapshot.current = listening({ state: "codeReady", code: "482913" });
  await page.refresh();
  await later();
  const code = rig.paragraph("pair-code")!;
  assert.deepEqual(code.find("span").filter((span) => span.getAttribute("aria-hidden") === "true").map((span) => span.textContent), ["482", "913"]);
  assert.equal(code.find("span").find((span) => span.className === "visually-hidden")!.textContent, "4 8 2 9 1 3");
  assert.equal(rig.paragraph("pair-status")!.textContent, "Check that your phone shows the same number.");
  assert.equal(rig.button("It matches")!.disabled, true);

  rig.snapshot.current = listening({ state: "phoneConfirmed", code: "482913" });
  await page.refresh();
  await later();
  assert.equal(rig.button("It matches")!.disabled, false);
});

test("each phase is announced once however many times it is read", async () => {
  const rig = open(listening());
  await later();
  for (const next of [listening({ state: "offered", peer: "192.168.1.20:51000" }), listening({ state: "codeReady", code: "482913" }), listening({ state: "phoneConfirmed", code: "482913" })]) {
    rig.snapshot.current = next;
    await page.refresh();
    await later();
    await page.refresh();
    await later();
  }
  assert.deepEqual(rig.said, [
    "A phone at 192.168.1.20:51000 connected. Waiting for its number.",
    "The number is 4 8 2 9 1 3. Check that your phone shows the same number.",
    "Your phone says the numbers match.",
  ]);
});

test("a window that was already open when the page loaded shows at once, says nothing and polls", async () => {
  const rig = open(listening({ state: "codeReady", code: "482913" }));
  await later();
  assert.equal(rig.paragraph("pair-code")!.find("span")[0].textContent, "482");
  assert.deepEqual(rig.said, []);
  assert.equal(page.intervals.length, 1);
});

test("the poll stops when the window closes, and the closing sentence is shown and announced once", async () => {
  const rig = open(listening());
  await later();
  const reads = rig.reads();
  rig.snapshot.current = wire({ state: "closed", session: "s1", reason: "A device connected and left before the numbers were compared. Nothing was added. If this repeats, add the key by hand." });
  await page.refresh();
  await later();
  assert.equal(rig.paragraph("pair-status")!.textContent, rig.snapshot.current.reason);
  assert.ok(rig.button("Pair a phone"));
  assert.equal(rig.cleared.length, 1);
  assert.deepEqual(rig.said, [rig.snapshot.current.reason]);
  await page.refresh();
  await later();
  assert.equal(rig.reads(), reads + 1, "no read after it closed");
});

test("It matches sends phone.pair_allow with the session, the number and the engine's address, opens the card, and says the result once", async () => {
  const rig = open(listening({ state: "phoneConfirmed", code: "482913" }), {
    "phone.pair_allow": () => ({ status: 202, body: { accepted: false, code: "confirmation_required", confirmation: confirmationWire({ command: "phone.pair_allow", text: "Allow only if the phone shows 482 913." }) } }),
    "confirmation.decide": () => ({ status: 200, body: { accepted: true, result: { added: true } } }),
  });
  await later();
  rig.button("It matches")!.click();
  await later();
  const sent = page.commands().find((call) => JSON.parse(call.body).type === "phone.pair_allow")!;
  assert.deepEqual(JSON.parse(sent.body).payload, { session: "s1", code: "482913", port: host.port, command: host.command });
  const dialog = page.body.find("dialog")[0];
  assert.ok(dialog.textContent.includes("Allow only if the phone shows 482 913."));
  dialog.find("button").find((node) => node.textContent === "Allow")!.click();
  await later();
  assert.equal(rig.said.filter((text) => text === "Phone added.").length, 1);
});

test("a refusal of the allow shows the engine's sentence beside the button", async () => {
  const refusal = "Pairing closed before you decided.";
  const rig = open(listening({ state: "phoneConfirmed", code: "482913" }), { "phone.pair_allow": () => ({ status: 409, body: { error: { code: "conflict", message: refusal } } }) });
  await later();
  rig.button("It matches")!.click();
  await later();
  const problem = rig.paragraph("pair-problem")!;
  assert.equal(problem.textContent, refusal);
  assert.equal(problem.hidden, false);
});

test("a refused start shows the engine's sentence and opens no poll", async () => {
  const refusal = "Remote Login is off. Turn it on in System Settings, General, Sharing.";
  const rig = open(wire(), { "phone.pair_start": () => ({ status: 409, body: { error: { code: "conflict", message: refusal } } }) });
  await later();
  rig.button("Pair a phone")!.click();
  await later();
  assert.equal(rig.paragraph("pair-problem")!.textContent, refusal);
  assert.equal(page.intervals.length, 0);
  assert.ok(rig.button("Pair a phone"));
});

test("Cancel sends phone.pair_cancel and shows what the engine says", async () => {
  const rig = open(listening());
  await later();
  rig.snapshot.current = wire({ state: "closed", session: "s1", reason: "Pairing was cancelled. Nothing was added." });
  rig.button("Cancel")!.click();
  await later();
  assert.ok(rig.commands().includes("phone.pair_cancel"));
  assert.equal(rig.paragraph("pair-status")!.textContent, "Pairing was cancelled. Nothing was added.");
  assert.ok(rig.button("Pair a phone"));
});

test("leaving the page stops the poll", async () => {
  const rig = open(listening());
  await later();
  rig.stop();
  assert.equal(rig.cleared.length, 1);
  const reads = rig.reads();
  await page.refresh();
  await later();
  assert.equal(rig.reads(), reads);
});
