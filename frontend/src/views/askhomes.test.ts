import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Thread } from "../api.ts";
import { parseAskList, type AskList } from "../askmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";
import { mountPersona } from "./persona.ts";
import { mountQuestion, mountQuestions } from "./questions.ts";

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

type Wire = { as_of_seq: number; open: { id: string }[]; past_deadline: unknown[]; recent: unknown[] };
const wire = JSON.parse(readFileSync(new URL("../testdata/asks_wire.json", import.meta.url), "utf8")) as Wire;

const thread: Thread = {
  persona_id: "dinesh", role: "builder", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false, background: [],
  context_tokens: 0, context_window: 0, suggestions: [],
  items: [{ seq: 4, at: "2026-12-08T14:02:00Z", run_id: "run-7", message_id: "", text: "", kind: "ask", goal: null, task: null, ask: { id: "ask-db", kind: "question", title: "Database", state: "open" } }],
};

function storeWith(asks: Wire = wire) {
  const store = new Store();
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.setPersonas([
    { id: "dinesh", name: "Dinesh", role: "builder" },
    { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" },
    { id: "laurie", name: "Laurie", role: "researcher" },
    { id: "jared", name: "Jared", role: "pm" },
  ]);
  store.setCapabilities(["ask.answer", "ask.dismiss"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.asks = parseAskList(asks) as AskList;
  return store;
}

function reset(extra: Record<string, () => { status: number; body: unknown }> = {}) {
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: null } }),
    "/api/v1/snapshot/asks": () => ({ status: 200, body: { ...wire, as_of_seq: 500, open: wire.open.filter((ask) => ask.id !== "ask-db") } }),
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: "dinesh", notes: [], log: [] } }),
    ...extra,
  });
}

const headingsOf = (root: TestElement, tag: string) => root.find(tag).map((node) => node.textContent);
const button = (root: TestElement, text: string) => root.find("button").find((node) => node.textContent === text)!;
const dialogOf = (root: TestElement, id: string) => root.find("section").find((node) => node.getAttribute("data-ask") === id)!;

test("the Inbox lists the open questions and plans grouped by who asks, with counts, and the late ones apart", () => {
  reset();
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);

  assert.equal(root.byId("inbox-asks-title")!.textContent, "Questions and plans (4)");
  assert.deepEqual(headingsOf(root, "h3").slice(0, 3), ["Dinesh, 2 open", "Laurie, 1 open", "Gilfoyle, 1 open"], "blocking asks first, then the oldest");
  assert.ok(headingsOf(root, "h2").some((text) => text.startsWith("Past their deadline (")));
  assert.ok(root.textContent.includes("Its deadline was"));
  assert.equal(root.find("div").find((node) => node.className.includes("empty-state"))!.hidden, true);
  stop();
});

test("answering in the Inbox sends the answer once, keeps the outcome in place and moves focus to the next open question", async () => {
  reset();
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);

  button(dialogOf(root, "ask-db"), "Send answers").fire("click");
  await page.settle();

  const sent = page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: { ask_id: string } });
  assert.deepEqual(sent.map((call) => [call.type, call.payload.ask_id]), [["ask.answer", "ask-db"]]);
  assert.ok(dialogOf(root, "ask-db").textContent.includes("Answered: Postgres"));
  const dinesh = root.find("section").find((node) => node.className === "ask-group" && node.getAttribute("data-persona") === "dinesh")!;
  assert.deepEqual(dinesh.find("section").filter((node) => node.className === "ask").map((node) => node.getAttribute("data-ask")), ["ask-db", "ask-name"], "the answered one stays where it was");
  assert.equal(dinesh.find("h3")[0].textContent, "Dinesh, 1 open");
  assert.equal(page.fake.activeElement, root.byId(dialogOf(root, "ask-name").getAttribute("aria-labelledby")!));
  assert.equal(root.byId("inbox-asks-title")!.textContent, "Questions and plans (3)");
  stop();
});

test("with nothing asked the Inbox section is hidden", () => {
  reset();
  const store = storeWith({ ...wire, open: [], past_deadline: [] });
  const root = new TestElement("section", page.fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);

  assert.equal(root.byId("inbox-asks-title")!.hidden, true);
  stop();
});

test("the questions page lists every open ask and what was decided recently", () => {
  reset();
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountQuestions(root as unknown as HTMLElement, store);

  assert.equal(root.find("h1")[0].textContent, "Questions and plans");
  assert.equal(root.find("section").filter((node) => node.className === "ask-group").length, 3);
  const decided = root.find("ul").find((node) => node.getAttribute("aria-label") === "Decided recently")!;
  assert.equal(decided.hidden, false);
  assert.ok(decided.textContent.includes("Answered: Postgres"));
  stop();
});

test("one question's page shows the dialog with its own top heading and names the tab", () => {
  reset();
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountQuestion(root as unknown as HTMLElement, store, "ask-plan");

  assert.equal(root.find("h1")[0].textContent, "Gilfoyle proposes a plan");
  assert.match(page.fake.title, /^Gilfoyle: Cache layer review plan/);
  stop();
});

test("one question's page keeps who asked, when, where and the status in a rail beside the answer, and the answer in the main column", () => {
  reset();
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountQuestion(root as unknown as HTMLElement, store, "ask-plan");

  const record = root.find("div").find((node) => node.className === "record ask-record")!;
  const [main, rail] = record.children as TestElement[];
  assert.equal(main.className, "record-main");
  assert.equal(rail.tag, "aside");
  assert.equal(rail.className, "record-side");
  assert.deepEqual(rail.find("dt").map((node) => node.textContent).slice(0, 3), ["From", "Asked", "Where"]);
  assert.ok(rail.find("dt").some((node) => node.textContent === "Status"));
  assert.ok(main.find("button").some((node) => node.textContent === "Approve plan"), "the decision stays with the plan");
  assert.equal(root.find("p").filter((node) => node.className === "ask-status").length, 0, "the status is in the rail, not twice");
  stop();
});

test("a question the engine does not know says so plainly", async () => {
  reset({ "/api/v1/snapshot/ask/ask-none": () => ({ status: 404, body: { error: { code: "not_found", message: "no" } } }) });
  const store = storeWith();
  const root = new TestElement("section", page.fake);
  const stop = mountQuestion(root as unknown as HTMLElement, store, "ask-none");

  assert.equal(root.find("h1")[0].textContent, "Loading the question");
  await page.settle();
  assert.equal(root.find("h1")[0].textContent, "Question not found");
  stop();
});

test("on the persona page the marker opens the side panel at the question, and Escape closes it back to the marker", async () => {
  reset();
  const store = storeWith();
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  const panel = host.find("aside").find((node) => node.className === "ask-panel")!;
  assert.equal(panel.hidden, false, "a new ask opens the panel by itself");
  assert.equal(host.byId("persona-asks-title")!.textContent, "Waiting for you (2)");
  host.byId("persona-asks-close")!.fire("click");
  assert.equal(panel.hidden, true);

  const marker = host.find("button").find((node) => node.getAttribute("data-ask") === "ask-db")!;
  assert.ok(marker.parent!.textContent.includes("Dinesh asked you a question: Database."));
  marker.focus();
  marker.fire("click");
  assert.equal(panel.hidden, false);
  const heading = page.fake.activeElement!;
  assert.equal(heading.textContent, "Dinesh asks you");

  const event = dialogOf(host, "ask-db").fire("keydown", { key: "Escape", target: heading });
  assert.equal(event.defaultPrevented, true);
  assert.equal(panel.hidden, true);
  assert.equal(page.fake.activeElement, marker);
  stop();
});

const colleagueWire = (): Wire => ({ ...wire, open: [...wire.open, { ...wire.open[0], id: "ask-c", decide_by: null, colleague: { role: "pm", handed_to: "jared", handed_at: "2026-12-08T14:05:00Z", waits: "" } }] });

test("a question between colleagues is listed apart on the questions page and is not counted as waiting for the owner", () => {
  reset();
  const store = storeWith(colleagueWire());
  const root = new TestElement("section", page.fake);
  const stop = mountQuestions(root as unknown as HTMLElement, store);

  assert.ok(headingsOf(root, "h2").includes("Between colleagues (1)"));
  const dialog = dialogOf(root, "ask-c");
  assert.equal(dialog.find("h3")[0].textContent, "Dinesh asks a PM");
  assert.ok(dialog.textContent.includes("Waiting for Jared's answer"));
  assert.equal(root.find("section").filter((node) => node.className === "ask-group").length, 3, "the owner's own groups are unchanged");
  assert.equal(store.waitingCount, 4);
  stop();
});

test("on the colleague's page the question handed to them is a card that opens it in the side panel", async () => {
  const handed: Thread = { ...thread, persona_id: "jared", role: "pm", items: [{ ...thread.items[0], ask: { id: "ask-c", kind: "question", title: "Database", state: "open", to: "pm", from: "dinesh" } }] };
  reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: handed }), "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: "jared", notes: [], log: [] } }) });
  const store = storeWith(colleagueWire());
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "jared");
  await page.settle();

  const marker = host.find("button").find((node) => node.getAttribute("data-ask") === "ask-c")!;
  assert.ok(marker.parent!.textContent.includes("Dinesh asked a PM a question: Database. Waiting for Jared's answer."));
  marker.fire("click");
  assert.equal(page.fake.activeElement!.textContent, "Dinesh asks a PM");
  stop();
});

test("on the persona page a goal the persona suggests waits in the same side panel as the questions, not under the conversation", async () => {
  const suggested = { ...thread, items: [], suggestions: [{ id: "s1", brief: "Redo the header", at: null, from: "", project_id: "" }] };
  reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: suggested }) });
  const store = storeWith({ ...wire, open: [] });
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  const panel = host.find("aside").find((node) => node.className === "ask-panel")!;
  assert.equal(panel.hidden, false);
  assert.equal(host.byId("persona-asks-title")!.textContent, "Waiting for you (1)");
  const card = host.find("div").find((node) => node.getAttribute("data-kind") === "suggestion")!;
  assert.ok(card.textContent.includes("Redo the header"));
  assert.equal(panel.find("div").includes(card), true);
  host.byId("persona-asks-close")!.fire("click");
  assert.equal(panel.hidden, true);
  stop();
});

test("on the persona page a file opens in a tab beside the waiting questions, and closing it brings the questions back", async () => {
  const shared = { id: "s1", persona_id: "dinesh", run_id: "run-7", task_id: "", title: "Quote", note: "", created_at: "2026-12-03T10:00:00Z", removed_at: "", files: [{ n: 1, name: "quote.png", kind: "image", media: "image/png", size: 2048, table: false, url: "/shared/s1/1/quote.png" }] };
  const withFile = { ...thread, items: [...thread.items, { seq: 5, at: "2026-12-08T14:03:00Z", run_id: "run-7", message_id: "", text: "", kind: "share", goal: null, task: null, share: shared }] } as unknown as Thread;
  reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: withFile }) });
  const store = storeWith();
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  const side = host.find("div").find((node) => node.className === "side-pane")!;
  const panel = host.find("aside").find((node) => node.className === "ask-panel")!;
  const tabs = () => host.find("button").filter((node) => node.className === "side-tab").map((node) => node.textContent);
  assert.equal(side.getAttribute("data-shown"), "asks");
  assert.deepEqual(tabs(), ["Waiting for you (2)", "File"]);

  host.find("button").find((node) => node.className === "share-pill")!.fire("click");
  await page.settle();
  assert.equal(side.getAttribute("data-shown"), "file");
  assert.deepEqual(tabs(), ["Waiting for you (2)", "Quote"]);
  assert.equal(panel.hidden, false, "the questions are still there behind the file");

  host.byId("share-close")!.fire("click");
  assert.equal(side.getAttribute("data-shown"), "asks");
  assert.equal(host.find("button").some((node) => node.className === "side-tab" && node.textContent === "Quote" && !(node.parent as TestElement).hidden), false);
  stop();
});

test("closing the waiting questions on the persona page leaves a pill in the chat that brings them back", async () => {
  reset();
  const store = storeWith();
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  const panel = host.find("aside").find((node) => node.className === "ask-panel")!;
  const pill = host.byId("persona-asks-reopen")!;
  assert.equal(pill.hidden, true);
  host.byId("persona-asks-close")!.fire("click");
  assert.equal(panel.hidden, true);
  assert.equal(pill.hidden, false);
  assert.equal(pill.textContent, "Waiting for you (2)");
  pill.fire("click");
  assert.equal(pill.hidden, true);
  assert.equal(panel.hidden, false);
  stop();
});
