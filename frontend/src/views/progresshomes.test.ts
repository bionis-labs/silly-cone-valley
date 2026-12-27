import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona, Task, TaskPage, Thread } from "../api.ts";
import type { AnyEvent } from "../events.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, task as blankTask } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createDock } from "./dock.ts";
import { mountPersona } from "./persona.ts";
import { mountTask } from "./task.ts";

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

const at = "2026-12-08T14:02:00Z";
type Item = { text: string; state: string };
const kept = (runId: string, items: Item[]) => ({ run_id: runId, at, items });
const cache: Item[] = [{ text: "Read the store", state: "done" }, { text: "Write the cache tests", state: "doing" }, { text: "Wire it", state: "pending" }];

const thread = (personaId: string, role: string): Thread => ({
  persona_id: personaId, role, conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false, background: [], context_tokens: 0, context_window: 0, suggestions: [], items: [],
});

const listSet = (personaId: string, runId: string, items: Item[], taskId = "", seq = 30): AnyEvent => ({
  seq, type: "progress.set", v: 1, at, data: { persona_id: personaId, run_id: runId, task_id: taskId, items: items as never },
});

const ended = (personaId: string): AnyEvent => ({ seq: 40, type: "persona.conversation_ended", v: 1, at, data: { persona_id: personaId, session: "s" } });

function storeOf(personas: Persona[], tasks: Task[] = [], runs = [run("r1", "dinesh")]) {
  const store = new Store();
  store.setPersonas(personas);
  store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
  return store;
}

const summaryOf = (root: TestElement) => root.find("summary").find((node) => node.className === "progress-summary")!;
const itemsOf = (root: TestElement) => root.find("li").filter((node) => node.className === "progress-item").map((node) => node.textContent);

test("the task page has a Progress section with the count, when it was set and every item, and none without a list", async () => {
  let body: TaskPage = { task: blankTask("task-1", { state: "active", persona_id: "dinesh", run_id: "r1", progress: kept("r1", cache) }), receipts: [], events: [], next_after: 0, more: false };
  page.reset({ "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
  const store = storeOf([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  const host = new TestElement("section", page.fake);
  const stop = mountTask(host as unknown as HTMLElement, store, "task-1");
  await page.settle();

  const section = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "task-progress-title")!;
  assert.equal(section.find("h2")[0].textContent, "Progress");
  assert.match(section.find("p")[0].textContent, /^1 of 3 done\. Set at .+\.$/);
  assert.deepEqual(itemsOf(section), ["Done, Read the store", "Doing, Write the cache tests", "To do, Wire it"]);

  body = { ...body, task: { ...body.task, progress: kept("r1", [{ text: "Read the store", state: "done" }, { text: "Write the cache tests", state: "done" }]) } };
  store.ingest(listSet("dinesh", "r1", [], "task-1"));
  await new Promise((resolve) => setTimeout(resolve, 200));
  await page.settle();
  const again = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "task-progress-title")!;
  assert.deepEqual(itemsOf(again), ["Done, Read the store", "Done, Write the cache tests"], "a list set for the task reads the task again");
  assert.ok(page.calls.some((call) => call.path === "/api/v1/snapshot/board"), "and the board, which the Floor reads");
  stop();

  page.reset({ "/api/v1/snapshot/task/task-1": () => ({ status: 200, body: { ...body, task: { ...body.task, progress: null } } }) });
  const bare = new TestElement("section", page.fake);
  const stopBare = mountTask(bare as unknown as HTMLElement, store, "task-1");
  await page.settle();
  assert.equal(bare.find("h2").some((node) => node.textContent === "Progress"), false);
  stopBare();
});

test("a list handed in with open steps reads as done on the task page, and a later attempt says which one it is from", async () => {
  const submitted = { seq: 9, type: "task.submitted", v: 1, at, data: { task_id: "task-1", run_id: "r1", commit: "c", tree: "t", checklist: [] } };
  const started = (run_id: string, attempt: number, seq: number) => ({ seq, type: "task.started", v: 1, at, data: { task_id: "task-1", run_id, persona_id: "dinesh", attempt } });
  const read = async (over: Partial<Task>, events: object[]) => {
    const body: TaskPage = { task: blankTask("task-1", { persona_id: "dinesh", progress: kept("r1", [...cache, { text: "Ask for a key", state: "blocked" }]), ...over }), receipts: [], events, next_after: 0, more: false };
    page.reset({ "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
    const host = new TestElement("section", page.fake);
    const stop = mountTask(host as unknown as HTMLElement, storeOf([{ id: "dinesh", name: "Dinesh", role: "builder" }]), "task-1");
    await page.settle();
    const section = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "task-progress-title")!;
    stop();
    return { meta: section.find("p")[0].textContent, items: itemsOf(section) };
  };
  const closed = ["Done, Read the store", "Done, Write the cache tests", "Done, Wire it", "Blocked, Ask for a key"];

  const merged = await read({ state: "done", attempts: 1 }, [started("r1", 1, 8), submitted]);
  assert.match(merged.meta, /^3 of 4 done, 1 blocked\. Handed in at [^,]+(, [^,]+)*\.$/);
  assert.doesNotMatch(merged.meta, /attempt/);
  assert.deepEqual(merged.items, closed);

  const again = await read({ state: "active", attempts: 2, run_id: "r2" }, [started("r1", 1, 8), submitted, started("r2", 2, 10)]);
  assert.match(again.meta, /^3 of 4 done, 1 blocked\. Handed in at .+, attempt 1\.$/);
  assert.deepEqual(again.items, closed);

  const cancelled = await read({ state: "cancelled", attempts: 1 }, [started("r1", 1, 8)]);
  assert.match(cancelled.meta, /^1 of 4 done, 1 blocked\. Set at .+\.$/);
  assert.deepEqual(cancelled.items.slice(1, 3), ["Doing, Write the cache tests", "To do, Wire it"]);
});

test("the persona page has one line that opens into the list, keeps itself open across updates and says nothing aloud", async () => {
  page.reset({
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread("dinesh", "builder") }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: "dinesh", notes: [], log: [] } }),
  });
  const store = storeOf([{ id: "dinesh", name: "Dinesh", role: "builder" }], [blankTask("t1", { state: "active", persona_id: "dinesh", run_id: "r1", progress: kept("r1", cache) })]);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();

  const line = host.byId("persona-progress")!;
  assert.equal(line.tag, "details");
  assert.equal(line.hidden, false);
  assert.equal(summaryOf(host).textContent, "Progress: 1 of 3 done, doing: Write the cache tests");
  assert.equal(summaryOf(host).find("bdi")[0].textContent, "Write the cache tests");
  assert.deepEqual(itemsOf(host), ["Done, Read the store", "Doing, Write the cache tests", "To do, Wire it"]);

  line.setAttribute("open", "");
  const summary = summaryOf(host);
  store.load(deskOf([run("r1", "dinesh")]), null, { board: boardOf([blankTask("t1", { state: "active", persona_id: "dinesh", run_id: "r1", progress: kept("r1", cache.map((item) => ({ ...item, state: "done" }))) })]), usage: {} as never, goals: [] });
  await page.settle();
  assert.equal(summaryOf(host).textContent, "Progress: 3 of 3 done");
  assert.equal(host.byId("persona-progress"), line, "the same disclosure, so it stays open");
  assert.equal(line.getAttribute("open"), "");
  assert.equal(summaryOf(host), summary, "the summary is updated in place, so focus on it stays");
  assert.equal(page.region.textContent, "", "an update is not announced");
  stop();
});

test("a conversation's list comes from its event, and New conversation hides the line", async () => {
  page.reset({
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread("dinesh", "builder") }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: "dinesh", notes: [], log: [] } }),
  });
  const store = storeOf([{ id: "dinesh", name: "Dinesh", role: "builder" }], [], []);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();
  assert.equal(host.byId("persona-progress")!.hidden, true, "no list, no line");

  store.ingest(listSet("dinesh", "c1", [{ text: "Find the flaky test", state: "doing" }, { text: "Ask about CI", state: "blocked" }]));
  await page.settle();
  assert.equal(summaryOf(host).textContent, "Progress: 0 of 2 done, 1 blocked, doing: Find the flaky test");
  store.ingest(ended("dinesh"));
  await page.settle();
  assert.equal(host.byId("persona-progress")!.hidden, true);
  stop();
});

test("the dock shows the host's progress line above their questions", async () => {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread("erlich", "host") }) });
  const store = storeOf([{ id: "erlich", name: "Erlich", role: "host", progress: kept("c9", [{ text: "Plan the cache goal", state: "doing" }]) }], [], []);
  const app = new TestElement("div", page.fake);
  const aside = new TestElement("aside", page.fake);
  aside.setAttribute("id", "dock");
  const toggle = new TestElement("button", page.fake);
  createDock(store, {
    app: app as unknown as HTMLElement,
    pane: aside as unknown as HTMLElement,
    toggle: toggle as unknown as HTMLElement,
    prefs: memoryPrefs({ shortcuts: true, dockPersona: "erlich", dockSeq: 0 }).prefs,
    route: () => ({ name: "floor" }) as never,
    wide: { matches: true, addEventListener: () => undefined },
    modalOpen: () => false,
    visibility: { visible: () => true, addEventListener: () => undefined },
    keys: { addEventListener: () => undefined },
  });
  toggle.fire("click");
  await page.settle();
  const line = aside.byId("dock-progress")!;
  assert.equal(line.hidden, false);
  assert.equal(summaryOf(aside).textContent, "Progress: 0 of 1 done, doing: Plan the cache goal");
  assert.equal((line.parent as TestElement).className, "dock-chat");
  assert.equal((line.parent as TestElement).children[0], line);
});
