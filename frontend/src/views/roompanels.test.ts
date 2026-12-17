import assert from "node:assert/strict";
import { test } from "node:test";

import type { Room, Task, Usage } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, room, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";
import { mountTask } from "./task.ts";
import { mountUsage } from "./usage.ts";

const page = installPage();

const people = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer");

function storeWith(rooms: Room[], tasks: Task[] = []): Store {
  const store = new Store();
  store.setPersonas(people);
  store.load(deskOf([]), null, { board: boardOf(tasks), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms } });
  return store;
}

const hoursAgo = (hours: number) => new Date(Date.now() - hours * 3600_000).toISOString();

function inbox(store: Store) {
  const host = new TestElement("section", page.fake);
  const stop = mountInbox(host as unknown as HTMLElement, store);
  const section = host.find("ul").find((node) => node.getAttribute("aria-label") === "War rooms")!;
  return { host, stop, section };
}

test("the Inbox lists a room when it opens, with its state and a link, and it is not a need", () => {
  page.reset({});
  const { host, section, stop } = inbox(storeWith([room("r1", { topic: "Who owns the limiter", opened_at: hoursAgo(1) })]));

  const rows = section.find("li");
  assert.equal(rows.length, 1);
  assert.equal(rows[0].find("a")[0].getAttribute("href"), "#/rooms/r1");
  assert.equal(rows[0].find("a")[0].textContent, "Who owns the limiter");
  assert.equal(rows[0].find("span").find((node) => node.className === "chip")?.textContent, "Talking");
  assert.ok(rows[0].textContent.includes("Dinesh and Gilfoyle"));
  assert.ok(host.textContent.includes("Waiting for you0"), "an open room is a notification, not a need");
  assert.equal(host.find("div").find((node) => node.className.includes("empty-state"))?.hidden, false, "Nothing needs you still shows");
  stop();
});

test("the Inbox says when a room ends: it stays, with its new state, for a day, and then goes", () => {
  page.reset({});
  const decided = room("r1", { state: "decided", opened_at: hoursAgo(5), ended_at: hoursAgo(2) });
  const old = room("r2", { state: "closed", opened_at: hoursAgo(40), ended_at: hoursAgo(30) });
  const { section, stop } = inbox(storeWith([decided, old]));

  assert.deepEqual(section.find("li").map((row) => row.find("span").find((node) => node.className === "chip")?.textContent), ["Decided"]);
  stop();
});

test("a room that fills the Inbox is cut at ten, newest first", () => {
  page.reset({});
  const rooms = Array.from({ length: 13 }, (_, i) => room(`r${i}`, { opened_at: hoursAgo(i + 1), topic: `T${i}` }));
  const { section, stop } = inbox(storeWith(rooms));

  const links = section.find("a").map((a) => a.textContent);
  assert.equal(links.length, 10);
  assert.deepEqual([links[0], links[9]], ["T0", "T9"]);
  stop();
});

test("a room that needs you stays in the Inbox when ten later rooms ended after it, because the badge counts it", () => {
  page.reset({});
  const needing = room("old", { state: "escalated", topic: "Still waiting", opened_at: hoursAgo(80) });
  const later = Array.from({ length: 10 }, (_, i) => room(`d${i}`, { state: "decided", topic: `Done ${i}`, opened_at: hoursAgo(i + 1), ended_at: hoursAgo(i + 1) }));
  const store = storeWith([...later, needing]);
  const { section, host, stop } = inbox(store);

  const titles = section.find("a").map((a) => a.textContent);
  assert.equal(titles.length, 10);
  assert.equal(titles[0], "Still waiting");
  assert.ok(host.textContent.includes("Waiting for you1"));
  stop();
});

test("the War rooms section comes after the requests, so an expiring request is not pushed down", () => {
  page.reset({});
  const { host, section, stop } = inbox(storeWith([room("r1")]));
  const kids = host.children.filter((child): child is TestElement => child instanceof TestElement);
  const panes = kids.find((node) => node.className === "panes")!;

  assert.ok(kids.indexOf(section) > kids.indexOf(panes));
  stop();
});

test("with no rooms the section is not there", () => {
  page.reset({});
  const { section, host, stop } = inbox(storeWith([]));

  assert.equal(section.hidden, true);
  assert.equal(host.find("h2").find((node) => node.textContent === "War rooms")?.hidden, true);
  stop();
});

test("an escalated owner room is a need: counted once, listed as Needs you, and the page no longer says nothing needs you", () => {
  page.reset({});
  const store = storeWith([room("r1", { state: "escalated", topic: "Tabs or spaces" })]);
  const { host, section, stop } = inbox(store);

  assert.equal(section.find("span").find((node) => node.className === "chip")?.textContent, "Needs you");
  assert.ok(host.textContent.includes("Waiting for you1"));
  assert.equal(store.attentionCount, 1);
  assert.equal(host.find("div").find((node) => node.className.includes("empty-state"))?.hidden, true);
  stop();
});

test("a task room's need is counted once through its task, and the task's row links the room", () => {
  page.reset({});
  const stuck = blankTask("t1", { title: "Build it", goal_id: "g1", persona_id: "dinesh", state: "changes_requested", attempts: 2, waiting: "needs you: Gilfoyle objected.", waiting_needs_you: true });
  const taskRoom = room("r1", { state: "escalated", kind: "review_pingpong", task_id: "t1", goal_id: "g1", attempt: 2 });
  const store = storeWith([taskRoom], [stuck]);
  const { host, stop } = inbox(store);

  assert.equal(store.waitingCount, 1);
  assert.ok(host.textContent.includes("Waiting for you1"));
  const tasks = host.find("ul").find((node) => node.getAttribute("aria-label") === "Tasks that need you")!;
  assert.deepEqual(tasks.find("a").map((a) => [a.textContent, a.getAttribute("href")]), [["Build it", "#/tasks/t1"], ["Open the war room", "#/rooms/r1"]]);
  stop();
});

test("a task whose room belongs to an earlier attempt has no link to it", () => {
  page.reset({});
  const stuck = blankTask("t1", { title: "Build it", goal_id: "g1", state: "changes_requested", attempts: 3, waiting: "needs you: x", waiting_needs_you: true });
  const old = room("r1", { state: "escalated", kind: "review_pingpong", task_id: "t1", attempt: 2 });
  const { host, stop } = inbox(storeWith([old], [stuck]));

  const tasks = host.find("ul").find((node) => node.getAttribute("aria-label") === "Tasks that need you")!;
  assert.deepEqual(tasks.find("a").map((a) => a.textContent), ["Build it"]);
  stop();
});

test("a topic with markup is text in the Inbox", () => {
  page.reset({});
  const { section, stop } = inbox(storeWith([room("r1", { topic: "<b>bold</b><img src=x>" })]));

  assert.ok(section.textContent.includes("<b>bold</b><img src=x>"));
  assert.equal(section.find("b").length + section.find("img").length, 0);
  stop();
});

async function taskPage(rooms: Room[], task: Task) {
  page.reset({
    "/api/v1/snapshot/task/t1": () => ({ status: 200, body: { task, receipts: [], events: [], next_after: 0, more: false } }),
  });
  const store = storeWith(rooms, [task]);
  const host = new TestElement("section", page.fake);
  const stop = mountTask(host as unknown as HTMLElement, store, "t1");
  await page.settle();
  const panel = host.find("section").find((node) => node.getAttribute("aria-label") === "War rooms");
  return { host, stop, panel, store };
}

test("the task page has a War rooms panel with the task's rooms, their state, the other party and the hold in plain words", async () => {
  const task = blankTask("t1", { title: "Build it", goal_id: "g1", persona_id: "dinesh", state: "changes_requested", attempts: 2, waiting: "in a war room: Tests", waiting_needs_you: false });
  const talking = room("r1", { state: "open", kind: "review_pingpong", task_id: "t1", attempt: 2, topic: "Tests" });
  const earlier = room("r0", { state: "decided", kind: "review_pingpong", task_id: "t1", attempt: 1, topic: "Earlier" });
  const { panel, stop } = await taskPage([talking, earlier, room("other", { task_id: "t2" })], task);

  assert.ok(panel);
  const rows = panel.find("li");
  assert.deepEqual(rows.map((row) => row.find("a")[0].getAttribute("href")), ["#/rooms/r1", "#/rooms/r0"]);
  assert.match(rows[0].textContent, /Talking/);
  assert.ok(rows[0].textContent.endsWith("Dinesh and Gilfoyle"), "a room that is still talking is not a need, so the row does not repeat the hold");
  assert.match(rows[1].textContent, /Decided/);
  assert.ok(!rows[1].textContent.includes("war room:"), "a decided room of an earlier attempt holds nothing");
  stop();
});

test("an escalated room on the task says it needs you, and a task with no rooms has no panel", async () => {
  const task = blankTask("t1", { goal_id: "g1", state: "changes_requested", attempts: 2, waiting_needs_you: true, waiting: "needs you: Gilfoyle objected." });
  const stuck = room("r1", { state: "escalated", kind: "review_pingpong", task_id: "t1", attempt: 2, ending: "Gilfoyle objected." });
  const withRoom = await taskPage([stuck], task);
  assert.match(withRoom.panel?.textContent ?? "", /Needs you: Gilfoyle objected\./);
  withRoom.stop();

  const without = await taskPage([], task);
  assert.equal(without.panel, undefined);
  without.stop();
});

test("the Usage page lists the rooms as facts: opened, decided, sent to you, closed, their runs and tokens, and no money", async () => {
  const usage: Usage = {
    as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, windows: [], personas: [],
    rooms: { opened: 4, decided: 2, to_you: 1, closed: 1, runs: 20, turns: 22, input_tokens: 5000, output_tokens: 700, cache_read_tokens: 1, cache_write_tokens: 2 },
  };
  page.reset({ "/api/v1/snapshot/usage": () => ({ status: 200, body: usage }) });
  const store = new Store();
  store.setPersonas(people);
  store.usage = usage;
  const host = new TestElement("section", page.fake);
  const stop = mountUsage(host as unknown as HTMLElement, store);
  await page.settle();

  const facts = host.byId("usage-rooms")!.find("dl")[0];
  assert.equal(facts.className, "facts usage-facts");
  assert.deepEqual(facts.find("dt").map((term) => term.textContent), ["Opened", "Decided", "Sent to you", "Closed", "Runs used", "Tokens in", "Tokens out"]);
  assert.deepEqual(facts.find("dd").map((value) => value.textContent), ["4", "2", "1", "1", "20", "5,000", "700"]);
  assert.doesNotMatch(host.textContent, /[$€£]/);
  stop();
});

test("the Usage page does not turn a window the CLI gave no number for into a confident 0 per cent", async () => {
  const usage: Usage = {
    as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, personas: [], rooms: {} as never,
    windows: [
      { kind: "five_hour", status: "window", utilization: null, resets_at: null, seen_at: "2026-12-03T12:00:00Z" },
      { kind: "seven_day", status: "window", utilization: 0, resets_at: null, seen_at: "2026-12-03T12:00:00Z" },
    ],
  };
  page.reset({ "/api/v1/snapshot/usage": () => ({ status: 200, body: usage }) });
  const store = new Store();
  store.setPersonas(people);
  store.usage = usage;
  const host = new TestElement("section", page.fake);
  const stop = mountUsage(host as unknown as HTMLElement, store);
  await page.settle();

  const meters = host.find("li").filter((row) => row.className === "meter");
  assert.equal(meters.length, 2);
  assert.equal(meters[0].getAttribute("data-level"), "unknown");
  assert.match(meters[0].textContent, /5-hour window.*Unknown/);
  assert.equal(meters[0].find("span").filter((node) => node.className === "meter-fill").length, 0, "no fill for a window with no number");
  assert.doesNotMatch(meters[0].textContent, /0%/);
  assert.match(meters[1].textContent, /Weekly window.*0% used/);
  assert.equal(meters[1].find("span").filter((node) => node.className === "meter-fill").length, 1, "an explicit zero is a real, empty bar");
  stop();
});
