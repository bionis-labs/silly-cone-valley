import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { eventTypes, type AnyEvent } from "./events.ts";
import { deskHref, deskParts, DONE_MS, doneDue, floorOf, noteDone, stateWord, type Desk, type DoneMark, type FloorView, type StateKind } from "./floormodel.ts";
import { detailsOf } from "./floornav.ts";
import { animating, arrivalsOf, cameraAt, frameKey, glowAt, kindsOf, loopWanted, motionOn, PAN_MS } from "./floormotion.ts";
import { animates, phaseOf, poseFor, TICK_MS } from "./floorpose.ts";
import { fitCamera, layoutOf, planOf, project } from "./floorscene.ts";
import { deskSpots, showPack, type Seat } from "./pack.ts";
import { hrefOf } from "./router.ts";
import { approval, inputOf, run, task, team, type World, everySeat } from "./testing/floorkit.ts";
import type { Pose } from "./voxel.js";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const at = (iso: string) => Date.parse(iso);
const T0 = at("2026-11-28T12:00:00Z");

const view = (extra: Partial<Omit<World, "roster">> = {}): FloorView => floorOf(inputOf({ roster, now: T0, ...extra }));
const deskOf = (v: FloorView, id: string): Desk => v.desks.find((desk) => desk.personaId === id)!;

const receipt = (taskId: string, verdict: string, when: string, seq = 10): AnyEvent => ({ seq, type: "receipt.recorded", v: 1, at: when, data: { task_id: taskId, receipt_id: "r", gate: "checks", profile: "p", commit: "c", verdict } });
const landed = (taskId: string, when: string, seq = 11): AnyEvent => ({ seq, type: "task.landed", v: 1, at: when, data: { task_id: taskId, landings: [{ root: "r", branch: "b", pushed: true, pull_request: "", compare: "" }] } });
const verified = (taskId: string, when: string, seq = 12): AnyEvent => ({ seq, type: "task.verified", v: 1, at: when, data: { task_id: taskId, commit: "c", profile: "p" } });
const merged = (taskId: string, when: string, seq = 13): AnyEvent => ({ seq, type: "task.merged", v: 1, at: when, data: { task_id: taskId, goal_id: "g", commit: "c" } });

test("a working desk types, a needs-you desk waves and a done desk celebrates, each between its two frames, and nothing else moves", () => {
  const frames = (kind: StateKind, rest: Pose) => new Set(Array.from({ length: 60 }, (_, tick) => poseFor(kind, rest, 0, tick)));
  assert.deepEqual([...frames("working", "work0")].sort(), ["work0", "work1"]);
  assert.deepEqual([...frames("needs_you", "wave0")].sort(), ["wave0", "wave1"]);
  assert.deepEqual([...frames("done", "done0")].sort(), ["done0", "done1"]);
  for (const kind of ["coned_off", "in_review", "away", "idle"] as StateKind[]) {
    assert.deepEqual([...frames(kind, showPack.art.states[kind].pose)], [showPack.art.states[kind].pose], kind);
    assert.equal(animates(kind), false, kind);
  }
  for (const kind of ["working", "needs_you", "done"] as StateKind[]) assert.equal(animates(kind), true, kind);
});

test("the first frame of every animated state is the resting pose the Map draws with Motion off", () => {
  for (const kind of ["working", "needs_you", "done"] as StateKind[]) assert.equal(poseFor(kind, showPack.art.states[kind].pose, 0, 0), showPack.art.states[kind].pose, kind);
});

test("a phase shifts the frames, so two desks working at once are not in step", () => {
  assert.equal(poseFor("working", "work0", 0, 0), "work0");
  assert.equal(poseFor("working", "work0", 1, 0), "work1");
  assert.equal(poseFor("working", "work0", 1, 2), "work0");
  assert.equal(poseFor("needs_you", "wave0", 1, 0), "wave1");
  assert.equal(poseFor("done", "done0", 1, 0), "done1");
  assert.equal(poseFor("working", "work0", 2, 0), poseFor("working", "work0", 0, 0));
});

test("a desk's phase is fixed by the desk, whoever sits at it, and desks do not all flip together", () => {
  const seats = deskSpots(showPack).map((at): Seat => ({ room: "stealth-garage", at }));
  const phases = seats.map((seat) => phaseOf(showPack, seat));
  assert.deepEqual(phases, seats.map((seat) => phaseOf(showPack, { ...seat, at: [...seat.at] })));
  assert.ok(phases.every((phase) => Number.isInteger(phase) && phase >= 0 && phase <= 6));
  assert.ok(new Set(phases.map((phase) => phase & 1)).size === 2, "both parities occur");
  assert.ok(new Set(phases).size >= 3, "the desks are spread over the phases");
  assert.equal(phaseOf(showPack, null), phases[0]);
});

test("the default team keeps the phases it had when the host was an entry of the seats", () => {
  const was = (index: number) => {
    const x = Math.sin(index * 127.1 + 3 * 311.7) * 43758.5453;
    return Math.floor((x - Math.floor(x)) * 6.28);
  };
  Object.values(everySeat).forEach((seat, index) => assert.equal(phaseOf(showPack, seat), was(index), String(index)));
});

test("the loop is wanted only while Motion is on, a desk animates or a figure walks, and the page is visible", () => {
  for (const motion of [false, true])
    for (const animatingNow of [false, true])
      for (const walking of [false, true])
        for (const visible of [false, true]) assert.equal(loopWanted({ motion, animating: animatingNow, walking, visible }), motion && (animatingNow || walking) && visible, JSON.stringify({ motion, animatingNow, walking, visible }));
});

test("Motion is on only when the person wants it and reduced motion is not asked for", () => {
  assert.equal(motionOn(true, false), true);
  assert.equal(motionOn(true, true), false);
  assert.equal(motionOn(false, false), false);
  assert.equal(motionOn(false, true), false);
});

test("a floor animates while a seated desk works, needs you or is done, and not for idle, review, away or coned off", () => {
  assert.equal(animating(view()), false);
  assert.equal(animating(view({ runs: [run("r1", "dinesh")] })), true);
  assert.equal(animating(view({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] })), true);
  assert.equal(animating(view({ tasks: [task("t1", { persona_id: "dinesh", state: "verifying" })] })), false);
  assert.equal(animating(view({ tasks: [task("t1", { persona_id: "dinesh", state: "frozen", frozen: "stop", attention: "frozen" })] })), false);
  const crowded = view({ runs: [run("r1", "dinesh")] });
  assert.equal(animating({ ...crowded, desks: crowded.desks.map((desk) => ({ ...desk, at: null })) }), false, "a desk with no seat is not drawn, so it animates nothing");
});

test("arrivals are the desks whose attention is new since the last view", () => {
  const calm = view();
  const before = kindsOf(calm);
  const asked = view({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  assert.deepEqual(arrivalsOf(before, asked), [{ personaId: "dinesh", kind: "needs_you" }]);
  assert.deepEqual(arrivalsOf(kindsOf(asked), asked), [], "a desk that stays flagged does not glow again");
  const frozen = view({ tasks: [task("t1", { persona_id: "gwart", state: "frozen", frozen: "stop", attention: "frozen" })] });
  assert.deepEqual(arrivalsOf(before, frozen), [{ personaId: "gwart", kind: "coned_off" }]);
  assert.deepEqual(arrivalsOf(kindsOf(asked), frozen), [{ personaId: "gwart", kind: "coned_off" }], "dinesh going calm is no arrival");
  const stopped = [task("t1", { persona_id: "dinesh", state: "frozen", frozen: "stop", attention: "frozen" })];
  const both = view({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })], tasks: stopped });
  assert.deepEqual(arrivalsOf(kindsOf(view({ tasks: stopped })), both), [{ personaId: "dinesh", kind: "needs_you" }], "a desk that turns from coned off to needs you arrives again");
});

test("there are no arrivals on the first view, nor for work, review, done and idle", () => {
  const asked = view({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  assert.deepEqual(arrivalsOf(null, asked), []);
  const busy = view({ runs: [run("r1", "dinesh")], tasks: [task("t1", { persona_id: "jared", state: "verifying" })] });
  assert.deepEqual(arrivalsOf(kindsOf(view()), busy), []);
  const finished = view({ tasks: [task("t1", { persona_id: "jared", state: "merged" })], done: [{ taskId: "t1", at: T0, cause: "pushed" }] });
  assert.equal(deskOf(finished, "jared").state.kind, "done");
  assert.deepEqual(arrivalsOf(kindsOf(view()), finished), []);
});

test("a desk that leaves attention and comes back arrives again", () => {
  const asked = view({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  const calm = view();
  assert.deepEqual(arrivalsOf(kindsOf(calm), asked).length, 1);
  assert.deepEqual(arrivalsOf(kindsOf(asked), calm), []);
  assert.deepEqual(arrivalsOf(kindsOf(calm), asked).length, 1);
});

test("a persona that is new to the floor and flagged arrives", () => {
  const asked = view({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  assert.deepEqual(arrivalsOf(new Map(), asked), [{ personaId: "dinesh", kind: "needs_you" }]);
});

test("the camera eases out over 240 ms, starts where it was and ends where it is going, and an elapsed time past the end is the end", () => {
  const from = { x: 10, y: 5, k: 1, r: 0 };
  const to = { x: 20, y: 9, k: 3, r: 0 };
  assert.equal(PAN_MS, 240);
  assert.deepEqual(cameraAt(from, to, 0), from);
  assert.equal(cameraAt(from, to, PAN_MS), to);
  assert.equal(cameraAt(from, to, 10_000), to);
  let before = 0;
  for (let ms = 10; ms < PAN_MS; ms += 10) {
    const mid = cameraAt(from, to, ms);
    assert.ok(mid.x > before && mid.x < to.x, `x at ${ms}`);
    before = mid.x;
  }
  const half = cameraAt(from, to, PAN_MS / 2);
  assert.ok(half.x - from.x > (to.x - from.x) / 2, "ease-out: more than half the way at half the time");
  assert.deepEqual([half.y > 7, half.k > 2], [true, true]);
});

test("the glow is the circle the canvas blob is: centred on the desk's seat, 2.05 tiles wide to each side and 1.4 squashed tiles tall", () => {
  const plan = planOf(showPack);
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  const seat = everySeat.erlich.at;
  const glow = glowAt(layout, seat);
  const [x, y] = project(layout, seat[0] + 1, seat[1] + 0.1);
  assert.deepEqual([glow.x, glow.y], [x, y]);
  assert.ok(Math.abs(glow.sx * 100 - 2 * 2.05 * layout.scale) < 1e-9);
  assert.ok(Math.abs(glow.sy * 100 - 2 * 1.4 * 0.9 * layout.scale) < 1e-9);
  const wide = glowAt(layoutOf(plan, 2000, 1400, fitCamera(plan)), seat);
  assert.ok(wide.sx > glow.sx * 1.9, "the glow grows with the zoom");
});

test("a verified task marks its owner's desk done for 60 seconds from the event's time, and a push marks it too", () => {
  const marks = noteDone([], verified("t1", "2026-11-28T12:00:00Z"));
  assert.deepEqual(marks, [{ taskId: "t1", at: T0, cause: "verified" }]);
  const later = noteDone(marks, landed("t2", "2026-11-28T12:00:30Z"));
  assert.deepEqual(later.map((mark) => [mark.taskId, mark.cause]), [["t1", "verified"], ["t2", "pushed"]]);
  const inPlace = { ...landed("t1", "2026-11-28T12:00:00Z"), data: { task_id: "t1", landings: [] } } as AnyEvent;
  assert.equal(noteDone(marks, inPlace), marks, "a task that changed only folders stays done as verified, not pushed");
  const tasks = [task("t1", { persona_id: "dinesh", title: "Build the alpha module" })];
  const done = view({ tasks, done: marks });
  assert.equal(deskOf(done, "dinesh").state.kind, "done");
  assert.equal(stateWord(deskOf(done, "dinesh").state), "Done");
});

test("exactly a task being verified and a task being pushed finish a task: no other event type does, a passing receipt and a merge among them", () => {
  const finishing = new Set<string>();
  for (const type of eventTypes) {
    const event = { seq: 20, type, v: 1, at: "2026-11-28T12:00:00Z", data: { task_id: "t1", verdict: "pass", gate: "review", goal_id: "g", landings: [{ root: "r" }] } } as unknown as AnyEvent;
    if (noteDone([], event).length > 0) finishing.add(type);
  }
  assert.deepEqual([...finishing].sort(), ["task.landed", "task.verified"]);
});

test("an integrator's later events do not restart the 60 seconds: a merge and a passing receipt leave the marks as they are", () => {
  const marks = noteDone([], verified("t1", "2026-11-28T12:00:00Z"));
  assert.equal(noteDone(marks, merged("t1", "2026-11-28T12:00:40Z")), marks);
  assert.equal(noteDone(marks, receipt("t1", "pass", "2026-11-28T12:00:40Z")), marks);
  assert.equal(noteDone([], receipt("t1", "pass", "2026-11-28T12:00:00Z")).length, 0);
});

test("an event with no readable time leaves the marks as they are", () => {
  const marks: DoneMark[] = [];
  assert.equal(noteDone(marks, verified("t1", "not a time")), marks);
  assert.equal(noteDone(marks, landed("t1", "")), marks);
});

test("done lasts 59.999 seconds and is gone at 60, counted from the event and not from when the page saw it", () => {
  const tasks = [task("t1", { persona_id: "dinesh" })];
  const marks = noteDone([], verified("t1", "2026-11-28T12:00:00Z"));
  const at = (offset: number) => deskOf(view({ tasks, done: marks, now: T0 + offset }), "dinesh").state.kind;
  assert.equal(at(0), "done");
  assert.equal(at(DONE_MS - 1), "done");
  assert.equal(at(DONE_MS), "idle");
  assert.equal(at(DONE_MS + 5000), "idle");
  assert.equal(at(-500), "done", "an event a little ahead of this clock still counts");
  assert.equal(doneDue(marks, T0 + 10), T0 + DONE_MS);
  assert.equal(doneDue(marks, T0 + DONE_MS), null);
  assert.equal(doneDue([], T0), null);
});

test("an old mark is dropped the next time an event arrives, and a task keeps only its latest mark", () => {
  const old = noteDone([], verified("t1", "2026-11-28T12:00:00Z"));
  const fresh = noteDone(old, landed("t2", "2026-11-28T12:02:00Z"));
  assert.deepEqual(fresh.map((mark) => mark.taskId), ["t2"]);
  const again = noteDone(fresh, landed("t2", "2026-11-28T12:02:10Z"));
  assert.deepEqual(again, [{ taskId: "t2", at: at("2026-11-28T12:02:10Z"), cause: "pushed" }]);
});

test("the soonest of several marks is when the floor must look again", () => {
  const marks: DoneMark[] = [
    { taskId: "a", at: T0 + 20_000, cause: "pushed" },
    { taskId: "b", at: T0 + 5_000, cause: "verified" },
    { taskId: "c", at: T0 - 70_000, cause: "verified" },
  ];
  assert.equal(doneDue(marks, T0), T0 + 5_000 + DONE_MS);
});

test("done replaces only Idle: working, review and away each beat it, and so do both kinds of attention", () => {
  const done: DoneMark[] = [{ taskId: "t1", at: T0, cause: "verified" }];
  const mine = [task("t1", { persona_id: "dinesh", title: "Alpha" })];
  assert.equal(deskOf(view({ tasks: mine, done }), "dinesh").state.kind, "done", "an idle desk with a mark is done");
  const reviewing = [...mine, task("t2", { persona_id: "dinesh", state: "verifying", title: "Beta" })];
  assert.equal(deskOf(view({ tasks: reviewing, done }), "dinesh").state.kind, "in_review", "review beats done");
  assert.equal(deskOf(view({ tasks: mine, done, runs: [run("r1", "dinesh")] }), "dinesh").state.kind, "working", "working beats done");
  const holding = [task("t1", { persona_id: "dinesh" }), task("t3", { persona_id: "dinesh", state: "active", run_id: "r1" })];
  const away = view({ tasks: holding, runs: [run("r1", "dinesh", { state: "hibernated" })], done });
  assert.equal(deskOf(away, "dinesh").state.kind, "away", "away beats done");
  assert.equal(deskOf(view({ tasks: mine, done, runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] }), "dinesh").state.kind, "needs_you", "a request beats done");
  const coned = [...mine, task("t4", { persona_id: "dinesh", state: "frozen", frozen: "safety stop", attention: "frozen" })];
  assert.equal(deskOf(view({ tasks: coned, done }), "dinesh").state.kind, "coned_off", "coned off beats done");
});

test("a done mark never moves an inbox item: the needs on every desk, the You list and the waiting count are the same with and without marks", () => {
  const tasks = [
    task("t1", { persona_id: "dinesh" }),
    task("t2", { persona_id: "jared", state: "verified", attention: "approve" }),
    task("t3", { persona_id: "gwart", state: "frozen", frozen: "stop", attention: "frozen" }),
    task("t4", { persona_id: "", state: "verified", attention: "approve" }),
  ];
  const runs = [run("r1", "carla", { approvals: [approval("a1")] })];
  const marks: DoneMark[] = ["t1", "t2", "t3", "t4"].map((taskId) => ({ taskId, at: T0, cause: "verified" }));
  const bare = view({ tasks, runs });
  const marked = view({ tasks, runs, done: marks });
  assert.deepEqual(marked.desks.map((desk) => desk.needs), bare.desks.map((desk) => desk.needs));
  assert.deepEqual(marked.you, bare.you);
  assert.equal(marked.waiting, bare.waiting);
  assert.equal(deskOf(marked, "dinesh").state.kind, "done");
});

test("only the persona that owns the task is done, the latest mark wins, and a mark for a task not on the board changes nothing", () => {
  const tasks = [task("t1", { persona_id: "dinesh", title: "Alpha" }), task("t2", { persona_id: "dinesh", title: "Beta" })];
  const v = view({ tasks, done: [{ taskId: "t1", at: T0 - 5000, cause: "verified" }, { taskId: "t2", at: T0 - 1000, cause: "pushed" }, { taskId: "ghost", at: T0, cause: "pushed" }] });
  assert.deepEqual(v.desks.filter((desk) => desk.state.kind === "done").map((desk) => desk.personaId), ["dinesh"]);
  const state = deskOf(v, "dinesh").state;
  assert.deepEqual(state.kind === "done" ? [state.task.id, state.cause] : null, ["t2", "pushed"]);
});

test("a done desk says what finished and why, with the title as the model's words and the cause as the app's", () => {
  const checked = deskOf(view({ tasks: [task("t1", { persona_id: "dinesh", title: "Alpha" })], done: [{ taskId: "t1", at: T0, cause: "verified" }] }), "dinesh");
  const pushed = deskOf(view({ tasks: [task("t1", { persona_id: "dinesh", title: "Alpha" })], done: [{ taskId: "t1", at: T0, cause: "pushed" }] }), "dinesh");
  assert.deepEqual(showLine(checked), [["model", "Alpha"], ["app", ", all checks passed"]]);
  assert.deepEqual(showLine(pushed), [["model", "Alpha"], ["app", ", pushed"]]);
});

function showLine(desk: Desk) {
  return deskParts(desk).map((part) => [part.kind, part.text]);
}

test("a done desk links to its task", () => {
  const desk = deskOf(view({ tasks: [task("t1", { persona_id: "dinesh" })], done: [{ taskId: "t1", at: T0, cause: "pushed" }] }), "dinesh");
  assert.equal(deskHref(desk), hrefOf.task("t1"));
});

test("the Details of a done desk say what finished and link to its task", () => {
  const desk = deskOf(view({ tasks: [task("t1", { persona_id: "dinesh", title: "Alpha" })], done: [{ taskId: "t1", at: T0, cause: "verified" }] }), "dinesh");
  const details = detailsOf(desk, showPack);
  assert.equal(details.word, "Done");
  assert.deepEqual(details.parts.map((part) => part.text), ["Alpha", ", all checks passed"]);
  assert.deepEqual(details.links.map((link) => link.label), ["Open profile", "Open conversation", "Open the task", "Open a war room"]);
  assert.equal(details.links[2].href, hrefOf.task("t1"));
});

test("a person standing away from the desk keeps no tick alive and changes no frame", () => {
  const waiting = view({ runs: [run("r1", "dinesh", { waiting: true, approvals: [approval("a1")] })] });
  const standing = new Set(["dinesh"]);

  assert.equal(animating(waiting), true);
  assert.equal(animating(waiting, standing), false);
  const frames = (still?: Set<string>) => new Set(Array.from({ length: 60 }, (_, tick) => frameKey(waiting, showPack, tick, still))).size;
  assert.equal(frames(), 2);
  assert.equal(frames(standing), 1);
});
