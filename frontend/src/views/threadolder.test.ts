import assert from "node:assert/strict";
import { test } from "node:test";

import type { Thread, ThreadItem } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { showOlderLabel } from "../threadmodel.ts";
import { mountPersona } from "./persona.ts";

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

const said = (seq: number, text: string, run = "r1", kind: ThreadItem["kind"] = "persona") => ({ seq, at: "2026-12-03T10:00:00Z", run_id: run, message_id: "", text, kind, goal: null, task: null }) as ThreadItem;

const goalCard = (seq: number, state: string) => ({ seq, at: null, run_id: "", message_id: "", text: "", kind: "goal", task: null, goal: { id: "g1", brief: "Ship it", state, problem: "", plan_wait: "", total: 0, tasks: [], auto_approval: { note: "" }, auto: { held_until: null } } }) as unknown as ThreadItem;

const queued = (text: string) => ({ seq: 0, at: null, run_id: "", message_id: "q1", text, kind: "queued", goal: null, task: null }) as ThreadItem;

const threadOf = (items: ThreadItem[], next?: string): Thread => ({
  persona_id: "dinesh", role: "builder", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false,
  context_tokens: 0, context_window: 0, suggestions: [], items, ...(next === undefined ? {} : { next }),
});

type Server = { newest: Thread; pages: Record<string, Thread>; asked: string[] };

function serve(server: Server) {
  page.reset({
    "/api/v1/snapshot/thread/": () => {
      const path = page.calls.at(-1)!.path;
      server.asked.push(path);
      const before = new URL(path, "http://engine").searchParams.get("before");
      if (before === null) return { status: 200, body: server.newest };
      const older = server.pages[before];
      return older ? { status: 200, body: older } : { status: 400, body: { error: { code: "invalid", message: "no such cursor" } } };
    },
  });
}

const olderButton = (host: TestElement) => host.find("button").find((node) => node.className === "older")!;
const messages = (host: TestElement) => host.find("li").filter((node) => node.className.startsWith("msg") && !node.textContent.startsWith("Replying") && !node.className.includes("pending")).map((node) => node.textContent);

function open(server: Server) {
  serve(server);
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  return { host, stop, store };
}

test("the page shows the newest page and a Show older conversation button only while the engine has more", async () => {
  const server: Server = { newest: threadOf([said(100, "newest answer")], "5-100"), pages: {}, asked: [] };
  const { host, stop } = open(server);
  await page.settle();

  assert.equal(olderButton(host).hidden, false);
  assert.equal(olderButton(host).textContent, showOlderLabel);
  assert.deepEqual(messages(host).map((text) => text.includes("newest answer")), [true]);
  stop();

  const whole: Server = { newest: threadOf([said(100, "all of it")]), pages: {}, asked: [] };
  const second = open(whole);
  await page.settle();
  assert.equal(olderButton(second.host).hidden, true);
  second.stop();
});

test("the button loads the next older page with the cursor the engine gave, keeps what was shown, puts the older items in order and says so", async () => {
  const server: Server = {
    newest: threadOf([said(100, "newest answer"), queued("waiting message")], "5-100"),
    pages: { "5-100": threadOf([said(50, "middle answer"), said(51, "middle question", "r2", "owner")], "2-50"), "2-50": threadOf([said(10, "first answer", "r3")]) },
    asked: [],
  };
  const { host, stop } = open(server);
  await page.settle();
  const scroller = host.find("div").find((node) => node.className === "scroller")!;
  Object.assign(scroller, { scrollHeight: 500, scrollTop: 0 });
  olderButton(host).fire("click");
  Object.assign(scroller, { scrollHeight: 800 });
  await page.settle();

  assert.ok(server.asked.at(-1)!.endsWith("?before=5-100"), server.asked.at(-1));
  const shown = messages(host);
  assert.equal(shown.length, 4);
  assert.deepEqual(shown.map((text) => ["first", "middle answer", "middle question", "newest", "waiting"].find((word) => text.includes(word))), ["middle answer", "middle question", "newest", "waiting"]);
  assert.equal(olderButton(host).hidden, false, "there is still an older page");
  assert.ok(page.region.textContent.includes("Showed 2 older items."), page.region.textContent);

  olderButton(host).fire("click");
  await page.settle();

  assert.ok(server.asked.at(-1)!.endsWith("?before=2-50"));
  assert.equal(messages(host).length, 5);
  assert.ok(messages(host)[0].includes("first answer"));
  assert.equal(olderButton(host).hidden, true, "the last page took the button away");
  stop();
});

test("the scroll position stays on what the owner was reading when older items are added above it", async () => {
  const server: Server = {
    newest: threadOf([said(100, "newest answer")], "5-100"),
    pages: { "5-100": threadOf([said(50, "middle answer")]) },
    asked: [],
  };
  const { host, stop } = open(server);
  await page.settle();
  const scroller = host.find("div").find((node) => node.className === "scroller")!;
  Object.assign(scroller, { scrollHeight: 500, scrollTop: 120, clientHeight: 100 });
  scroller.fire("scroll");

  olderButton(host).fire("click");
  Object.assign(scroller, { scrollHeight: 740 });
  await page.settle();

  assert.equal((scroller as unknown as { scrollTop: number }).scrollTop, 120 + 240);
  stop();
});

test("a later reload of the newest page keeps the older items that were opened and the cursor of the oldest page, and a changed card is shown once", async () => {
  const server: Server = {
    newest: threadOf([goalCard(90, "planning"), said(100, "newest answer")], "5-90"),
    pages: { "5-90": threadOf([said(50, "middle answer")], "2-50") },
    asked: [],
  };
  const { host, stop } = open(server);
  await page.settle();
  olderButton(host).fire("click");
  await page.settle();
  assert.equal(messages(host).length, 2);

  server.newest = threadOf([said(100, "newest answer"), goalCard(120, "running"), said(130, "a newer answer")], "7-120");
  server.asked.length = 0;
  page.intervals.forEach((run) => run());
  await page.settle();

  assert.equal(messages(host).length, 3, "the older item is still there");
  const cards = host.find("li").filter((node) => node.className === "thread-card");
  assert.equal(cards.length, 1, "the goal card is shown once");
  assert.ok(cards[0].textContent.includes("Running"), cards[0].textContent);
  server.asked.length = 0;
  olderButton(host).fire("click");
  await page.settle();
  assert.ok(server.asked.at(-1)!.endsWith("?before=2-50"), `the next page continues from the oldest page already shown, not the new first page: ${server.asked.at(-1)}`);
  stop();
});

test("a refused older page leaves what is shown, says why and lets the owner try again", async () => {
  const server: Server = { newest: threadOf([said(100, "newest answer")], "5-100"), pages: {}, asked: [] };
  const { host, stop } = open(server);
  await page.settle();

  olderButton(host).fire("click");
  await page.settle();

  assert.equal(messages(host).length, 1);
  const alerts = host.find("p").filter((node) => node.getAttribute("role") === "alert" && !node.hidden).map((node) => node.textContent);
  assert.ok(alerts.some((text) => text.includes("Could not read older conversation")), alerts.join("|"));
  assert.equal(olderButton(host).hidden, false);
  assert.equal(olderButton(host).getAttribute("aria-disabled"), null);
  stop();
});

test("a card that is no longer in the newest page disappears on the reload, and an older page's items stay", async () => {
  const server: Server = {
    newest: threadOf([goalCard(90, "planning"), said(100, "newest answer")], "5-90"),
    pages: { "5-90": threadOf([said(50, "middle answer")]) },
    asked: [],
  };
  const { host, stop } = open(server);
  await page.settle();
  olderButton(host).fire("click");
  await page.settle();
  assert.equal(host.find("li").filter((node) => node.className === "thread-card").length, 1);

  server.newest = { ...threadOf([said(100, "newest answer"), said(130, "a newer answer")], "5-90"), from_seq: 60 };
  page.intervals.forEach((run) => run());
  await page.settle();

  assert.equal(host.find("li").filter((node) => node.className === "thread-card").length, 0, "the card left the persona's thread");
  assert.equal(messages(host).length, 3, "the older page's message and both newest messages stay");
  stop();
});

const scrolledTo = (host: TestElement) => host.find("li").filter((node) => node.scrolled.length > 0);

test("opening at a message on an older page loads pages until it is there, puts it in the middle and marks it for a moment", async () => {
  const server: Server = {
    newest: threadOf([said(100, "newest answer")], "5-100"),
    pages: { "5-100": threadOf([said(50, "middle answer")], "2-50"), "2-50": threadOf([said(10, "the sought answer", "r3")], "1-10") },
    asked: [],
  };
  serve(server);
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  const host = new TestElement("section", page.fake);
  const timers: (() => void)[] = [];
  const real = window.setTimeout;
  window.setTimeout = ((run: () => void, delay: number) => (delay === 2000 ? timers.push(run) : real(run, delay))) as typeof window.setTimeout;
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh", 10);
  await page.settle();
  window.setTimeout = real;

  assert.deepEqual(server.asked.map((path) => new URL(path, "http://engine").searchParams.get("before")), [null, "5-100", "2-50"]);
  assert.deepEqual(scrolledTo(host).map((node) => node.textContent.includes("the sought answer")), [true]);
  assert.deepEqual(scrolledTo(host)[0]!.scrolled, [{ block: "center" }]);
  assert.equal(scrolledTo(host)[0]!.getAttribute("data-found"), "");
  const marked = scrolledTo(host)[0]!;
  timers.forEach((run) => run());
  assert.equal(marked.getAttribute("data-found"), null);
  stop();
});

test("opening at a message that is gone reads to the start and says so", async () => {
  const server: Server = { newest: threadOf([said(100, "newest answer")], "5-100"), pages: { "5-100": threadOf([said(50, "middle answer")]) }, asked: [] };
  serve(server);
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh", 10);
  await page.settle();

  assert.equal(server.asked.length, 2);
  assert.ok(host.textContent.includes("That message is not in this chat any more."));
  stop();
});
