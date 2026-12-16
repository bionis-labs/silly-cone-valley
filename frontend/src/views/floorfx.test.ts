import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Goal, Persona } from "../api.ts";
import type { AnyEvent } from "../events.ts";
import { DRILL_NOTE, DRILL_STAY } from "../floordrill.ts";
import { HEADS_MS, NOTE_MS, RECEIVE_MS, SHIP_MS, SIREN_MS } from "../floorcelebrate.ts";
import { IDLE_MIN } from "../flooridle.ts";
import { COLOURS } from "../floorconfetti.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, goal, run, task, team } from "../testing/floorkit.ts";
import type { Recorded } from "../testing/recording.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

const WALL = Date.parse("2026-12-04T12:00:00Z");
const iso = (ms: number) => new Date(ms).toISOString();

type Options = { reduced?: boolean; visible?: boolean; mode?: "map" | "list"; goals?: Goal[]; choice?: boolean; people?: Persona[]; wander?: (() => number) | null };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: options.visible ?? true, width: 1000, height: 760, time: 1000, wall: WALL, wander: options.wander ?? null }, { floorView: options.mode ?? "map", motion: options.choice === false ? "reduced" : "system" });
  const store = new Store();
  store.effectEnv = { wall: () => t.state.wall };
  store.setPersonas(options.people ?? roster);
  store.load({ ...deskOf([run("r9", "dinesh", { state: "ended" })]), as_of_seq: 1 }, null, { board: boardOf([task("t1", { persona_id: "dinesh", title: "Fix the door", goal_id: "g1" })]), usage: {} as never, goals: options.goals ?? [goal("g1", { brief: "Ship the thing" })] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    store,
    host,
    stop,
    elapse(ms: number, slice = 50) {
      for (let spent = 0; spent < ms - 1e-6; spent += slice) {
        t.state.time = (t.state.time ?? 0) + slice;
        t.advance(slice);
        t.flush();
      }
    },
  };
}

type Harness = ReturnType<typeof open>;

let seq = 100;
const at = (h: Harness, offset = 0) => iso(h.t.state.wall + offset);
const shipped = (h: Harness, goalId = "g1", offset = 0): AnyEvent => ({ seq: (seq += 1), type: "goal.shipped", v: 1, at: at(h, offset), data: { goal_id: goalId, branch: "b", pull_request: "", compare: "" } });
const probed = (h: Harness): AnyEvent => ({ seq: (seq += 1), type: "run.breaker_tripped", v: 1, at: at(h), data: { run_id: "r9", breaker: "forbidden", action: "freeze", tool: "Read", count: 3, detail: "d", enforced: true } });
const taskTrip = (h: Harness): AnyEvent => ({ seq: (seq += 1), type: "task.breaker_tripped", v: 1, at: at(h), data: { task_id: "t1", breaker: "containment", action: "freeze", count: 3, detail: "d", enforced: true } });
const opened = (h: Harness): AnyEvent => ({ seq: (seq += 1), type: "room.opened", v: 1, at: at(h), data: { room_id: "rm", trigger: { kind: "owner", task_id: "", other_task_id: "", goal_id: "", project_id: "", attempt: 0 }, parties: ["dinesh", "gilfoyle"], moderator: "erlich", topic: "t", facts: "f", state: "open", ending: "" } });

const stageOf = (host: TestElement) => host.find("div").find((node) => node.className === "floor-stage")!;
const canvasOf = (host: TestElement) => stageOf(host).find("canvas")[0] as unknown as Recorded;
const TOAST_MS = 8000;
const officeNode = (host: TestElement) => host.find("p").find((candidate) => candidate.className === "floor-toast")!;
const office = (host: TestElement) => {
  const node = officeNode(host);
  return node.hidden ? null : node.find("bdi")[0].textContent;
};
const lastFrame = (h: Harness) => {
  const calls = canvasOf(h.host).calls;
  return calls.slice(calls.map((call) => call.name).lastIndexOf("clearRect"));
};
const notices = (h: Harness) => lastFrame(h).filter((call) => call.name === "fillRect" && call.fill === "#fff3c4").length;
const sleepStrokes = (h: Harness) => lastFrame(h).filter((call) => call.name === "stroke").length;
const confetti = (h: Harness) => canvasOf(h.host).calls.filter((call) => call.name === "fillRect" && COLOURS.includes(call.fill as (typeof COLOURS)[number]));
const clearCalls = (h: Harness) => canvasOf(h.host).calls.splice(0);
const motionButton = (host: TestElement) => host.find("button").find((button) => button.className.split(" ").includes("floor-motion"))!;
const showMap = (host: TestElement) => host.find("button").find((button) => button.className === "floor-show-map")!;

test("a push that goes out while the Map is open drops confetti, says so once, and the show ends by itself", () => {
  const h = open();
  clearCalls(h);
  h.store.ingest(shipped(h));
  assert.deepEqual(h.t.spoken, ["The goal Ship the thing was pushed."]);
  assert.equal(office(h.host), "The goal Ship the thing was pushed.");
  assert.ok(h.t.frames.length > 0, "the frame chain is running");
  h.elapse(1500);
  assert.ok(confetti(h).length > 0, "confetti is drawn");
  h.elapse(SHIP_MS);
  clearCalls(h);
  h.elapse(500);
  assert.equal(confetti(h).length, 0, "no confetti once the time is up");
  assert.equal(h.t.frames.length, 0, "and the chain has stopped: nothing is asked of the browser");
  assert.deepEqual(h.t.spoken, ["The goal Ship the thing was pushed."], "never said twice");
});

test("every frame of the celebration draws at most 120 pieces, and the paints come at most 30 a second", () => {
  const h = open();
  h.store.ingest(shipped(h));
  const draws = h.t.draws.length;
  let most = 0;
  for (let i = 0; i < 100; i++) {
    clearCalls(h);
    h.elapse(10, 10);
    most = Math.max(most, confetti(h).length);
  }
  assert.ok(most > 0 && most <= 120, String(most));
  const painted = h.t.draws.length - draws;
  assert.ok(painted <= 32, `${painted} paints in one second`);
});

test("the people of the pitch deck and the bullpen cheer in the done pose while it lasts, and sit back after", () => {
  const h = open();
  h.store.ingest(shipped(h));
  h.elapse(600);
  const drawn = canvasOf(h.host).calls.filter((call) => call.name === "drawImage").length;
  assert.ok(drawn > 0);
  h.elapse(SHIP_MS + 500);
  clearCalls(h);
  h.elapse(100);
  assert.equal(canvasOf(h.host).calls.filter((call) => call.name === "drawImage").length, 0, "nothing needs repainting once everyone sits as before");
});

test("with Motion off or reduced motion a push is a line of words and nothing moves: no confetti, no frame chain", () => {
  for (const reduced of [true, false]) {
    const h = open({ reduced });
    if (!reduced) motionButton(h.host).fire("click");
    h.t.flush();
    clearCalls(h);
    h.store.ingest(shipped(h));
    assert.deepEqual(h.t.spoken, ["The goal Ship the thing was pushed."], `reduced ${reduced}`);
    assert.equal(office(h.host), "The goal Ship the thing was pushed.");
    h.elapse(1500);
    assert.equal(confetti(h).length, 0);
    assert.equal(h.t.frames.length, 0);
  }
});

test("turning Motion off in the middle of a celebration ends it at once, and turning it on again does not bring it back", () => {
  const h = open();
  h.store.ingest(shipped(h));
  h.elapse(1000);
  assert.ok(h.t.frames.length > 0);
  motionButton(h.host).fire("click");
  h.elapse(100);
  clearCalls(h);
  h.elapse(100);
  assert.equal(confetti(h).length, 0);
  assert.equal(h.t.frames.length, 0);
  motionButton(h.host).fire("click");
  h.elapse(200);
  assert.equal(confetti(h).length, 0);
});

test("the line goes quiet by itself after eight seconds, and every timer of the note is gone after thirty", () => {
  const h = open();
  h.store.ingest(shipped(h));
  assert.equal(office(h.host), "The goal Ship the thing was pushed.");
  h.elapse(TOAST_MS - 100);
  assert.notEqual(office(h.host), null);
  h.elapse(200);
  assert.equal(office(h.host), null);
  h.elapse(NOTE_MS);
  assert.equal(h.t.timers.length, 0);
});

test("a replay shows nothing: an event the page had already seen at load, an old one and one that arrives while the page is hidden", () => {
  const h = open();
  h.store.ingest({ ...shipped(h), seq: 1 });
  assert.equal(h.t.frames.length, 0, "at or before the loaded snapshot");
  h.store.ingest(shipped(h, "g1", -RECEIVE_MS - 1));
  assert.equal(h.t.frames.length, 0, "older than ten seconds when it arrives");
  h.t.state.visible = false;
  h.t.changed();
  h.store.ingest(shipped(h));
  h.t.state.visible = true;
  h.t.changed();
  h.elapse(500);
  assert.equal(confetti(h).length, 0, "hidden when it came");
  assert.deepEqual(h.t.spoken, []);
  assert.equal(office(h.host), null);
});

test("marks that were already there when the Map first looked are never played", () => {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: false, visible: true, width: 1000, height: 760, time: 1000, wall: WALL }, { floorView: "map", motion: "system" });
  const store = new Store();
  store.effectEnv = { wall: () => t.state.wall, visible: () => true };
  store.setPersonas(roster);
  store.load({ ...deskOf([]), as_of_seq: 1 }, null, { board: boardOf([]), usage: {} as never, goals: [goal("g1", { brief: "Ship the thing" })] });
  store.ingest({ seq: 50, type: "goal.shipped", v: 1, at: iso(WALL), data: { goal_id: "g1", branch: "", pull_request: "", compare: "" } });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  assert.equal(t.frames.length, 0);
  assert.deepEqual(t.spoken, []);
});

test("with the List showing, a push is not drawn or announced, and the Map later shows nothing of it", () => {
  const h = open({ mode: "list" });
  h.store.ingest(shipped(h));
  h.t.flush();
  assert.deepEqual(h.t.spoken, []);
  assert.equal(h.t.frames.length, 0);
  showMap(h.host).fire("click");
  h.elapse(500);
  assert.equal(confetti(h).length, 0);
  assert.deepEqual(h.t.spoken, []);
});

test("a second push during a celebration waits for it and is announced once; a third while one waits is dropped", () => {
  const h = open();
  h.store.ingest(shipped(h));
  h.elapse(1000);
  h.store.ingest(shipped(h));
  h.elapse(500);
  h.store.ingest(shipped(h));
  assert.equal(h.t.spoken.length, 3, "each push that was admitted is announced the once it arrives");
  h.elapse(SHIP_MS - 1500 + 1000);
  clearCalls(h);
  h.elapse(300);
  assert.ok(confetti(h).length > 0, "the waiting celebration plays after the first");
  h.elapse(2 * SHIP_MS);
  clearCalls(h);
  h.elapse(500);
  assert.equal(confetti(h).length, 0, "the dropped third never plays: after two celebrations it is over");
  assert.equal(h.t.frames.length, 0);
});

test("a goal whose name is hostile is shown as visible text only, in the words, the live region and Details", () => {
  const h = open({ goals: [goal("g1", { brief: "evil‮name​\u0007 go" })] });
  h.store.ingest(shipped(h));
  const words = h.t.spoken[0];
  assert.match(words, /<U\+202E>/);
  assert.doesNotMatch(words + (office(h.host) ?? ""), /[‪-‮⁦-⁩​-‏\u0000-\u001F]/);
  assert.equal(office(h.host), words);
});

test("a breaker that freezes someone puts a siren on the floor for its time and says so once; the frames stop with it", () => {
  const h = open();
  clearCalls(h);
  h.store.ingest(probed(h));
  assert.deepEqual(h.t.spoken, [`A circuit breaker stopped Dinesh.${DRILL_NOTE}`]);
  assert.equal(office(h.host), `A circuit breaker stopped Dinesh.${DRILL_NOTE}`);
  h.t.flush();
  h.elapse(1000);
  assert.ok(canvasOf(h.host).calls.length > 0, "the siren and its neighbours are drawn");
  const strokes = sleepStrokes(h);
  h.elapse((SIREN_MS + DRILL_STAY + 30) * 1000 - 1000);
  assert.equal(h.t.frames.length, 0, "the siren and the drill are over and nothing moves");
  assert.ok(sleepStrokes(h) > strokes, "when it ends the neighbours who looked are drawn as they were, with their sleep marks");
  assert.deepEqual(h.t.spoken, [`A circuit breaker stopped Dinesh.${DRILL_NOTE}`]);
});

test("a task breaker names the task, and the run breaker of the same incident is not a second siren", () => {
  const h = open();
  h.store.ingest(taskTrip(h));
  assert.deepEqual(h.t.spoken, [`A circuit breaker stopped the task Fix the door.${DRILL_NOTE}`]);
  h.store.ingest(probed(h));
  assert.equal(h.t.spoken.length, 1, "one incident, one line");
});

test("a siren with Motion off is the words only", () => {
  const h = open({ reduced: true });
  h.store.ingest(probed(h));
  h.t.flush();
  assert.deepEqual(h.t.spoken, ["A circuit breaker stopped Dinesh."]);
  assert.equal(h.t.frames.length, 0);
});

test("a war room opening turns the heads of the people near the Fishbowl for a few seconds, says so once, and ends with one timer and no frames", () => {
  const h = open();
  h.store.ingest(opened(h));
  const words = "A war room opened in the Fishbowl. People nearby looked towards it.";
  assert.deepEqual(h.t.spoken, [words]);
  assert.equal(office(h.host), words);
  h.t.flush();
  assert.equal(h.t.frames.length, 0, "heads are static: the end is one timer, not a frame chain");
  assert.ok(notices(h) > 0, "the marks are drawn");
  h.elapse(HEADS_MS + 500);
  assert.equal(h.t.frames.length, 0);
  assert.equal(notices(h), 0, "and gone when the time is up");
});

test("with Motion off the war room line says only what is always true", () => {
  const h = open({ reduced: true });
  h.store.ingest(opened(h));
  h.t.flush();
  assert.deepEqual(h.t.spoken, ["A war room opened in the Fishbowl."]);
  assert.equal(office(h.host), "A war room opened in the Fishbowl.");
});

const bullpenThree = roster.filter((person) => ["erlich", "gwart", "russ"].includes(person.id));
const wandering = { people: bullpenThree, wander: () => 0 };

test("a person who has walked off to a break at the time a room opens gets no mark at their desk, and the line does not say people looked", () => {
  const before = open(wandering);
  before.store.ingest(opened(before));
  before.t.flush();
  assert.equal(notices(before), 2, "the two who sit at their desks look");
  assert.match(office(before.host)!, /looked towards it/);
  const h = open(wandering);
  h.elapse((IDLE_MIN + 2) * 1000, 100);
  h.store.ingest(opened(h));
  h.t.flush();
  assert.equal(notices(h), 0, "both have gone, nobody is at the desk to look");
  assert.equal(office(h.host), "A war room opened in the Fishbowl.");
  assert.deepEqual(h.t.spoken, ["A war room opened in the Fishbowl."]);
});

test("nothing is scheduled while no effect is active: no frame, and no timer but the note's own", () => {
  const h = open();
  h.elapse(3000);
  assert.equal(h.t.frames.length, 0);
  h.store.ingest(shipped(h));
  h.elapse(SHIP_MS + 1000);
  assert.equal(h.t.frames.length, 0);
  assert.ok(h.t.timers.length <= 2, "only the note's expiry and the line's may wait");
  h.store.ingest(probed(h));
  h.t.flush();
  assert.ok(h.t.timers.length <= 4, "a siren adds one timer for its end and the drill one for its own, no more");
  h.elapse(SIREN_MS + DRILL_STAY * 1000 + 30_000);
  assert.ok(h.t.timers.length <= 2);
  assert.equal(h.t.frames.length, 0);
});

test("when the last frame of a celebration is drawn the clock may already be past its end: the canvas is repainted clean and the chain stops", () => {
  const h = open();
  h.store.ingest(shipped(h));
  h.elapse(SHIP_MS - 70, 10);
  assert.ok(confetti(h).length > 0, "still falling");
  const drawn = h.t.env.drawn;
  let armed = true;
  h.t.env.drawn = (ms) => {
    drawn(ms);
    if (!armed) return;
    armed = false;
    h.t.state.wall += 500;
  };
  h.t.state.wall += 40;
  for (let i = 0; i < 10 && h.t.frames.length > 0; i++) h.t.flush();
  assert.equal(armed, false, "the clock jumped inside a paint");
  assert.equal(h.t.frames.length, 0);
  assert.equal(lastFrame(h).filter((call) => call.name === "fillRect" && COLOURS.includes(call.fill as (typeof COLOURS)[number])).length, 0, "the last thing on the canvas is a clean floor");
});

test("people who cheer lose their sleep marks while they cheer and have them back after", () => {
  const h = open();
  const calm = sleepStrokes(h);
  assert.ok(calm > 0);
  h.store.ingest(shipped(h));
  h.elapse(1000);
  assert.ok(sleepStrokes(h) < calm, "the cheerers' z marks are gone");
  h.elapse(SHIP_MS + 500);
  assert.equal(sleepStrokes(h), calm);
});

test("a hidden page in the middle of a celebration stops asking for frames and shows none of it later", () => {
  const h = open();
  h.store.ingest(shipped(h));
  h.elapse(500);
  h.t.state.visible = false;
  h.t.changed();
  h.t.flush();
  assert.equal(h.t.frames.length, 0);
  h.t.state.visible = true;
  h.t.changed();
  h.elapse(200);
  clearCalls(h);
  h.elapse(200);
  assert.equal(confetti(h).length, 0);
});

test("leaving the Floor in the middle of an effect leaves no frame and no timer", () => {
  const h = open();
  h.store.ingest(shipped(h));
  h.elapse(500);
  h.stop();
  h.elapse(200);
  assert.equal(h.t.frames.length, 0);
  assert.equal(h.t.timers.length, 0);
});

test("the Just now line is one quiet paragraph, not a live region: it is hidden before, keeps its node through a selection, and the words are spoken only through the one announcement", () => {
  const h = open();
  const node = () => officeNode(h.host);
  const line = node();
  assert.equal(line.hidden, true);
  h.store.ingest(shipped(h));
  assert.equal(node(), line, "the same node is updated in place");
  assert.equal(line.hidden, false);
  assert.equal(line.getAttribute("aria-live"), null);
  assert.equal(line.getAttribute("role"), null);
  assert.equal(line.find("strong")[0].textContent, "Just now", "it says that it is about the office, not about the person who is selected");
  assert.ok(line.find("bdi").length > 0, "the words, which may hold model text, are isolated like the rest of Details");
  const tag = stageOf(h.host).find("button").find((candidate) => candidate.id === "tag-dinesh")!;
  tag.focus();
  tag.fire("click");
  assert.equal(office(h.host), "The goal Ship the thing was pushed.", "a selection does not erase it");
  h.elapse(2000);
  assert.equal(h.t.spoken.length, 1, "the live region heard it once");
  h.elapse(TOAST_MS + 100);
  assert.equal(line.hidden, true, "and it hides itself");
});
