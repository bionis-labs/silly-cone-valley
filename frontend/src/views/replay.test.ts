import assert from "node:assert/strict";
import { afterEach, test } from "node:test";

import type { Room, TaskPage } from "../api.ts";
import { EXIT_ID } from "../dungeonlayout.ts";
import type { DungeonInput, RoomView } from "../dungeonstate.ts";
import { sitePrefs } from "../prefs.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createReplay, STEP_MS, type Replay, type ReplayContext } from "./replay.ts";

const page = installPage();
const globals = globalThis as unknown as Record<string, unknown>;
const win = globals.window as Record<string, unknown>;

let timers: { id: number; ms: number; run: () => void }[] = [];
let nextTimer = 1;
const made: Replay[] = [];

Object.assign(page.fake, { hidden: false });
Object.assign(win, {
  matchMedia: (query: string) => ({ matches: query.includes("reduce") ? false : true }),
  setTimeout: (run: () => void, ms: number) => {
    const id = nextTimer++;
    timers.push({
      id,
      ms,
      run: () => {
        timers = timers.filter((other) => other.id !== id);
        run();
      },
    });
    return id;
  },
  clearTimeout: (id: number) => void (timers = timers.filter((timer) => timer.id !== id)),
});

const base = Date.parse("2026-12-14T14:00:00");
const at = (minutes: number) => new Date(base + minutes * 60_000).toISOString();
const event = (type: string, minutes: number, data: Record<string, unknown> = {}) => ({ seq: 1, type, v: 1, at: at(minutes), data: { task_id: "t", run_id: "r", persona_id: "", attempt: 1, commit: "c", tree: "x", checklist: [], ...data } });
const taskPage = (events: ReturnType<typeof event>[]): TaskPage => ({ task: {} as TaskPage["task"], receipts: [], events, next_after: 0, more: false }) as unknown as TaskPage;

const pages: Record<string, ReturnType<typeof event>[]> = {
  "t-a": [event("task.ready", 0), event("task.started", 1, { persona_id: "p1", attempt: 1 }), event("task.submitted", 5, { commit: "c1" })],
  "t-b": [event("task.ready", 2)],
};

const view = (id: string, title: string, over: Partial<RoomView> = {}): RoomView => ({ id, title, kind: "code", state: "waiting", label: "Waiting", personId: "", person: "", taskId: id, ...over });

const live: DungeonInput = {
  items: [
    { id: "a", deps: [] },
    { id: "b", deps: ["a"] },
  ],
  views: [view("a", "Build schema"), view("b", "Build api"), view(EXIT_ID, "Push", { kind: "exit", state: "closed", label: "Push closed", taskId: "" })],
  publishes: false,
  planned: true,
  summary: "Map of 2 tasks",
};

const item = (key: string, title: string) => ({ key, title, objective: "", criteria: [], constraints: [], scope: [], size: "S", role: "builder", kind: "code", depends_on: [], depends_on_keys: [], task_id: `t-${key}` });

const contextOf = (state = "running", versionOfB = "active", rooms: Room[] = []): ReplayContext =>
  ({
    goal: {
      id: "g1",
      state,
      plan: { rationale: "", items: [item("a", "Build schema"), item("b", "Build api")] },
      tasks: [
        { task_id: "t-a", key: "a", title: "Build schema", state: "active", persona_id: "p1", kind: "code", attempts: 1, attention: "" },
        { task_id: "t-b", key: "b", title: "Build api", state: versionOfB, persona_id: "", kind: "code", attempts: 1, attention: "" },
      ],
      published: false,
      folder_roots: [],
    },
    live,
    publishes: false,
    rooms,
  }) as unknown as ReplayContext;

const prop = (element: TestElement) => element as unknown as { value: string; max: string };
const settle = () => new Promise((resolve) => setImmediate(resolve));

async function mount(fetchTask: (id: string) => Promise<TaskPage> = async (id) => taskPage(pages[id] ?? []), context: ReplayContext = contextOf()) {
  const shown: DungeonInput[] = [];
  const spoken: string[] = [];
  const replay = createReplay({
    fetchTask,
    nameOf: (id) => ({ p1: "Dinesh" })[id] ?? id,
    show: (input) => void shown.push(input),
    announce: (text) => void spoken.push(text),
    now: () => base + 600 * 60_000,
  });
  made.push(replay);
  const element = replay.element as unknown as TestElement;
  page.body.replaceChildren(element);
  const first = replay.update(context);
  await settle();
  return { replay, element, shown, spoken, first };
}

const all = (element: TestElement): TestElement[] => element.children.filter((child): child is TestElement => child instanceof TestElement).flatMap((child) => [child, ...all(child)]);
const byClass = (element: TestElement, name: string) => all(element).filter((node) => (node.className || node.getAttribute("class") || "").split(" ").includes(name));
const only = (element: TestElement, name: string) => byClass(element, name)[0] as TestElement;
const speedButton = (element: TestElement, speed: number) => byClass(element, "replay-speed").find((button) => button.getAttribute("data-speed") === String(speed)) as TestElement;

afterEach(() => {
  for (const replay of made.splice(0)) replay.destroy();
  timers = [];
  sitePrefs.set({ motion: "system" });
  page.fake.hidden = false;
});

test("while tasks are read the bar says how many, shows no controls and the map stays live", async () => {
  const waiting: (() => void)[] = [];
  const { element, first } = await mount(
    (id) =>
      new Promise<TaskPage>((resolve) => {
        waiting.push(() => resolve(taskPage(pages[id])));
      }),
  );

  assert.equal(only(element, "replay-line").textContent, "Reading 0 of 2 tasks");
  assert.equal(only(element, "replay-line").hidden, false);
  assert.equal(only(element, "replay-controls").hidden, true);
  assert.equal(first, live);

  waiting[0]();
  await settle();
  assert.equal(only(element, "replay-line").textContent, "Reading 1 of 2 tasks");
});

test("once read, the slider rests on the live end, says so in words and the map keeps the live input", async () => {
  const { element, first, shown } = await mount();
  const slider = only(element, "replay-slider");

  assert.equal(only(element, "replay-controls").hidden, false);
  assert.equal(only(element, "replay-line").hidden, true);
  assert.equal(prop(slider).max, "4");
  assert.equal(slider.getAttribute("aria-label"), "Replay position");
  assert.match(slider.getAttribute("aria-valuetext") ?? "", /^Live map\. Step 4 of 4: /);
  assert.equal(first, live);
  assert.equal(shown.length, 0);
  assert.equal(only(element, "replay-back").hidden, true);
});

test("stepping back shows a replay of the map, says the step once and keeps the names the map shows", async () => {
  const { element, shown, spoken } = await mount();
  only(element, "replay-previous").click();

  assert.equal(shown.length, 1);
  assert.equal(shown[0].replay, true);
  assert.equal(spoken.length, 1);
  assert.match(spoken[0], /^Step 3 of 4: /);
  assert.equal(only(element, "replay-slider").getAttribute("aria-valuetext"), spoken[0]);
  assert.equal(only(element, "replay-back").hidden, false);

  only(element, "replay-previous").click();
  only(element, "replay-previous").click();
  assert.match(spoken[2], /^Step 1 of 4: /);
  assert.match(spoken[2], /Build schema/);
  only(element, "replay-previous").click();
  assert.equal(spoken.length, 4);
  assert.match(spoken[3], /^Start: /);
  assert.equal(only(element, "replay-previous").disabled, true);
  assert.match(only(element, "replay-value").textContent, /^Start: /);
});

test("scrubbing the slider moves the map as it goes and announces when the move ends, never on the way", async () => {
  const { element, shown, spoken } = await mount();
  const slider = only(element, "replay-slider");

  prop(slider).value = "2";
  slider.fire("input");
  slider.fire("input");
  assert.equal(shown.length, 2);
  assert.equal(spoken.length, 0);
  assert.match(slider.getAttribute("aria-valuetext") ?? "", /^Step 2 of 4: Dinesh/);

  slider.fire("change");
  assert.equal(spoken.length, 1);
  assert.match(spoken[0], /^Step 2 of 4: /);
});

test("Back to now returns the live map, says so and puts focus on the slider", async () => {
  const { element, shown, spoken } = await mount();
  only(element, "replay-previous").click();
  only(element, "replay-back").click();

  assert.equal(shown.at(-1), live);
  assert.equal(spoken.at(-1), "Back on the live map.");
  assert.equal(only(element, "replay-back").hidden, true);
  assert.match(only(element, "replay-slider").getAttribute("aria-valuetext") ?? "", /^Live map\. /);
  assert.equal(page.fake.activeElement, only(element, "replay-slider"));
});

test("Play runs one timer at STEP_MS a step, a faster speed shortens it, and the automatic steps are never announced", async () => {
  sitePrefs.set({ motion: "full" });
  const { element, shown, spoken } = await mount();
  only(element, "replay-play").click();

  assert.equal(timers.length, 1);
  assert.equal(timers[0].ms, STEP_MS);
  assert.equal(only(element, "replay-play").textContent, "Pause");
  assert.equal(shown.at(-1)?.replay, true);

  speedButton(element, 2).click();
  assert.equal(timers.length, 1);
  assert.equal(timers[0].ms, STEP_MS / 2);
  assert.equal(speedButton(element, 2).getAttribute("aria-pressed"), "true");
  assert.equal(speedButton(element, 1).getAttribute("aria-pressed"), "false");

  const before = shown.length;
  timers[0].run();
  assert.equal(shown.length, before + 1);
  assert.equal(timers.length, 1);
  assert.deepEqual(spoken, []);

  only(element, "replay-play").click();
  assert.equal(timers.length, 0);
  assert.equal(only(element, "replay-play").textContent, "Play");
});

test("playing to the end stops by itself and leaves no timer behind", async () => {
  sitePrefs.set({ motion: "full" });
  const { element } = await mount();
  only(element, "replay-play").click();
  for (let guard = 0; guard < 10 && timers.length > 0; guard++) timers[0].run();

  assert.equal(timers.length, 0);
  assert.equal(only(element, "replay-play").textContent, "Play");
  assert.match(only(element, "replay-value").textContent, /^Step 4 of 4: /);
  assert.equal(only(element, "replay-next").disabled, true);
});

test("a hidden page holds the timer and showing it again picks the playback up", async () => {
  sitePrefs.set({ motion: "full" });
  const { element } = await mount();
  page.fake.hidden = true;
  only(element, "replay-play").click();
  assert.equal(timers.length, 0);

  page.fake.hidden = false;
  for (const listener of page.documentListeners.get("visibilitychange") ?? []) listener({});
  assert.equal(timers.length, 1);
});

test("with Motion off there is no Play and no speed, nothing advances by itself, and the step buttons and slider still work", async () => {
  sitePrefs.set({ motion: "reduced" });
  const { element, shown, spoken } = await mount();

  assert.equal(only(element, "replay-play").hidden, true);
  assert.equal(only(element, "replay-speeds").hidden, true);
  only(element, "replay-previous").click();
  only(element, "replay-previous").click();
  assert.equal(timers.length, 0);
  assert.equal(shown.length, 2);
  assert.match(spoken[1], /^Step 2 of 4: /);
  only(element, "replay-next").click();
  assert.match(spoken[2], /^Step 3 of 4: /);
});

test("turning Motion off while playing pauses at once", async () => {
  sitePrefs.set({ motion: "full" });
  const { element } = await mount();
  only(element, "replay-play").click();
  assert.equal(timers.length, 1);

  sitePrefs.set({ motion: "reduced" });
  assert.equal(timers.length, 0);
  assert.equal(only(element, "replay-play").hidden, true);
});

test("new events extend the end of the bar and leave the cursor where the owner put it", async () => {
  let more = false;
  const { replay, element, shown } = await mount(async (id) => taskPage(id === "t-b" && more ? [...pages["t-b"], event("task.started", 3, { persona_id: "p1", attempt: 1 }), event("task.submitted", 4, { commit: "c2" })] : (pages[id] ?? [])));
  only(element, "replay-previous").click();
  only(element, "replay-previous").click();
  const slider = only(element, "replay-slider");
  assert.equal(prop(slider).max, "4");

  more = true;
  const input = replay.update(contextOf("running", "checking"));
  await settle();

  assert.equal(prop(slider).max, "6");
  assert.equal(prop(slider).value, "2");
  assert.match(slider.getAttribute("aria-valuetext") ?? "", /^Step 2 of 6: /);
  assert.equal(input.replay, true);
  assert.equal(shown.at(-1)?.replay, true);
});

test("a task that cannot be read is named in a plain line and the rest still replays", async () => {
  const { element } = await mount(async (id) => {
    if (id === "t-b") throw new Error("gone");
    return taskPage(pages[id]);
  });

  assert.equal(only(element, "replay-line").hidden, false);
  assert.equal(only(element, "replay-line").textContent, "Could not read 1 task, so the replay leaves it out.");
  assert.equal(only(element, "replay-controls").hidden, false);
});

test("a goal that is still a draft has no replay at all", async () => {
  const { element } = await mount(undefined, contextOf("draft"));
  assert.equal(element.hidden, true);
});

test("war rooms of the goal come from the store and make steps without another read", async () => {
  const room = { id: "w1", goal_id: "g1", task_id: "t-a", other_task_id: "t-b", opened_at: at(3), ended_at: at(4) } as unknown as Room;
  const { element } = await mount(undefined, contextOf("running", "active", [room]));
  assert.equal(prop(only(element, "replay-slider")).max, "6");
});
