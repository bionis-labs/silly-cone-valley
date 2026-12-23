import assert from "node:assert/strict";
import { test } from "node:test";

import type { AnyEvent } from "./events.ts";
import { admit, burstsAt, MOST_BURSTS, SHELL_MS, effectText, FX_FRAME_MS, HEADS_MS, KEEP_MS, MAX_MARKS, MAX_SIRENS, noteEffect, nothing, RECEIVE_MS, remainingMs, shipRuns, SHIP_MS, showAt, showing, showKey, SIREN_MS, type EffectMark, type Names, type Receipt } from "./floorcelebrate.ts";

const WALL = Date.parse("2026-12-04T12:00:00Z");
const iso = (ms: number) => new Date(ms).toISOString();

const names: Names = {
  goal: (id) => (id === "g1" ? "Ship the thing" : ""),
  task: (id) => (id === "t1" ? { title: "Fix the door", personaId: "dinesh" } : null),
  runPersona: (id) => ({ r1: "gilfoyle", r2: "dinesh" })[id] ?? "",
  persona: (id) => ({ dinesh: "Dinesh", gilfoyle: "Gilfoyle" })[id] ?? "",
};

const receipt = (extra: Partial<Receipt> = {}): Receipt => ({ wall: WALL, names, ...extra });

const shipped = (seq: number, at = WALL, goal = "g1"): AnyEvent => ({ seq, type: "goal.shipped", v: 1, at: iso(at), data: { goal_id: goal, branch: "b", pull_request: "", compare: "" } });
const landed = (seq: number, at = WALL): AnyEvent => ({ seq, type: "task.landed", v: 1, at: iso(at), data: { task_id: "t1", landings: [{ root: "r", branch: "b", pushed: true, pull_request: "", compare: "" }] } });
const runTrip = (seq: number, extra: Partial<{ action: string; enforced: boolean; run: string }> = {}, at = WALL): AnyEvent => ({ seq, type: "run.breaker_tripped", v: 1, at: iso(at), data: { run_id: extra.run ?? "r1", breaker: "tool_loop", action: extra.action ?? "stop", tool: "Bash", count: 8, detail: "d", enforced: extra.enforced ?? true } });
const taskTrip = (seq: number, extra: Partial<{ action: string; enforced: boolean; task: string }> = {}, at = WALL): AnyEvent => ({ seq, type: "task.breaker_tripped", v: 1, at: iso(at), data: { task_id: extra.task ?? "t1", breaker: "containment", action: extra.action ?? "freeze", count: 3, detail: "d", enforced: extra.enforced ?? true } });
const frozen = (seq: number, at = WALL): AnyEvent => ({ seq, type: "persona.frozen", v: 1, at: iso(at), data: { persona_id: "dinesh", reason: "r" } } as unknown as AnyEvent);
const opened = (seq: number, at = WALL): AnyEvent => ({ seq, type: "room.opened", v: 1, at: iso(at), data: { room_id: "rm", trigger: { kind: "owner", task_id: "", other_task_id: "", goal_id: "", project_id: "", attempt: 0 }, parties: ["dinesh", "gilfoyle"], moderator: "erlich", topic: "t", facts: "f", state: "open", ending: "" } });
const other = (seq: number): AnyEvent => ({ seq, type: "task.verified", v: 1, at: iso(WALL), data: { task_id: "t1", commit: "c", profile: "p" } });

test("a push that just went out makes one ship mark with the goal's name, and a task's push the task's", () => {
  const marks = noteEffect([], shipped(7), receipt());
  assert.deepEqual(marks, [{ kind: "ship", id: "goal.shipped#7", at: WALL, what: "goal", name: "Ship the thing", goalId: "g1", taskId: "" }]);
  assert.deepEqual(noteEffect([], landed(8), receipt()), [{ kind: "ship", id: "task.landed#8", at: WALL, what: "task", name: "Fix the door", goalId: "", taskId: "t1" }]);
  const inPlace: AnyEvent = { ...landed(9), data: { task_id: "t1", landings: [] } } as AnyEvent;
  assert.deepEqual(noteEffect([], inPlace, receipt()), [], "a task that changed only folders pushed nothing, so nothing is celebrated as a push");
});

test("an event the effects do not know leaves the very same list, so nothing re-renders", () => {
  const marks = noteEffect([], shipped(1), receipt());
  assert.equal(noteEffect(marks, other(2), receipt()), marks);
});

test("an event older than ten seconds when the page gets it never makes a mark: a replayed history shows nothing", () => {
  assert.equal(noteEffect([], shipped(1, WALL - RECEIVE_MS - 1), receipt()).length, 0);
  assert.equal(noteEffect([], shipped(1, WALL - RECEIVE_MS), receipt()).length, 1, "ten seconds exactly is still fresh");
  assert.equal(noteEffect([], shipped(1, Date.parse("2020-01-01T00:00:00Z")), receipt()).length, 0);
});

test("a bad timestamp makes no mark, and an event dated in the future cannot stretch an effect past its time", () => {
  assert.equal(noteEffect([], { ...shipped(1), at: "not a time" }, receipt()).length, 0);
  const marks = noteEffect([], shipped(1, WALL + 3_600_000), receipt());
  assert.equal(marks[0].at, WALL);
});

test("the same event twice is one mark", () => {
  const marks = noteEffect([], shipped(5), receipt());
  assert.equal(noteEffect(marks, shipped(5), receipt()), marks);
});

test("marks are bounded: at most sixteen are kept, the newest, and a mark older than its keep time is dropped", () => {
  let marks: readonly EffectMark[] = [];
  for (let i = 0; i < MAX_MARKS + 6; i++) marks = noteEffect(marks, shipped(100 + i, WALL, "g1"), receipt());
  assert.equal(marks.length, MAX_MARKS);
  assert.equal(marks[marks.length - 1].id, `goal.shipped#${100 + MAX_MARKS + 5}`);
  const later = noteEffect(marks, shipped(900, WALL + KEEP_MS + 1, "g1"), receipt({ wall: WALL + KEEP_MS + 1 }));
  assert.equal(later.length, 1);
});

test("a breaker that stopped or froze something makes a siren mark, and one that only steered or did nothing does not", () => {
  const stopped = noteEffect([], runTrip(1), receipt());
  assert.deepEqual(stopped, [{ kind: "siren", id: "run.breaker_tripped#1", at: WALL, subject: "persona:gilfoyle", what: "persona", name: "Gilfoyle", personaId: "gilfoyle" }]);
  assert.equal(noteEffect([], runTrip(2, { action: "steer" }), receipt()).length, 0, "a steer is advice");
  assert.equal(noteEffect([], runTrip(3, { enforced: false }), receipt()).length, 0, "breakers off: nothing was done");
  assert.equal(noteEffect([], taskTrip(4, { enforced: false }), receipt()).length, 0);
  assert.equal(noteEffect([], taskTrip(5, { action: "steer" }), receipt()).length, 0);
  assert.deepEqual(noteEffect([], taskTrip(6), receipt()), [{ kind: "siren", id: "task.breaker_tripped#6", at: WALL, subject: "task:t1", what: "task", name: "Fix the door", personaId: "dinesh" }]);
  assert.equal(noteEffect([], frozen(7), receipt()).length, 0, "a persona freeze is retired, so an old event makes no mark");
});

test("one incident that reports itself three ways is one siren: the same person inside the siren's time makes no second mark", () => {
  let marks = noteEffect([], taskTrip(1), receipt());
  marks = noteEffect(marks, runTrip(2, { run: "r2" }, WALL + 100), receipt({ wall: WALL + 100 }));
  assert.equal(marks.length, 1);
  const again = noteEffect(marks, runTrip(3, { run: "r2" }, WALL + SIREN_MS + 1), receipt({ wall: WALL + SIREN_MS + 1 }));
  assert.equal(again.length, 2, "a new incident after the siren went quiet is a new siren");
});

test("a task breaker whose task is unknown still makes a mark, with no desk to put a siren on", () => {
  const marks = noteEffect([], taskTrip(1, { task: "nope" }), receipt());
  assert.equal(marks.length, 1);
  assert.equal((marks[0] as { personaId: string }).personaId, "");
  assert.equal(showAt(marks, WALL + 10).sirens.length, 0);
});

test("a war room opening makes a heads mark that remembers who is going, parties and host", () => {
  assert.deepEqual(noteEffect([], opened(1), receipt()), [{ kind: "heads", id: "room.opened#1", at: WALL, away: ["dinesh", "gilfoyle", "erlich"] }]);
});

test("the first admission and a closed map admit nothing, an open one admits each new mark once", () => {
  const marks = noteEffect([], shipped(1), receipt());
  const first = admit(null, marks, true);
  assert.deepEqual(first.fresh, [], "the marks already there when the map first looks are never played");
  assert.deepEqual(admit(first.seen, marks, true).fresh, []);
  const more = noteEffect(marks, shipped(2), receipt());
  const next = admit(first.seen, more, true);
  assert.deepEqual(next.fresh.map((mark) => mark.id), ["goal.shipped#2"]);
  assert.deepEqual(admit(next.seen, more, true).fresh, [], "and only once");
  const closed = admit(first.seen, more, false);
  assert.deepEqual(closed.fresh, []);
  assert.deepEqual(admit(closed.seen, more, true).fresh, [], "a mark that came while the map was closed is never played later");
});

const ship = (id: string, at: number): EffectMark => ({ kind: "ship", id, at, what: "goal", name: "", goalId: "g1", taskId: "" });

test("celebrations never overlap and one may wait: the second starts when the first ends, the third while one waits is dropped", () => {
  const runs = shipRuns([ship("a", 0), ship("b", 1000), ship("c", 2000)]);
  assert.deepEqual(runs, [{ id: "a", start: 0 }, { id: "b", start: SHIP_MS }]);
  const spaced = shipRuns([ship("a", 0), ship("b", 1000), ship("d", SHIP_MS + 500)]);
  assert.deepEqual(spaced, [{ id: "a", start: 0 }, { id: "b", start: SHIP_MS }, { id: "d", start: 2 * SHIP_MS }], "once the waiting one has begun another may wait");
});

test("the order of the marks in the list does not change the schedule", () => {
  const a = shipRuns([ship("a", 0), ship("b", 1000), ship("c", 2000)]);
  const b = shipRuns([ship("c", 2000), ship("a", 0), ship("b", 1000)]);
  assert.deepEqual(a, b);
});

test("a celebration is on for exactly its time, with its age, and off again; a waiting one keeps the show alive", () => {
  const marks = [ship("a", 1000), ship("b", 2000)];
  assert.equal(showAt(marks, 999).ship, null);
  assert.equal(showAt(marks, 999).pending, true, "nothing has started, two are due");
  assert.deepEqual(showAt(marks, 1000).ship, { id: "a", age: 0 });
  assert.deepEqual(showAt(marks, 3500).ship, { id: "a", age: 2500 });
  assert.equal(showAt(marks, 1000 + SHIP_MS - 1).ship?.id, "a");
  assert.deepEqual(showAt(marks, 1000 + SHIP_MS).ship, { id: "b", age: 0 });
  assert.equal(showAt(marks, 1000 + 2 * SHIP_MS - 1).ship?.id, "b");
  const done = showAt(marks, 1000 + 2 * SHIP_MS);
  assert.equal(done.ship, null);
  assert.equal(done.pending, false);
  assert.equal(showing(done), false);
});

test("every effect ends: far enough after the last mark the show is empty, for any mix", () => {
  const marks: EffectMark[] = [ship("a", 0), ship("b", 10), ship("c", 20), { kind: "siren", id: "s", at: 5, subject: "persona:p", what: "persona", name: "", personaId: "p" }, { kind: "heads", id: "h", at: 7, away: [] }];
  const end = 2 * SHIP_MS + 50;
  assert.equal(showing(showAt(marks, end + SIREN_MS)), false);
  assert.deepEqual(showAt(marks, end + SIREN_MS), nothing);
});

test("a siren lasts its time and a person has one siren at a time, newest first, at most three", () => {
  const siren = (id: string, at: number, personaId: string): EffectMark => ({ kind: "siren", id, at, subject: `persona:${personaId}`, what: "persona", name: personaId, personaId });
  const marks = [siren("a", 100, "p1"), siren("b", 200, "p2"), siren("c", 300, "p3"), siren("d", 400, "p4"), siren("e", 500, "p1")];
  const show = showAt(marks, 600);
  assert.deepEqual(show.sirens.map((entry) => entry.id), ["e", "d", "c"]);
  assert.equal(show.sirens.length, MAX_SIRENS);
  assert.equal(showAt(marks, 100 + SIREN_MS - 1 + 0).sirens.some((entry) => entry.id === "a"), false, "p1 shows only its newest");
  assert.equal(showAt([siren("a", 0, "p1")], SIREN_MS - 1).sirens.length, 1);
  assert.equal(showAt([siren("a", 0, "p1")], SIREN_MS).sirens.length, 0);
});

test("heads turn for their time and only the newest room counts", () => {
  const heads = (id: string, at: number, away: string[]): EffectMark => ({ kind: "heads", id, at, away });
  const marks = [heads("a", 0, ["x"]), heads("b", 1000, ["y"])];
  assert.deepEqual(showAt(marks, 1500).heads, { id: "b", away: ["y"], age: 500 });
  assert.equal(showAt(marks, HEADS_MS + 999).heads?.id, "b");
  assert.equal(showAt(marks, HEADS_MS + 1000).heads, null);
});

test("a mark that is in the future of the clock shows nothing yet", () => {
  assert.equal(showAt([{ kind: "heads", id: "h", at: 5000, away: [] }], 1000).heads, null);
  assert.equal(showAt([{ kind: "siren", id: "s", at: 5000, subject: "persona:p", what: "persona", name: "", personaId: "p" }], 1000).sirens.length, 0);
});

test("the paint key changes at most 30 times a second and not at all between frames, so no effect can flash faster than that", () => {
  const marks = [ship("a", 0)];
  const keys = new Set<string>();
  let changes = 0;
  let last = "";
  for (let t = 0; t < SHIP_MS; t += 1) {
    const key = showKey(showAt(marks, t));
    keys.add(key);
    if (key !== last) changes += 1;
    last = key;
  }
  assert.ok(changes <= Math.ceil((SHIP_MS / 1000) * 30) + 1, `${changes} key changes in ${SHIP_MS} ms`);
  assert.ok(FX_FRAME_MS >= 1000 / 30 - 1e-9);
  assert.equal(showKey(nothing), "||");
});

test("the words: a push, a breaker and a war room each say what happened once, in plain text", () => {
  assert.equal(effectText({ kind: "ship", id: "i", at: 0, goalId: "g", taskId: "", what: "goal", name: "Ship the thing" }, "Fishbowl"), "The goal Ship the thing was pushed.");
  assert.equal(effectText({ kind: "ship", id: "i", at: 0, goalId: "", taskId: "t", what: "task", name: "Fix the door" }, "Fishbowl"), "The task Fix the door was pushed.");
  assert.equal(effectText({ kind: "ship", id: "i", at: 0, goalId: "g", taskId: "", what: "goal", name: "" }, "Fishbowl"), "A goal was pushed.");
  assert.equal(effectText({ kind: "siren", id: "i", at: 0, subject: "s", what: "persona", name: "Dinesh", personaId: "dinesh" }, "Fishbowl"), "A circuit breaker stopped Dinesh.");
  assert.equal(effectText({ kind: "siren", id: "i", at: 0, subject: "s", what: "task", name: "Fix the door", personaId: "" }, "Fishbowl"), "A circuit breaker stopped the task Fix the door.");
  assert.equal(effectText({ kind: "siren", id: "i", at: 0, subject: "s", what: "task", name: "", personaId: "" }, "Fishbowl"), "A circuit breaker stopped a run.");
  assert.equal(effectText({ kind: "heads", id: "i", at: 0, away: [] }, "Fishbowl"), "A war room opened in the Fishbowl.", "only what is always true unless someone really looked");
  assert.equal(effectText({ kind: "heads", id: "i", at: 0, away: [] }, "Fishbowl", true), "A war room opened in the Fishbowl. People nearby looked towards it.");
});

test("hostile names are made visible and cut: no control, bidi or zero width character reaches the words, and the length is bounded", () => {
  const hostile = "evil‮name​\u0007\n" + "x".repeat(200);
  const text = effectText({ kind: "ship", id: "i", at: 0, goalId: "g", taskId: "", what: "goal", name: hostile }, "Fishbowl");
  assert.doesNotMatch(text, /[‪-‮⁦-⁩​-‏\u0000-\u001F]/);
  assert.match(text, /<U\+202E>/);
  assert.ok(Array.from(text).length < 90);
  assert.match(text, /…/);
  const siren = effectText({ kind: "siren", id: "i", at: 0, subject: "s", what: "persona", name: "A⁧B", personaId: "p" }, "Fishbowl");
  assert.match(siren, /<U\+2067>/);
});

test("event ids are seeds and never words", () => {
  const mark = noteEffect([], shipped(77), receipt())[0];
  assert.doesNotMatch(effectText(mark, "Fishbowl"), /77|goal\.shipped/);
});

test("the time left of a static effect is the shortest of the sirens and the heads, and nothing when none is showing", () => {
  assert.equal(remainingMs(nothing), null);
  assert.equal(remainingMs({ ...nothing, sirens: [{ id: "a", personaId: "p", age: 1000 }], heads: { id: "h", away: [], age: 4000 } }), HEADS_MS - 4000);
  assert.equal(remainingMs({ ...nothing, sirens: [{ id: "a", personaId: "p", age: 1000 }] }), SIREN_MS - 1000);
});

const roofs = (count: number) => Array.from({ length: count }, (_, i) => ({ x: i, y: i * 2, z: 5 }));
const launches = (count: number, id: string) => {
  const seen = new Map<number, { at: number; x: number }>();
  for (let ms = 0; ms < SHIP_MS; ms += 1) for (const burst of burstsAt(roofs(count), id, ms)) if (!seen.has(burst.seed)) seen.set(burst.seed, { at: ms - burst.age, x: burst.x });
  return [...seen.values()];
};

test("fireworks are the same for the same event, differ between events and are over at five seconds", () => {
  assert.deepEqual(burstsAt(roofs(5), "goal.shipped#7", 1234), burstsAt(roofs(5), "goal.shipped#7", 1234));
  assert.notDeepEqual(burstsAt(roofs(5), "goal.shipped#7", 1234), burstsAt(roofs(5), "goal.shipped#8", 1234));
  assert.ok(burstsAt(roofs(5), "goal.shipped#7", 1234).length > 0);
  assert.deepEqual(burstsAt(roofs(5), "goal.shipped#7", SHIP_MS), []);
  assert.deepEqual(burstsAt(roofs(5), "goal.shipped#7", -1), []);
  assert.deepEqual(burstsAt([], "goal.shipped#7", 100), []);
});

test("shells cover every building up to twelve, never flash more than three times a second, and all finish in time", () => {
  for (const count of [1, 5, 12, 30]) {
    const shells = launches(count, "goal.shipped#7");
    assert.equal(new Set(shells.map((shell) => shell.x)).size, Math.min(count, MOST_BURSTS), `${count}`);
    const flashes = [...new Set(shells.map((shell) => shell.at))].sort((a, b) => a - b);
    for (let i = 3; i < flashes.length; i++) assert.ok(flashes[i] - flashes[i - 3] > 1000, `${count}: four flashes within a second at ${flashes[i]}`);
    assert.ok(flashes[0] === 0 && flashes.at(-1)! + SHELL_MS === SHIP_MS, `${count}: ${flashes}`);
  }
});

test("usually three to five shells are in the air, and the last second is the fullest", () => {
  const inAir = (ms: number) => burstsAt(roofs(12), "goal.shipped#7", ms).length;
  const times = Array.from({ length: 220 }, (_, i) => 1000 + i * 10);
  assert.ok(times.filter((ms) => inAir(ms) >= 3 && inAir(ms) <= 5).length > times.length * 0.75);
  const early = Math.max(...Array.from({ length: 300 }, (_, i) => inAir(i * 10)));
  const late = Math.max(...Array.from({ length: 100 }, (_, i) => inAir(3600 + i * 10)));
  assert.ok(late > early && late >= 6, `${early} ${late}`);
});
