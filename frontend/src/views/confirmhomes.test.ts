import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Thread } from "../api.ts";
import { parseConfirmationList } from "../confirmmodel.ts";
import { deskLine, floorOf } from "../floormodel.ts";
import { needsOf } from "../notifymodel.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { confirmationWire } from "../testing/confirmkit.ts";
import { approval, boardOf, deskOf, inputOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";
import { mountPersona } from "./persona.ts";
import { mountQuestions } from "./questions.ts";

const page = installPage();

class QuietEventSource {
  static readonly CLOSED = 2;
  readyState = 1;
  addEventListener() {}
  close() {
    this.readyState = QuietEventSource.CLOSED;
  }
}
(globalThis as unknown as { EventSource: typeof QuietEventSource }).EventSource = QuietEventSource;

const thread: Thread = { persona_id: "dinesh", role: "builder", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false, context_tokens: 0, context_window: 0, suggestions: [], items: [] };

const open = [
  confirmationWire({ id: "c1", command: "project.set_auto_approval", text: "Push the goal \"Add a cache\"." }),
  confirmationWire({ id: "c2", command: "approval.decide", text: "Dinesh asks to push.\nthe request", persona_id: "dinesh", approval_id: "ap1", requested_at: "2026-12-08T14:06:00Z" }),
];

function storeWith(list = { as_of_seq: 3, open, recent: [] as unknown[] }) {
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { goal: {}, note: "" } } }),
    "/api/v1/snapshot/confirmations": () => ({ status: 200, body: list }),
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: "dinesh", notes: [], log: [] } }),
    "/api/v1/snapshot/asks": () => ({ status: 200, body: { as_of_seq: 1, open: [], past_deadline: [], recent: [] } }),
  });
  const store = new Store();
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.confirmations = parseConfirmationList(list);
  return store;
}

const cardOf = (root: TestElement, id: string) => root.find("section").find((node) => node.getAttribute("data-confirmation") === id)!;
const button = (root: TestElement, text: string) => root.find("button").find((node) => node.textContent === text) as TestElement & { disabled: boolean };

test("the Inbox has a Confirm before it runs section with one full card per open request, oldest first", () => {
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);

  const title = root.byId("inbox-confirmations")!;
  assert.equal(title.textContent, "Confirm before it runs (2)");
  assert.equal(title.hidden, false);
  const cards = root.find("section").filter((node) => node.getAttribute("data-kind") === "confirmation");
  assert.deepEqual(cards.map((node) => node.getAttribute("data-confirmation")), ["c1", "c2"]);
  assert.equal(cards[0].className, "ask");
  assert.ok(cards[0].textContent.includes("Push the goal \"Add a cache\"."));
  assert.ok(cards[1].textContent.includes("asked by Dinesh"));
  assert.equal(root.find("div").find((node) => node.className.includes("empty-state"))!.hidden, true);
  stop();
});

test("allowing a card in the Inbox sends one decide, and the card leaves the list", async () => {
  const store = storeWith();
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { goal: {}, note: "" } } }),
    "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 9, open: [open[1]], recent: [{ ...open[0], state: "allowed", outcome: "ok" }] } }),
  });
  const root = new TestElement("section", page.fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);

  button(cardOf(root, "c1"), "Allow").fire("click");
  await page.settle();
  await new Promise((resolve) => setTimeout(resolve, 60));

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "confirmation.decide", payload: { confirmation_id: "c1", decision: "allow" } }]);
  assert.equal(root.find("section").filter((node) => node.getAttribute("data-confirmation") === "c1").length, 0);
  assert.equal(root.byId("inbox-confirmations")!.textContent, "Confirm before it runs (1)");
  stop();
});

test("with nothing waiting the section is hidden", () => {
  const store = storeWith({ as_of_seq: 1, open: [], recent: [] });
  const root = new TestElement("section", page.fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);
  assert.equal(root.byId("inbox-confirmations")!.hidden, true);
  stop();
});

test("a request with a persona is also in that persona's side panel, and one without is not", async () => {
  const store = storeWith();
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  const panel = host.find("aside").find((node) => node.className === "ask-panel")!;
  assert.equal(panel.hidden, false);
  assert.equal(host.byId("persona-asks-title")!.textContent, "Questions, plans and confirmations (1)");
  assert.deepEqual(panel.find("section").filter((node) => node.getAttribute("data-kind") === "confirmation").map((node) => node.getAttribute("data-confirmation")), ["c2"]);
  stop();
});

test("the questions page lists every open request under Confirm before it runs", () => {
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountQuestions(root as unknown as HTMLElement, store);

  assert.equal(root.byId("questions-confirmations")!.textContent, "Confirm before it runs (2)");
  assert.deepEqual(root.find("section").filter((node) => node.getAttribute("data-kind") === "confirmation").map((node) => node.getAttribute("data-confirmation")), ["c1", "c2"]);
  stop();
});

test("the store counts an open request as waiting and follows the stream's decided event", async () => {
  const store = storeWith();
  const before = store.waitingCount;
  assert.equal(store.openConfirmations.length, 2);
  assert.equal(store.confirmationsOf("dinesh").length, 1);
  page.reset({ "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 9, open: [open[0]], recent: [{ ...open[1], state: "denied" }] } }) });
  await store.refreshConfirmations();
  assert.equal(store.waitingCount, before - 1);
  assert.equal(store.confirmationById("c2")?.state, "denied");
});

test("an agent's push card counts once while its confirmation is open, and counts again as itself when the confirmation is denied", async () => {
  const store = storeWith();
  store.load(deskOf([run("r1", "dinesh", { approvals: [approval("ap1"), approval("ap2")] })]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(store.openCards.length, 2, "the Inbox still shows both cards");
  assert.equal(store.waitingCount, 3, "c1, c2 and ap2: ap1 is c2's");
  assert.deepEqual(needsOf(store).map((need) => need.key).sort(), ["approval:ap2", "confirmation:c1", "confirmation:c2"]);
  page.reset({ "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 9, open: [open[0]], recent: [{ ...open[1], state: "denied" }] } }) });
  await store.refreshConfirmations();
  assert.equal(store.waitingCount, 3, "c1, ap1 and ap2");
  assert.deepEqual(needsOf(store).map((need) => need.key).sort(), ["approval:ap1", "approval:ap2", "confirmation:c1"]);
});

test("on the Floor a push card waiting for its confirmation is one need of the desk and one in the count", () => {
  const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
  const list = parseConfirmationList({ as_of_seq: 1, open, recent: [] })!;
  const view = floorOf({ ...inputOf({ roster, runs: [run("r1", "dinesh", { approvals: [approval("ap1")] })] }), confirmations: list.open, pack: showPack });
  const dinesh = view.desks.find((desk) => desk.personaId === "dinesh")!;

  assert.deepEqual(dinesh.needs.map((need) => need.key), ["confirmation:c2"]);
  assert.equal(view.waiting, 2);
});

test("when the stream takes a card away before its decision comes back, the focus goes to the next card at once, and a later change does not move it", async () => {
  const store = storeWith({ as_of_seq: 3, open: [], recent: [] });
  const desk = (...ids: string[]) => store.load(deskOf([run("r1", "dinesh", { approvals: ids.map((id) => approval(id)) })]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  desk("ap1", "ap2");
  const root = new TestElement("section", page.fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);
  let release = () => {};
  page.gate = new Promise((resolve) => (release = resolve));

  const allowOnce = button(root, "Allow once");
  allowOnce.focus();
  allowOnce.fire("click");
  await page.settle();
  desk("ap2");
  release();
  await page.settle();
  assert.equal(page.fake.activeElement, root.byId("pick-ap2"), "the next card's pick, not nothing");

  const elsewhere = root.find("h1")[0];
  elsewhere.focus();
  desk("ap3");
  await page.settle();
  assert.equal(page.fake.activeElement, elsewhere, "a decision that came back late leaves no focus move behind");
  stop();
});

test("when the last card of the Inbox is decided, the focus goes to the first request still waiting for its confirmation, not to the page heading", async () => {
  const store = storeWith();
  const desk = (...ids: string[]) => store.load(deskOf([run("r1", "dinesh", { approvals: ids.map((id) => approval(id)) })]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  desk("ap5");
  const root = new TestElement("section", page.fake);
  page.body.append(root);
  const stop = mountInbox(root as unknown as HTMLElement, store);

  button(root, "Allow once").fire("click");
  await page.settle();
  desk();
  await page.settle();
  assert.ok(page.fake.activeElement === cardOf(root, "c1").find("h3")[0]);
  stop();
});

test("a request with a persona puts that desk in Needs you with its own line, and one without counts as waiting only", () => {
  const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
  const list = parseConfirmationList({ as_of_seq: 1, open, recent: [] })!;
  const view = floorOf({ ...inputOf({ roster }), confirmations: list.open, pack: showPack });
  const dinesh = view.desks.find((desk) => desk.personaId === "dinesh")!;

  assert.equal(dinesh.state.kind, "needs_you");
  assert.equal(deskLine(dinesh), "A request waits for your confirmation");
  assert.deepEqual(dinesh.needs.map((need) => need.key), ["confirmation:c2"]);
  assert.equal(view.waiting, 2);
  assert.deepEqual(view.you.map((need) => need.key), ["confirmation:c1"]);
});
