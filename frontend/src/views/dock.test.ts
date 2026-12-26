import assert from "node:assert/strict";
import { test } from "node:test";

import type { Desk, Persona, Thread, ThreadItem } from "../api.ts";
import type { Route } from "../router.ts";
import { Store } from "../store.ts";
import { approval, deskOf, goal, run } from "../testing/floorkit.ts";
import { decodeEvent } from "../events.ts";
import { mountPersona } from "./persona.ts";
import { installPage } from "../testing/pageenv.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { createPrefs, type PrefStore } from "../prefs.ts";
import { TestElement } from "../testing/testdom.ts";
import { createDock } from "./dock.ts";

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

const celeste: Persona = { id: "celeste", name: "Celeste", role: "host", custom: true };
const jared: Persona = { id: "jared", name: "Jared", role: "builder" };

const said = (seq: number, text: string, kind: ThreadItem["kind"] = "persona") => ({ seq, at: "2026-12-03T10:00:00Z", run_id: "r1", message_id: `m${seq}`, text, kind, goal: null, task: null }) as ThreadItem;

const threadOf = (items: ThreadItem[], extra: Partial<Thread> = {}): Thread => ({
  persona_id: "celeste", role: "host", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false, background: [],
  context_tokens: 0, context_window: 0, suggestions: [], items, ...extra,
});

type Setup = { items?: ThreadItem[]; thread?: Partial<Thread>; route?: Route; seen?: { dockPersona: string; dockSeq: number }; shortcuts?: boolean; persona?: Persona; wide?: boolean; logHead?: number; prefs?: PrefStore; sendAnswer?: () => { status: number; body: unknown } };

function setup(options: Setup = {}) {
  let current = threadOf(options.items ?? [], options.thread);
  const answers = { thread: () => ({ status: 200, body: current }) };
  page.reset({
    "/api/v1/snapshot/thread/": () => answers.thread(),
    "/api/v1/commands": options.sendAnswer ?? (() => ({ status: 200, body: { accepted: true, result: {} } })),
  });
  const store = new Store();
  store.setPersonas([options.persona ?? celeste, jared]);
  const prefs = options.prefs ?? memoryPrefs({ shortcuts: options.shortcuts ?? true, ...(options.seen ?? { dockPersona: "celeste", dockSeq: 0 }) }).prefs;
  if (options.logHead !== undefined) store.desk = { as_of_seq: options.logHead, owner: { look: null }, runs: [] } as unknown as Desk;
  const fake = page.fake;
  const app = new TestElement("div", fake);
  const aside = new TestElement("aside", fake);
  aside.setAttribute("id", "dock");
  const toggle = new TestElement("button", fake);
  toggle.hidden = true;
  const route = { now: options.route ?? ({ name: "floor" } as Route) };
  const keyListeners: ((event: unknown) => void)[] = [];
  const changeListeners: ((event: { matches: boolean }) => void)[] = [];
  const modal = { open: false };
  const visibleNow = { on: true };
  const visibilityListeners: (() => void)[] = [];
  const wide = { matches: options.wide ?? true, addEventListener: (_type: "change", listener: (event: { matches: boolean }) => void) => void changeListeners.push(listener) };
  const dock = createDock(store, {
    app: app as unknown as HTMLElement,
    pane: aside as unknown as HTMLElement,
    toggle: toggle as unknown as HTMLElement,
    prefs,
    route: () => route.now,
    wide,
    modalOpen: () => modal.open,
    visibility: { visible: () => visibleNow.on, addEventListener: (_type, listener) => void visibilityListeners.push(listener) },
    keys: { addEventListener: (_type, listener) => void keyListeners.push(listener as (event: unknown) => void) },
  });
  const press = (key: string, init: Record<string, unknown> = {}) => {
    const event = { key, ctrlKey: false, metaKey: false, altKey: false, defaultPrevented: false, target: { tagName: "BODY" }, preventDefault: () => void (event.defaultPrevented = true), ...init };
    for (const listener of keyListeners) listener(event);
    return event;
  };
  return {
    store, prefs, app, aside, toggle, dock, route, modal, wide, press,
    setVisible(on: boolean) {
      visibleNow.on = on;
      visibilityListeners.forEach((listener) => listener());
    },
    changeWidth: (matches: boolean) => void changeListeners.forEach((listener) => listener({ matches })),
    setThread: (next: Thread) => void (current = next),
    composer: () => aside.byId("dock-composer") as TestElement & { value: string },
    dot: () => toggle.find("span").find((span) => span.className === "dock-dot")!,
    sent: () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: { persona_id: string; text: string } }),
    threadFetches: () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/thread/")).length,
    goTo(next: Route) {
      route.now = next;
      dock.update();
    },
  };
}

test("the dock button opens the pane, the focus goes to the composer, Escape closes it and the focus goes back to the button", async () => {
  const t = setup({ items: [said(1, "Hello.")] });
  await page.settle();
  assert.equal(t.aside.hidden, true);
  assert.equal(t.toggle.hidden, false);
  assert.equal(t.toggle.getAttribute("aria-expanded"), "false");

  t.toggle.fire("click");
  await page.settle();

  assert.equal(t.aside.hidden, false);
  assert.equal(t.toggle.getAttribute("aria-expanded"), "true");
  assert.equal(t.app.dataset.dock, "open");
  assert.equal(page.fake.activeElement, t.composer());
  assert.ok(t.aside.textContent.includes("Hello."));

  t.aside.fire("keydown", { key: "Escape" });

  assert.equal(t.aside.hidden, true);
  assert.equal(t.app.dataset.dock, "closed");
  assert.equal(page.fake.activeElement, t.toggle);
});

test("the Close button closes the pane too and the pane is a complementary landmark named for the host", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");
  assert.equal(t.aside.getAttribute("aria-label"), "Chat with Celeste");
  assert.equal((t.aside.byId("dock-title") as TestElement).textContent, "Celeste");
  assert.equal(t.toggle.getAttribute("aria-controls"), "dock");

  (t.aside.byId("dock-close") as TestElement).fire("click");

  assert.equal(t.aside.hidden, true);
  assert.equal(page.fake.activeElement, t.toggle);
});

test("Escape does nothing while the pane is closed", async () => {
  const t = setup();
  await page.settle();
  const event = t.aside.fire("keydown", { key: "Escape" });
  assert.equal(event.defaultPrevented, false);
});

test("the dot shows host messages that arrived after the owner last had the chat open, and opening it clears the dot and remembers the place", async () => {
  const t = setup({ items: [said(2, "Old."), said(5, "New one.")], seen: { dockPersona: "celeste", dockSeq: 3 } });
  await page.settle();

  assert.equal(t.dot().hidden, false);
  assert.equal(t.toggle.getAttribute("aria-label"), "Chat with Celeste, new messages");

  t.toggle.fire("click");
  await page.settle();

  assert.equal(t.dot().hidden, true);
  assert.equal(t.toggle.getAttribute("aria-label"), "Chat with Celeste");
  assert.equal(t.prefs.get().dockSeq, 5);
  assert.equal(t.prefs.get().dockPersona, "celeste");

  t.toggle.fire("click");
  t.setThread(threadOf([said(2, "Old."), said(5, "New one."), said(9, "Later.")]));
  await page.refresh();

  assert.equal(t.dot().hidden, false);
  assert.equal(t.toggle.getAttribute("aria-label"), "Chat with Celeste, new messages");
});

test("a message that arrives while the chat is open leaves no dot", async () => {
  const t = setup({ items: [said(2, "Old.")], seen: { dockPersona: "celeste", dockSeq: 2 } });
  await page.settle();
  t.toggle.fire("click");
  await page.settle();

  t.setThread(threadOf([said(2, "Old."), said(6, "While you looked.")]));
  await page.refresh();

  assert.equal(t.dot().hidden, true);
  assert.equal(t.prefs.get().dockSeq, 6);
});

test("the owner's own messages and the cards of the thread never count as unread", async () => {
  const t = setup({ items: [said(4, "Mine.", "owner"), said(5, "Queued.", "queued"), said(6, "Compacted", "compaction")], seen: { dockPersona: "celeste", dockSeq: 1 } });
  await page.settle();

  assert.equal(t.dot().hidden, true);
});

test("the first time ever, and after a new host, the existing history is not unread", async () => {
  const first = setup({ items: [said(5, "History.")], seen: { dockPersona: "", dockSeq: 0 } });
  await page.settle();
  assert.equal(first.dot().hidden, true);
  assert.equal(first.prefs.get().dockPersona, "celeste");
  assert.equal(first.prefs.get().dockSeq, 5);

  const other = setup({ items: [said(5, "History.")], seen: { dockPersona: "erlich", dockSeq: 1 } });
  await page.settle();
  assert.equal(other.dot().hidden, true);
});

test("a remembered place beyond the log's head means a different data folder, and it starts over", async () => {
  const t = setup({ items: [said(5, "History.")], seen: { dockPersona: "celeste", dockSeq: 900 }, logHead: 40 });
  await page.settle();

  assert.equal(t.prefs.get().dockSeq, 5);
  t.setThread(threadOf([said(5, "History."), said(7, "Fresh.")]));
  await page.refresh();
  assert.equal(t.dot().hidden, false);
});

test("on the host's own thread page the button and the pane are hidden and nothing is loaded, and the messages seen there are not unread afterwards", async () => {
  const t = setup({ route: { name: "persona", id: "celeste" }, items: [said(8, "Seen on the page.")], seen: { dockPersona: "celeste", dockSeq: 2 } });
  await page.settle();

  assert.equal(t.toggle.hidden, true);
  assert.equal(t.aside.hidden, true);
  assert.equal(t.threadFetches(), 0);

  t.goTo({ name: "floor" });
  await page.settle();

  assert.equal(t.toggle.hidden, false);
  assert.equal(t.threadFetches(), 1);
  assert.equal(t.dot().hidden, true);
  assert.equal(t.prefs.get().dockSeq, 8);
});

test("the pane that was open comes back open when the owner leaves the host's page, and another persona's page keeps the dock", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  await page.settle();
  t.toggle.fire("click");

  t.goTo({ name: "persona", id: "celeste" });
  assert.equal(t.aside.hidden, true);
  assert.equal(t.app.dataset.dock, "closed");

  t.goTo({ name: "persona", id: "jared" });
  await page.settle();

  assert.equal(t.aside.hidden, false);
  assert.equal(t.toggle.hidden, false);
});

test("with no host on the floor there is no dock", async () => {
  const t = setup({ persona: { id: "celeste", name: "Celeste", role: "pm" } });
  await page.settle();

  assert.equal(t.toggle.hidden, true);
  assert.equal(t.threadFetches(), 0);
});

test("the composer sends through the same thread.send command, and a refusal shows the engine's sentence in the pane", async () => {
  const sentence = "invalid: /resume is not available here: it would move Claude to a conversation the app does not know about. Use New conversation to start over";
  const t = setup({ sendAnswer: () => ({ status: 400, body: { error: { code: "invalid", message: sentence } } }) });
  await page.settle();
  t.toggle.fire("click");
  t.composer().value = "/resume";

  (t.aside.find("button").find((button) => button.getAttribute("aria-label") === "Send") as TestElement).fire("click");
  await page.settle();

  assert.deepEqual(t.sent(), [{ type: "thread.send", payload: { persona_id: "celeste", text: "/resume" } }]);
  const alert = t.aside.find("p").find((p) => p.getAttribute("role") === "alert" && !p.hidden);
  assert.equal(alert?.textContent, sentence);
  assert.equal(t.composer().value, "/resume");
});

test("the C key opens and closes the pane from the page and is ignored while typing, with a modifier, in a dialog or when it was already used", async () => {
  const t = setup();
  await page.settle();

  const opened = t.press("c");
  assert.equal(opened.defaultPrevented, true);
  assert.equal(t.app.dataset.dock, "open");
  t.press("C");
  assert.equal(t.app.dataset.dock, "closed");

  t.press("c", { target: { tagName: "TEXTAREA" } });
  t.press("c", { target: { tagName: "INPUT" } });
  t.press("c", { target: { tagName: "DIV", isContentEditable: true } });
  t.press("c", { ctrlKey: true });
  t.press("c", { metaKey: true });
  t.press("c", { altKey: true });
  t.press("c", { defaultPrevented: true });
  t.modal.open = true;
  t.press("c");
  assert.equal(t.app.dataset.dock, "closed");
});

test("the C key works from the keys of any other page but not on the host's thread page", async () => {
  const t = setup({ route: { name: "persona", id: "celeste" } });
  await page.settle();

  t.press("c");

  assert.equal(t.app.dataset.dock, "closed");
});

test("with single-key shortcuts off the C key does nothing and the button says no shortcut, and turning them on again brings both back", async () => {
  const t = setup({ shortcuts: false });
  await page.settle();

  t.press("c");
  assert.equal(t.app.dataset.dock, "closed");
  assert.equal(t.toggle.getAttribute("aria-keyshortcuts"), null);

  t.prefs.set({ shortcuts: true });
  assert.equal(t.toggle.getAttribute("aria-keyshortcuts"), "C");
  t.press("c");
  assert.equal(t.app.dataset.dock, "open");
});

test("with the shortcut off the button still opens the pane", async () => {
  const t = setup({ shortcuts: false });
  await page.settle();

  t.toggle.fire("click");

  assert.equal(t.app.dataset.dock, "open");
});

test("a new host message is announced politely with its first words while the pane is open, and the history at load is not announced", async () => {
  const t = setup({ items: [said(1, "Earlier.")] });
  await page.settle();
  t.toggle.fire("click");
  await page.settle();
  assert.equal(page.region.textContent, "");

  const long = Array.from({ length: 40 }, (_, i) => `w${i}`).join(" ");
  t.setThread(threadOf([said(1, "Earlier."), said(4, long)]));
  await page.refresh();

  const heard = page.region.textContent;
  assert.ok(heard.startsWith("Celeste says: w0 w1"), heard);
  assert.ok(heard.endsWith("w23…"), heard);
  assert.ok(!heard.includes("w24"), heard);
});

test("a message that arrives while the pane is closed is announced without its text, once", async () => {
  const t = setup({ items: [said(1, "Earlier.")] });
  await page.settle();

  t.setThread(threadOf([said(1, "Earlier."), said(4, "secret details")]));
  await page.refresh();
  assert.equal(page.region.textContent, "Celeste sent a message. Open the chat to read it.");

  page.region.textContent = "";
  await page.refresh();
  assert.equal(page.region.textContent, "");
});

test("the host's requests are cards in the pane, with the same buttons as in the Inbox", async () => {
  const t = setup({ persona: { ...celeste }, items: [said(1, "Hi.")], thread: { live: true, turn_running: false } });
  t.store.desk = deskOf([run("r1", "celeste", { approvals: [approval("a1", { reason: "runtime_ask", tool: "Bash", keeps: ["task"], rules: ["Bash(ls)"] })], confined: false })]);
  await page.settle();
  t.toggle.fire("click");
  await page.settle();

  const section = t.aside.find("section").find((node) => node.className === "dock-cards")!;
  assert.equal(section.hidden, false);
  assert.deepEqual(section.find("button").filter((button) => button.className !== "fold-bar").map((button) => button.textContent), ["Allow once", "Allow for this task", "Deny"]);
});

test("a request from the host is allowed in the dock, and the card goes once the engine closes it", async () => {
  const t = setup({ persona: { ...celeste }, items: [said(1, "Hi.")], thread: { live: true, turn_running: false } });
  t.store.desk = deskOf([run("r1", "celeste", { approvals: [approval("q1", { reason: "runtime_ask", tool: "Bash", input: JSON.stringify({ command: "make ship" }) })] })]);
  await page.settle();
  t.toggle.fire("click");
  await page.settle();

  const section = t.aside.find("section").find((node) => node.className === "dock-cards")!;
  assert.match(section.textContent, /command: make ship/);
  section.find("button").find((button) => button.textContent === "Allow once")!.fire("click");
  await page.settle();
  assert.deepEqual(t.sent().at(-1), { type: "approval.decide", payload: { approval_id: "q1", decision: "allow", note: "" } });

  t.store.desk = deskOf([run("r1", "celeste", { approvals: [] })]);
  t.store.setConnection(t.store.connection);
  await page.settle();
  assert.equal(section.hidden, true);
  assert.equal(section.find("article").length, 0);
});

test("closing the pane stops the expiry timer of its cards, and opening it again keeps the card and its note", async (context) => {
  const t = setup({ persona: { ...celeste }, items: [said(1, "Hi.")], thread: { live: true, turn_running: false } });
  t.store.desk = deskOf([run("r1", "celeste", { approvals: [approval("q1", { reason: "runtime_ask", tool: "Bash", input: JSON.stringify({ command: "make ship" }) })] })]);
  await page.settle();
  const live = new Set<number>();
  let made = 0;
  context.mock.method(window, "setInterval", (_run: () => void, delay: number) => {
    made += 1;
    if (delay === 15_000) live.add(made);
    return made;
  });
  context.mock.method(window, "clearInterval", (id: number) => void live.delete(id));
  t.toggle.fire("click");
  await page.settle();
  const card = t.aside.find("article")[0];
  card.find("textarea")[0].value = "half a note";
  assert.equal(live.size, 1);

  t.toggle.fire("click");
  await page.settle();
  assert.equal(live.size, 0);
  t.store.desk = deskOf([run("r1", "celeste", { approvals: [] })]);
  t.store.setConnection(t.store.connection);
  await page.settle();
  assert.equal(live.size, 0);

  t.store.desk = deskOf([run("r1", "celeste", { approvals: [approval("q1", { reason: "runtime_ask", tool: "Bash", input: JSON.stringify({ command: "make ship" }) })] })]);
  t.toggle.fire("click");
  await page.settle();
  assert.equal(live.size, 1);
  assert.equal(t.aside.find("article")[0], card);
  assert.equal(card.find("textarea")[0].value, "half a note");
});

test("a host with nothing waiting has no cards in the pane", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  await page.settle();
  t.toggle.fire("click");
  await page.settle();

  assert.equal(t.aside.find("section").find((node) => node.className === "dock-cards")?.hidden, true);
});

test("the layout is a side pane on a wide window and a sheet on a narrow one, and follows the window", async () => {
  const wide = setup({ wide: true });
  assert.equal(wide.app.dataset.dockLayout, "side");
  assert.equal(wide.dock.layout, "side");

  const narrow = setup({ wide: false });
  assert.equal(narrow.app.dataset.dockLayout, "sheet");
  narrow.changeWidth(true);
  assert.equal(narrow.app.dataset.dockLayout, "side");
  narrow.changeWidth(false);
  assert.equal(narrow.app.dataset.dockLayout, "sheet");
});

test("a new host gets the dock's pane and the button names them", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  await page.settle();
  t.toggle.fire("click");
  await page.settle();
  t.setThread(threadOf([said(3, "I am Jared.")], { persona_id: "jared" }));

  t.store.setPersonas([{ ...celeste, role: "pm" }, { ...jared, role: "host" }]);
  await page.settle();

  assert.equal(t.toggle.getAttribute("aria-label"), "Chat with Jared");
  assert.equal(t.aside.getAttribute("aria-label"), "Chat with Jared");
  assert.equal((t.aside.byId("dock-title") as TestElement).textContent, "Jared");
  assert.ok(t.aside.textContent.includes("I am Jared."));
  assert.ok(!t.aside.textContent.includes("Hi."));
  assert.equal(t.aside.find("textarea").length, 1);
});

test("the dock never draws a second thread: the composer and the conversation exist once", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  await page.settle();
  t.toggle.fire("click");
  t.store.upsertPersona({ ...celeste, name: "Celeste B" });
  await page.settle();

  assert.equal(t.aside.find("textarea").length, 1);
  assert.equal(t.aside.find("ol").length, 1);
});

test("a host that arrives after the page started (the roster loads late) does not make the history seen", async () => {
  const t = setup({ persona: { id: "celeste", name: "Celeste", role: "pm" }, items: [said(5, "Unread.")], seen: { dockPersona: "celeste", dockSeq: 1 } });
  await page.settle();
  assert.equal(t.toggle.hidden, true);

  t.store.setPersonas([celeste, jared]);
  await page.settle();

  assert.equal(t.toggle.hidden, false);
  assert.equal(t.dot().hidden, false);
  assert.equal(t.prefs.get().dockSeq, 1);
});

const goalItem = (state: "proposed" | "running", extra: Record<string, unknown> = {}) =>
  ({ seq: 3, at: null, run_id: "", message_id: "", text: "", kind: "goal", goal: goal("g1", { state, brief: "Ship it", auto_approval: { checked: true, reason: "", held_until: state === "proposed" ? "2099-01-01T00:00:00Z" : null, approved_by: state === "running" ? "engine" : "", note: "ok", ...extra } }), task: null }) as unknown as ThreadItem;

const decoded = (type: string, data: object) => decodeEvent({ seq: 1, type, v: 1, at: "2026-12-03T10:00:00Z", data })!;

test("leaving the page while the thread loads never repaints the page that replaced it", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  await page.settle();
  (page.fake as unknown as { title: string }).title = "Floor";
  const host = new TestElement("section", page.fake);

  const stop = mountPersona(host as unknown as HTMLElement, t.store, "jared");
  stop();
  await page.settle();

  assert.equal((page.fake as unknown as { title: string }).title, "Floor");
});

test("two tabs never move each other's place back: an older thread leaves the stored place where it is", async () => {
  const shared = memoryPrefs({ shortcuts: true, dockPersona: "celeste", dockSeq: 2 });
  const first = setup({ items: [said(10, "Latest.")], prefs: shared.prefs });
  await page.settle();
  first.toggle.fire("click");
  await page.settle();
  assert.equal(first.prefs.get().dockSeq, 10);

  const second = setup({ items: [said(8, "Older view.")], prefs: createPrefs(() => shared.storage) });
  await page.settle();
  first.prefs.reload();
  second.prefs.reload();
  await page.refresh();

  assert.equal(second.prefs.get().dockSeq, 10);
  assert.equal(first.prefs.get().dockSeq, 10);
  assert.equal(second.dot().hidden, true);
});

test("a tab that is not visible never counts as looking: the place stays and the dot shows until it is seen again", async () => {
  const t = setup({ items: [said(9, "Seen.")], seen: { dockPersona: "celeste", dockSeq: 9 } });
  await page.settle();
  t.toggle.fire("click");
  await page.settle();
  t.setVisible(false);
  page.region.textContent = "";

  t.setThread(threadOf([said(9, "Seen."), said(12, "While away.")]));
  await page.refresh();

  assert.equal(t.prefs.get().dockSeq, 9);
  assert.equal(t.dot().hidden, false);
  assert.equal(page.region.textContent, "", "nothing is announced into a hidden tab");

  t.setVisible(true);

  assert.equal(t.prefs.get().dockSeq, 12);
  assert.equal(t.dot().hidden, true);
});

test("closing with the key leaves the focus where the owner put it, and closing from inside the pane or from nowhere gives it to the button", async () => {
  const t = setup();
  await page.settle();
  const elsewhere = new TestElement("a", page.fake);

  t.toggle.fire("click");
  elsewhere.focus();
  t.press("c");
  assert.equal(page.fake.activeElement, elsewhere);

  t.press("c");
  page.fake.activeElement = null;
  t.press("c");
  assert.equal(page.fake.activeElement, t.toggle);
});

test("a pane that was dropped leaves no alert behind, and a stale refusal does not come back", async () => {
  const t = setup({ sendAnswer: () => ({ status: 409, body: { error: { code: "lane_paused", message: "paused" } } }) });
  await page.settle();
  t.toggle.fire("click");
  t.composer().value = "hello";
  (t.aside.find("button").find((button) => button.getAttribute("aria-label") === "Send") as TestElement).fire("click");
  await page.settle();
  const alerts = () => t.aside.find("p").filter((p) => p.getAttribute("role") === "alert");
  assert.equal(alerts().filter((p) => !p.hidden)[0].textContent, "New runs are paused. Your message was not sent.");

  t.goTo({ name: "persona", id: "celeste" });
  assert.equal(alerts().length, 0);
  t.goTo({ name: "floor" });
  await page.settle();
  t.goTo({ name: "persona", id: "celeste" });
  t.goTo({ name: "floor" });
  await page.settle();

  assert.equal(alerts().length, 1);
  assert.equal(alerts()[0].hidden, true);
  t.composer().value = "";
});

test("Send stays enabled while a message is on its way, a second press sends nothing more, in the dock and on the persona's page", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");
  let release = () => {};
  page.gate = new Promise<void>((resolve) => void (release = resolve));
  t.composer().value = "one";
  const send = t.aside.find("button").find((button) => button.getAttribute("aria-label") === "Send") as TestElement;

  send.fire("click");
  await page.settle();
  assert.equal(send.disabled, false);
  send.fire("click");
  release();
  await page.settle();
  assert.equal(t.sent().length, 1);

  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, t.store, "jared");
  await page.settle();
  const own = host.find("button").find((button) => button.getAttribute("aria-label") === "Send") as TestElement;
  let release2 = () => {};
  page.gate = new Promise<void>((resolve) => void (release2 = resolve));
  (host.byId("thread-composer") as TestElement).value = "two";
  own.fire("click");
  await page.settle();
  assert.equal(own.disabled, false);
  release2();
  await page.settle();
  stop();
});

test("a half-typed message survives the owner's trip to the host's page, the persona page's own box and a host swap", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");
  t.composer().value = "half a thou";
  t.composer().fire("input");

  t.goTo({ name: "persona", id: "celeste" });
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, t.store, "celeste");
  await page.settle();
  const own = host.byId("thread-composer") as TestElement;
  assert.equal(own.value, "half a thou");
  own.value = "half a thought";
  own.fire("input");
  stop();
  t.goTo({ name: "floor" });
  await page.settle();

  assert.equal(t.composer().value, "half a thought");
  t.composer().value = "";
  t.composer().fire("input");
});

test("a message that was sent leaves no draft behind", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");
  t.composer().value = "sent now";
  t.composer().fire("input");
  (t.aside.find("button").find((button) => button.getAttribute("aria-label") === "Send") as TestElement).fire("click");
  await page.settle();

  t.goTo({ name: "persona", id: "celeste" });
  t.goTo({ name: "floor" });
  await page.settle();

  assert.equal(t.composer().value, "");
});

test("the message shows at once as sending, the box empties before the engine answers, and the persona's page opens with no draft", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");
  let release = () => {};
  page.gate = new Promise<void>((resolve) => void (release = resolve));
  t.composer().value = "hey ce";
  t.composer().fire("input");
  (t.aside.find("button").find((button) => button.getAttribute("aria-label") === "Send") as TestElement).fire("click");
  await page.settle();

  assert.equal(t.composer().value, "");
  const pending = t.aside.find("li").find((item) => item.className === "msg owner pending");
  assert.equal(pending?.hidden, false);
  assert.equal(pending?.find("p").find((p) => p.className === "said")?.textContent, "hey ce");

  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, t.store, "celeste");
  await page.settle();
  assert.equal((host.byId("thread-composer") as TestElement).value, "");
  stop();
  release();
  await page.settle();
  assert.equal(t.aside.find("li").find((item) => item.className === "msg owner pending")?.hidden, true);
});

test("a refused message comes back into the box and the sending line goes", async () => {
  const t = setup({ sendAnswer: () => ({ status: 400, body: { error: { code: "invalid", message: "No." } } }) });
  await page.settle();
  t.toggle.fire("click");
  t.composer().value = "try again";
  t.composer().fire("input");
  (t.aside.find("button").find((button) => button.getAttribute("aria-label") === "Send") as TestElement).fire("click");
  await page.settle();

  assert.equal(t.composer().value, "try again");
  assert.equal(t.aside.find("li").find((item) => item.className === "msg owner pending")?.hidden, true);
  t.composer().value = "";
  t.composer().fire("input");
});

test("a message sent from the persona's own page leaves no draft in the dock that opens afterwards", async () => {
  const t = setup({ route: { name: "persona", id: "jared" } });
  await page.settle();
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, t.store, "celeste");
  await page.settle();
  const own = host.byId("thread-composer") as TestElement;
  own.value = "hey ce";
  own.fire("input");
  (host.find("button").find((button) => button.getAttribute("aria-label") === "Send") as TestElement).fire("click");
  await page.settle();
  stop();

  t.toggle.fire("click");
  await page.settle();
  assert.equal(t.composer().value, "");
});

test("with the pane closed the thread reloads for the host's own talk and not for every goal and task event, and opening it reloads once", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  t.store.desk = deskOf([run("r1", "celeste")]);
  await page.settle();
  const base = t.threadFetches();

  t.store.ingest(decoded("goal.ready", { goal_id: "g1" }));
  t.store.ingest(decoded("task.ready", { task_id: "t1" }));
  t.store.ingest(decoded("run.message", { run_id: "r9", role: "assistant", text: "x" }));
  await page.settle();
  assert.equal(t.threadFetches(), base);

  t.store.ingest(decoded("persona.updated", { persona_id: "celeste", from: "a", to: "b" }));
  await page.settle();
  assert.equal(t.threadFetches(), base + 1);
  t.store.ingest(decoded("run.message", { run_id: "r1", role: "assistant", text: "hi" }));
  await page.settle();
  assert.equal(t.threadFetches(), base + 2);

  t.toggle.fire("click");
  await page.settle();
  assert.equal(t.threadFetches(), base + 3);
  t.store.ingest(decoded("goal.ready", { goal_id: "g1" }));
  await page.settle();
  assert.equal(t.threadFetches(), base + 4);
});

test("the pane shows the open cards of the host's runs only, and keeps a card it already shows when the desk is read again", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  t.store.desk = deskOf([run("r1", "celeste", { approvals: [approval("a1"), approval("a2")] }), run("r2", "jared", { approvals: [approval("a3")] })]);
  await page.settle();
  t.toggle.fire("click");
  await page.settle();

  const section = t.aside.find("section").find((node) => node.className === "dock-cards")!;
  assert.equal(section.hidden, false);
  const first = section.find("article");
  assert.equal(first.length, 2);
  t.store.desk = deskOf([run("r1", "celeste", { approvals: [approval("a1"), approval("a2")] }), run("r2", "jared", { approvals: [approval("a3")] })]);
  t.store.setConnection(t.store.connection);
  await page.settle();
  assert.deepEqual(section.find("article"), first);
});

test("the chat button draws no keycap and still names its shortcut while the shortcuts are on", async () => {
  const t = setup();
  await page.settle();
  assert.equal(t.toggle.find("kbd").length, 0);
  assert.equal(t.toggle.getAttribute("aria-keyshortcuts"), "C");

  t.prefs.set({ shortcuts: false });
  assert.equal(t.toggle.getAttribute("aria-keyshortcuts"), null);
});

test("an automatic approval is announced by the persona's page and not by the dock", async () => {
  const held = threadOf([said(1, "Hi."), goalItem("proposed")]);
  const approved = threadOf([said(1, "Hi."), goalItem("running")]);

  const t = setup({ route: { name: "floor" }, items: held.items });
  await page.settle();
  page.region.textContent = "";
  t.setThread(approved);
  await page.refresh();
  assert.ok(!page.region.textContent.includes("approved automatically"), page.region.textContent);

  const own = setup({ route: { name: "persona", id: "celeste" }, items: held.items });
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, own.store, "celeste");
  await page.settle();
  page.region.textContent = "";
  own.setThread(approved);
  await page.refresh();
  assert.ok(page.region.textContent.includes("approved automatically"), page.region.textContent);
  stop();
});

test("on another persona's page the dock's box and conversation are named apart from the page's own", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, t.store, "jared");
  await page.settle();

  const labels = (root: TestElement) => root.find("textarea").map((box) => box.getAttribute("aria-label"));
  const regions = (root: TestElement) => [...root.find("ol"), ...root.find("div").filter((node) => node.getAttribute("role") !== "tablist")].map((node) => node.getAttribute("aria-label")).filter((name) => name !== null);
  assert.deepEqual(labels(t.aside), ["Message the host"]);
  assert.deepEqual(labels(host), ["Message"]);
  assert.deepEqual(regions(t.aside), ["Conversation with the host", "Conversation with the host"]);
  assert.deepEqual(regions(host), ["Conversation", "Conversation"]);
  stop();
});

test("the shortcut ignores a key that is being held down", async () => {
  const t = setup();
  await page.settle();

  t.press("c", { repeat: true });

  assert.equal(t.app.dataset.dock, "closed");
});

test("Escape in the middle of an input method composition does not close the pane", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");

  t.aside.fire("keydown", { key: "Escape", isComposing: true });
  assert.equal(t.app.dataset.dock, "open");
  t.aside.fire("keydown", { key: "Escape", isComposing: false });
  assert.equal(t.app.dataset.dock, "closed");
});

test("the head is the name with the full-thread icon button and the Close button beside it, and the status on the row below", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");

  const close = t.aside.byId("dock-close") as TestElement;
  const head = close.parent as TestElement;
  const names = [...head.children].map((child) => (child as TestElement).className ?? "");

  assert.equal(close.getAttribute("aria-label"), "Close the chat");
  assert.equal(close.textContent, "");
  const thread = t.aside.byId("dock-thread") as TestElement;
  assert.equal(thread.getAttribute("aria-label"), "Open the full thread");
  assert.equal(thread.textContent, "");
  assert.equal(thread.parent, head);
  assert.equal(names.indexOf("link-button quiet dock-open") < names.indexOf("dock-close"), true);
  assert.equal(names.indexOf("dock-close") < names.indexOf("chips"), true);
});

const tabOf = (aside: TestElement, label: RegExp) => aside.find("button").find((button) => button.className === "side-tab" && label.test(button.textContent))!;
const panelOf = (aside: TestElement, id: string) => (aside.byId(id) as TestElement).parent as TestElement;

test("what waits for the owner is a tab beside the chat that covers the pane, and the chat tab brings the conversation back", async () => {
  const t = setup({ persona: { ...celeste }, items: [said(1, "Hi.")], thread: { live: true, turn_running: false } });
  t.store.desk = deskOf([run("r1", "celeste", { approvals: [approval("a1", { reason: "runtime_ask", tool: "Bash", keeps: ["task"], rules: ["Bash(ls)"] })], confined: false })]);
  await page.settle();
  t.toggle.fire("click");
  await page.settle();

  const waiting = tabOf(t.aside, /Waiting for you \(1\)/);
  assert.equal(waiting.getAttribute("aria-selected"), "false");
  assert.equal(panelOf(t.aside, "dock-asks").hidden, true);
  assert.equal(waiting.parent!.getAttribute("data-attention"), "true");

  waiting.fire("click");
  assert.equal(waiting.getAttribute("aria-selected"), "true");
  assert.equal(panelOf(t.aside, "dock-asks").hidden, false);
  const chat = t.aside.find("div").find((node) => node.className === "dock-chat")!.parent as TestElement;
  assert.equal(chat.hidden, true);

  tabOf(t.aside, /^Chat$/).fire("click");
  assert.equal(panelOf(t.aside, "dock-asks").hidden, true);
  assert.equal(chat.hidden, false);
});

test("a file opened from the chat takes the whole pane as a tab, and closing it returns to the chat", async () => {
  const shared = { id: "s1", persona_id: "erlich", run_id: "r1", task_id: "", title: "Quote", note: "", created_at: "2026-12-03T10:00:00Z", removed_at: "", files: [{ n: 1, name: "quote.png", kind: "image", media: "image/png", size: 2048, table: false, url: "/shared/s1/1/quote.png" }] };
  const t = setup({ items: [said(1, "Hi."), { seq: 2, at: null, run_id: "r1", message_id: "", text: "", kind: "share", goal: null, task: null, share: shared } as never] });
  await page.settle();
  t.toggle.fire("click");
  await page.settle();

  const chat = t.aside.find("div").find((node) => node.className === "dock-chat")!.parent as TestElement;
  t.aside.find("button").find((button) => button.className === "share-pill")!.fire("click");
  await page.settle();
  assert.equal(chat.hidden, true);
  assert.equal(tabOf(t.aside, /^Quote$/).getAttribute("aria-selected"), "true");

  t.aside.find("button").find((button) => button.className === "side-tab-close")!.fire("click");
  await page.settle();
  assert.equal(chat.hidden, false);
});

test("with nothing waiting the chat is alone in the pane and there is no tab strip", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  await page.settle();
  t.toggle.fire("click");
  await page.settle();

  assert.equal(t.aside.find("div").find((node) => node.className === "side-tabs")!.hidden, true);
  assert.equal(t.aside.find("button").some((button) => /Waiting for you/.test(button.textContent) && button.className === "side-tab" && !(button.parent as TestElement).hidden), false);
});

test("a plain Enter sends from the composer, and Shift with Enter adds a line", async () => {
  const t = setup({ items: [said(1, "Hi.")] });
  await page.settle();
  t.toggle.fire("click");
  await page.settle();
  const text = t.aside.byId("dock-composer") as TestElement;
  text.value = "hello";
  text.fire("keydown", { key: "Enter", shiftKey: true });
  await page.settle();
  assert.equal(t.sent().length, 0);
  text.fire("keydown", { key: "Enter" });
  await page.settle();
  assert.equal(t.sent().at(-1)?.type, "thread.send");
});

test("the composer has no visible label, placeholder or key hint, and Attach files and Send are icon buttons after the box; the dock has no face beside it and the persona's page keeps one", async () => {
  const t = setup();
  await page.settle();
  t.toggle.fire("click");
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, t.store, "jared");
  await page.settle();

  for (const root of [t.aside, host]) {
    const box = root.find("textarea")[0];
    assert.equal(box.getAttribute("placeholder"), null);
    assert.equal(root.find("form").flatMap((form) => form.find("label")).length, 0);
    const form = root.find("form").find((node) => node.contains(box))!;
    const children = form.children as TestElement[];
    assert.equal(children[0], box);
    const [attach, send] = children[1].find("button");
    assert.equal(children[1].className, "composer-actions");
    assert.equal(attach.getAttribute("aria-label"), "Attach files");
    assert.equal(send.getAttribute("aria-label"), "Send");
    assert.equal(send.textContent, "");
    assert.equal(send.find("svg").length, 1);
    assert.ok(!form.textContent.includes("Enter sends"));
  }
  assert.equal(t.aside.find("div").filter((node) => node.className === "presence").length, 0);
  assert.equal(host.find("div").filter((node) => node.className.includes("presence")).length, 1);
  stop();
});

test("a message's head line starts with a face", async () => {
  const t = setup({ route: { name: "persona", id: "celeste" } });
  await page.settle();
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, t.store, "celeste");
  await page.settle();
  const heads = host.find("p").filter((node) => node.className === "who" && node.find("img").length === 1);
  assert.ok(heads.length >= 1);
  stop();
});

test("closing the pane slides it out before it is hidden, and opening it again meanwhile keeps it", async () => {
  const t = setup();
  await page.settle();
  const globals = globalThis as unknown as { getComputedStyle?: unknown };
  globals.getComputedStyle = () => ({ animationName: "dock-out" });
  try {
    t.toggle.fire("click");
    (t.aside.byId("dock-close") as TestElement).fire("click");

    assert.equal(t.aside.hidden, false);
    assert.equal(t.app.dataset.dock, "closing");
    assert.equal(t.toggle.getAttribute("aria-expanded"), "false");

    t.toggle.fire("click");
    assert.equal(t.app.dataset.dock, "open");
    t.aside.fire("animationend");
    assert.equal(t.aside.hidden, false);

    (t.aside.byId("dock-close") as TestElement).fire("click");
    t.aside.fire("animationend");
    assert.equal(t.aside.hidden, true);
    assert.equal(t.app.dataset.dock, "closed");
  } finally {
    delete globals.getComputedStyle;
  }
});
