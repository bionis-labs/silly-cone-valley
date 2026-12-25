import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Board, Desk as Snapshot, GoalList, Persona } from "./api.ts";
import { clockTime } from "./format.ts";
import { byAttention, deskHref, deskLine, deskName, deskParts, describeFloor, floorOf, floorSignature, stateWord, waitingText, type Desk, type FloorView } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { parseAskList, type AskList } from "./askmodel.ts";
import { parseConfirmation, type Confirmation } from "./confirmmodel.ts";
import { confirmationWire } from "./testing/confirmkit.ts";
import { Store } from "./store.ts";
import { approval, boardOf, deskOf, goal, inputOf, noLane, run, task, team, type World, everySeat, spareSeats, note, room } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

const floor = (world: Partial<Omit<World, "roster">> = {}) => floorOf(inputOf({ roster, ...world }));
const deskOfPersona = (view: FloorView, id: string): Desk => view.desks.find((desk) => desk.personaId === id)!;

test("a card on Dinesh's run makes Dinesh need you, with the request's words", () => {
  const view = floor({ runs: [run("r1", "dinesh", { approvals: [approval("a1", { input: JSON.stringify({ command: "npm install p-limit@6" }) })] })] });
  const dinesh = deskOfPersona(view, "dinesh");

  assert.equal(dinesh.state.kind, "needs_you");
  assert.equal(stateWord(dinesh.state), "Needs you");
  assert.equal(deskLine(dinesh), "Bash: npm install p-limit@6");
  assert.equal(deskHref(dinesh), "#/inbox");
  assert.equal(view.you.length, 0);
});

test("a long request shows its first line on the desk", () => {
  const input = JSON.stringify({ file_path: "/a/b.go", content: "line one\nline two" });
  const dinesh = deskOfPersona(floor({ runs: [run("r1", "dinesh", { approvals: [approval("a1", { tool: "Write", input })] })] }), "dinesh");

  assert.equal(deskLine(dinesh), "Write: /a/b.go");
});

test("a frozen task of Gwart makes him coned off, with its reason", () => {
  const view = floor({ tasks: [task("t1", { title: "Split the settings module", persona_id: "gwart", state: "frozen", attention: "frozen", frozen: "safety stop" })] });
  const gwart = deskOfPersona(view, "gwart");

  assert.equal(gwart.state.kind, "coned_off");
  assert.equal(stateWord(gwart.state), "Coned off");
  assert.equal(deskLine(gwart), "safety stop: Split the settings module");
  assert.equal(deskHref(gwart), "#/tasks/t1");
  assert.equal(gwart.needs.length, 1);
});

test("a frozen task and a card on one persona make needs you, with both needs and the request first", () => {
  const view = floor({
    runs: [run("r1", "gwart", { approvals: [approval("a1")] })],
    tasks: [task("t1", { persona_id: "gwart", state: "frozen", attention: "frozen", frozen: "safety stop" })],
  });
  const gwart = deskOfPersona(view, "gwart");

  assert.equal(gwart.state.kind, "needs_you");
  assert.deepEqual(gwart.needs.map((need) => need.key), ["card:a1", "task:t1"]);
  assert.equal(deskLine(gwart), "Bash: echo a1, and 1 more");
});

test("a frozen task listed before a goal's need does not headline a needs-you desk", () => {
  const view = floor({
    tasks: [task("t1", { persona_id: "erlich", state: "frozen", attention: "frozen", frozen: "stop" })],
    goals: [goal("g1", { state: "proposed" })],
  });
  const erlich = deskOfPersona(view, "erlich");

  assert.equal(erlich.state.kind, "needs_you");
  assert.equal(deskLine(erlich), "Read the plan and approve it, and 1 more");
});

test("a proposed plan puts the plan on Erlich", () => {
  const view = floor({ goals: [goal("g1", { state: "proposed" })] });
  const erlich = deskOfPersona(view, "erlich");

  assert.equal(erlich.state.kind, "needs_you");
  assert.equal(erlich.needs[0].text, "Read the plan and approve it.");
  assert.equal(erlich.needs[0].href, "#/goals/g1");
  assert.equal(deskLine(erlich), "Read the plan and approve it");
  assert.equal(deskHref(erlich), "#/goals/g1");
});

test("a goal ready to push puts the push on the host, and a task's own words reach the desk", () => {
  const view = floor({
    goals: [goal("g1", { state: "ready_to_ship" })],
    tasks: [task("t1", { persona_id: "carla", state: "verified", attention: "approve" }), task("t2", { persona_id: "gabe", state: "active", waiting: "waiting on a human decision", waiting_needs_you: true })],
  });

  assert.equal(deskLine(deskOfPersona(view, "erlich")), "Approve the push");
  assert.equal(deskLine(deskOfPersona(view, "carla")), "Needs your approval");
  assert.equal(deskLine(deskOfPersona(view, "gabe")), "Waiting on a human decision");
});

test("a planning goal with Erlich's run live makes him work, with the goal's first line", () => {
  const view = floor({
    runs: [run("r1", "erlich")],
    goals: [goal("g1", { state: "planning", brief: "Add a /version endpoint\nwith a test and a README line" })],
  });
  const erlich = deskOfPersona(view, "erlich");

  assert.equal(erlich.state.kind, "working");
  assert.equal(deskLine(erlich), "Planning: Add a /version endpoint");
  assert.equal(deskHref(erlich), "#/goals/g1");
});

test("a goal whose planning failed is a need, not work in progress, and one waiting for a slot is not claimed as being planned", () => {
  const view = floor({
    runs: [run("r1", "erlich")],
    goals: [goal("g1", { problem: "the plan was empty" }), goal("g2", { plan_wait: "slots_full" }), goal("g3", { state: "running" })],
  });
  const erlich = deskOfPersona(view, "erlich");

  assert.equal(erlich.state.kind, "needs_you");
  const quiet = deskOfPersona(floor({ runs: [run("r1", "erlich")], goals: [goal("g2", { plan_wait: "slots_full" })] }), "erlich");
  assert.equal(quiet.state.kind, "working");
  assert.equal(deskLine(quiet), "");
  assert.equal(deskHref(quiet), null);
});

test("a host with a live run and nothing to plan is plainly working", () => {
  const erlich = deskOfPersona(floor({ runs: [run("r1", "erlich")] }), "erlich");

  assert.deepEqual(erlich.state, { kind: "working", doing: { kind: "unknown" } });
  assert.equal(deskLine(erlich), "");
});

test("a builder's active task run makes the builder work, with the task title", () => {
  const view = floor({
    runs: [run("r1", "dinesh"), run("r2", "carla")],
    tasks: [task("t1", { title: "Paginate the jobs list", persona_id: "carla", run_id: "r2", state: "active" })],
  });

  assert.equal(deskLine(deskOfPersona(view, "carla")), "Paginate the jobs list");
  assert.equal(deskHref(deskOfPersona(view, "carla")), "#/tasks/t1");
  assert.equal(deskOfPersona(view, "dinesh").state.kind, "working");
  assert.equal(deskLine(deskOfPersona(view, "dinesh")), "");
});

test("a builder's verifying task with no live run makes the builder in review, with the reviewer's current name", () => {
  const renamed = roster.map((persona) => (persona.role === "reviewer" ? { ...persona, name: "Hotdog Inspector" } : persona));
  const view = floorOf(inputOf({ roster: renamed, tasks: [task("t1", { title: "Retry on 5xx", persona_id: "dinesh", state: "verifying" })] }));
  const dinesh = deskOfPersona(view, "dinesh");

  assert.equal(dinesh.state.kind, "in_review");
  assert.equal(stateWord(dinesh.state), "In review");
  assert.equal(deskLine(dinesh), "Retry on 5xx, with Hotdog Inspector");
  assert.equal(deskHref(dinesh), "#/tasks/t1");
});

test("a persona with two tasks in review reads the first and counts the other", () => {
  const view = floor({
    tasks: [task("t1", { title: "First", persona_id: "dinesh", state: "verifying" }), task("t2", { title: "Second", persona_id: "dinesh", state: "verifying" })],
  });

  assert.equal(deskLine(deskOfPersona(view, "dinesh")), "First, with Gilfoyle, and 1 more");
});

test("the reviewer's live run with two tasks verifying says how many are in review, and no more", () => {
  const view = floor({
    runs: [run("r1", "gilfoyle")],
    tasks: [task("t1", { persona_id: "dinesh", state: "verifying" }), task("t2", { persona_id: "carla", state: "verifying" })],
  });
  const gilfoyle = deskOfPersona(view, "gilfoyle");

  assert.equal(gilfoyle.state.kind, "working");
  assert.equal(deskLine(gilfoyle), "2 tasks in review");
  assert.equal(deskLine(deskOfPersona(floor({ runs: [run("r1", "gilfoyle")], tasks: [task("t1", { persona_id: "dinesh", state: "verifying" })] }), "gilfoyle")), "1 task in review");
});

const holding = (runId: string, personaId = "dinesh") => task(`held-${runId}`, { persona_id: personaId, run_id: runId, state: "active" });

test("a hibernated run holding an active task during a usage-limit pause makes the persona away, back at the reset time", () => {
  const lane = { paused: true, reason: "usage_limit" as const, resumes_at: "2026-11-27T21:40:00Z", detail: "" };
  const now = Date.parse("2026-11-27T12:00:00Z");
  const view = floor({ runs: [run("r1", "dinesh", { state: "hibernated" })], tasks: [holding("r1")], lane, now });
  const dinesh = deskOfPersona(view, "dinesh");

  assert.equal(dinesh.state.kind, "away");
  assert.equal(stateWord(dinesh.state), "Away");
  assert.equal(deskLine(dinesh), `Back at ${clockTime(lane.resumes_at, now)}`);
});

test("a reset time that has already passed says back soon, not a clock time in the past", () => {
  const lane = { paused: true, reason: "usage_limit" as const, resumes_at: "2026-11-27T10:00:00Z", detail: "" };
  const view = floor({ runs: [run("r1", "dinesh", { state: "hibernated" })], tasks: [holding("r1")], lane, now: Date.parse("2026-11-27T12:00:00Z") });

  assert.equal(deskLine(deskOfPersona(view, "dinesh")), "Back soon");
});

test("a hibernated or interrupted run holding an active task is away with no time claimed outside a usage pause", () => {
  for (const state of ["hibernated", "interrupted"] as const) {
    const desk = deskOfPersona(floor({ runs: [run("r1", "dinesh", { state })], tasks: [holding("r1")] }), "dinesh");
    assert.deepEqual(desk.state, { kind: "away", back: null });
    assert.equal(deskLine(desk), "");
  }
  const hibernated = { runs: [run("r1", "dinesh", { state: "hibernated" })], tasks: [holding("r1")] };
  const owner = floor({ ...hibernated, lane: { paused: true, reason: "owner", resumes_at: null, detail: "" } });
  assert.deepEqual(deskOfPersona(owner, "dinesh").state, { kind: "away", back: null });
  const login = floor({ ...hibernated, lane: { paused: true, reason: "login", resumes_at: "2026-11-27T21:40:00Z", detail: "" } });
  assert.deepEqual(deskOfPersona(login, "dinesh").state, { kind: "away", back: null });
  const resumed = floor({ ...hibernated, lane: { paused: false, reason: "usage_limit", resumes_at: "2026-11-27T21:40:00Z", detail: "" } });
  assert.deepEqual(deskOfPersona(resumed, "dinesh").state, { kind: "away", back: null });
});

test("a hibernated conversation run with no task reads idle, even in a usage pause", () => {
  const lane = { paused: true, reason: "usage_limit" as const, resumes_at: "2026-11-27T21:40:00Z", detail: "" };
  for (const state of ["hibernated", "interrupted"] as const) {
    assert.equal(deskOfPersona(floor({ runs: [run("r1", "dinesh", { state })], lane }), "dinesh").state.kind, "idle");
  }
  const done = task("t1", { persona_id: "dinesh", run_id: "r1", state: "done" });
  assert.equal(deskOfPersona(floor({ runs: [run("r1", "dinesh", { state: "hibernated" })], tasks: [done] }), "dinesh").state.kind, "idle");
});

test("only a persona's latest run is judged: an old hibernated run under a newer ended one reads idle", () => {
  const older = run("r1", "dinesh", { state: "hibernated" });
  const newer = run("r2", "dinesh", { state: "ended" });

  assert.equal(deskOfPersona(floor({ runs: [older, newer], tasks: [holding("r1")] }), "dinesh").state.kind, "idle");
  assert.equal(deskOfPersona(floor({ runs: [newer, older], tasks: [holding("r1")] }), "dinesh").state.kind, "away");
  assert.equal(deskOfPersona(floor({ runs: [older, run("r3", "dinesh")], tasks: [holding("r1")] }), "dinesh").state.kind, "working");
  assert.equal(deskOfPersona(floor({ runs: [older, run("r9", "carla")], tasks: [holding("r1")] }), "dinesh").state.kind, "away");
});

test("nothing else makes a persona idle, and an ended run changes nothing", () => {
  const view = floor({ runs: [run("r1", "dinesh", { state: "ended" })] });

  assert.ok(view.desks.every((desk) => desk.state.kind === "idle"));
  assert.equal(deskLine(view.desks[0]), "");
  assert.equal(stateWord(view.desks[0].state), "Idle");
});

test("attention outranks activity: a card beats a live run, and a frozen task beats a live run", () => {
  const live = run("r1", "dinesh", { approvals: [approval("a1")] });
  assert.equal(deskOfPersona(floor({ runs: [live] }), "dinesh").state.kind, "needs_you");

  const frozen = task("t1", { persona_id: "carla", state: "frozen", attention: "frozen", frozen: "stop", run_id: "r2" });
  assert.equal(deskOfPersona(floor({ runs: [run("r2", "carla")], tasks: [frozen] }), "carla").state.kind, "coned_off");
});

test("activity outranks review, and review outranks away", () => {
  const verifying = task("t1", { persona_id: "dinesh", state: "verifying" });
  assert.equal(deskOfPersona(floor({ runs: [run("r1", "dinesh")], tasks: [verifying] }), "dinesh").state.kind, "working");
  assert.equal(deskOfPersona(floor({ runs: [run("r1", "dinesh", { state: "hibernated" })], tasks: [verifying, holding("r1")] }), "dinesh").state.kind, "in_review");
});

test("a card on a run whose persona is not on the roster, and tasks and goals with nobody to own them, land on the You list", () => {
  const view = floor({
    runs: [run("r9", "ghost", { approvals: [approval("a9")] })],
    tasks: [task("t1", { state: "verified", goal_id: "" }), task("t2", { persona_id: "ghost", attention: "blocked", state: "active" })],
  });

  assert.deepEqual(view.you.map((need) => need.key).sort(), ["card:a9", "task:t1", "task:t2"]);
  assert.equal(view.waiting, 3);
  assert.ok(view.desks.every((desk) => desk.needs.length === 0));
  const hostless = floorOf(inputOf({ roster: roster.filter((persona) => persona.role !== "host"), goals: [goal("g1", { state: "proposed" })] }));
  assert.deepEqual(hostless.you.map((need) => need.key), ["goal:g1:plan"]);
});

test("the needs on all desks and the You list equal the Inbox count, each item once, with the You count showing the whole inbox", () => {
  const view = floor({
    runs: [run("r1", "dinesh", { approvals: [approval("a1"), approval("a2")] }), run("r2", "ghost", { approvals: [approval("a3")] })],
    tasks: [task("t1", { persona_id: "carla", attention: "stalled", state: "active" }), task("t2", { state: "verified" })],
    goals: [goal("g1", { state: "proposed" }), goal("g2", { state: "ready_to_ship" })],
  });
  const keys = [...view.desks.flatMap((desk) => desk.needs), ...view.you].map((need) => need.key);

  assert.equal(view.waiting, 7);
  assert.equal(keys.length, 7);
  assert.equal(new Set(keys).size, 7);
  assert.equal(waitingText(view.waiting), "7 things are waiting for you.");
});

test("the waiting text says nothing is waiting, one thing, or how many", () => {
  assert.equal(waitingText(0), "Nothing is waiting for you.");
  assert.equal(waitingText(1), "1 thing is waiting for you.");
  assert.equal(waitingText(12), "12 things are waiting for you.");
});

test("every persona of the default team sits at the seat the pack gives it, and keeps it when renamed", () => {
  const view = floor();

  assert.equal(view.desks.length, 15);
  for (const desk of view.desks) {
    assert.deepEqual(desk.seat, everySeat[desk.personaId]);
  }
  const renamed = floorOf(inputOf({ roster: roster.map((persona) => (persona.id === "gwart" ? { ...persona, name: "Someone Else" } : persona)) }));
  assert.deepEqual(deskOfPersona(renamed, "gwart").at, everySeat.gwart.at);
  assert.equal(deskOfPersona(renamed, "gwart").name, "Someone Else");
});

test("a persona the pack does not know takes the spare garage desk, and a second and a third have no desk but are still listed", () => {
  const extra: Persona[] = [
    { id: "new-1", name: "Newcomer", role: "builder" },
    { id: "new-2", name: "Second", role: "builder" },
    { id: "new-3", name: "Third", role: "builder" },
  ];
  const view = floorOf(inputOf({ roster: [...roster, ...extra] }));

  assert.deepEqual({ room: deskOfPersona(view, "new-1").room, at: deskOfPersona(view, "new-1").at }, { room: "stealth-garage", at: spareSeats[0].at });
  assert.equal(spareSeats.length, 1);
  for (const id of ["new-2", "new-3"]) assert.deepEqual({ room: deskOfPersona(view, id).room, at: deskOfPersona(view, id).at }, { room: null, at: null });
  assert.equal(view.desks.length, 18);
  assert.ok(byAttention(view).flatMap((group) => group.desks).some((desk) => desk.personaId === "new-3"));
});

test("a persona the pack seats but the roster lacks has no desk", () => {
  const view = floorOf(inputOf({ roster: roster.filter((persona) => persona.id !== "dinesh") }));

  assert.equal(view.desks.length, 14);
  assert.equal(view.desks.find((desk) => desk.personaId === "dinesh"), undefined);
});

test("desks keep roster order, inside each group, whatever their state", () => {
  const view = floor({ runs: [run("r1", "monica"), run("r2", "dinesh")] });
  const working = byAttention(view).find((group) => group.state === "working")!;

  assert.deepEqual(working.desks.map((desk) => desk.personaId), ["dinesh", "monica"]);
  assert.deepEqual(view.desks.map((desk) => desk.personaId), roster.map((persona) => persona.id));
});

test("groups come in attention order and empty groups are left out", () => {
  const view = floor({
    runs: [run("r1", "dinesh"), run("r2", "carla", { state: "hibernated" }), run("r3", "gwart", { approvals: [approval("a1")] })],
    tasks: [task("t1", { persona_id: "gabe", state: "verifying" }), task("t2", { persona_id: "bighead", attention: "frozen", frozen: "x", state: "frozen" }), holding("r2", "carla")],
  });

  assert.deepEqual(byAttention(view).map((group) => [group.state, group.desks.length]), [["needs_you", 1], ["coned_off", 1], ["working", 1], ["in_review", 1], ["away", 1], ["idle", 10]]);
  assert.deepEqual(byAttention(floor()).map((group) => group.state), ["idle"]);
});

test("the summary names every group that has people, and says need or needs", () => {
  const view = floor({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] }), run("r2", "carla", { approvals: [approval("a2")] }), run("r3", "gabe")] });

  assert.equal(describeFloor(view), "15 personas: 2 need you, 1 working, 12 idle");
  assert.equal(describeFloor(floor({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] })), "15 personas: 1 needs you, 14 idle");
  assert.equal(describeFloor(floorOf(inputOf({ roster: [] }))), "No personas yet");
  assert.equal(describeFloor(floorOf(inputOf({ roster: [roster[0]] }))), "1 persona: 1 idle");
});

test("a desk's spoken name puts the state first and ends with the role and the room", () => {
  const view = floor({ tasks: [task("t1", { title: "Split the settings module", persona_id: "gwart", state: "frozen", attention: "frozen", frozen: "safety stop" })] });

  assert.equal(deskName(deskOfPersona(view, "gwart"), "Stealth garage"), "Gwart, coned off, safety stop: Split the settings module. builder, Stealth garage.");
  assert.equal(deskName(deskOfPersona(view, "dinesh"), "Stealth garage"), "Dinesh, idle. builder, Stealth garage.");
});

test("a streamed text delta that changes no state leaves the signature unchanged, and a new request changes it", async () => {
  const store = new Store();
  store.setPersonas(roster);
  const live: Snapshot = deskOf([run("r1", "erlich")]);
  store.load(live, null, { board: boardOf([]), usage: {} as never, goals: [] });
  const read = () => floorSignature(floorOf(inputOf({ roster: store.roster, runs: store.runs, tasks: store.tasks, goals: store.goals ?? [], lane: store.desk?.lane ?? null })));
  const before = read();

  store.appendLive("r1", "Thinking about ", "2026-12-23T00:00:00Z");
  store.appendLive("r1", "the plan.", "2026-12-23T00:00:01Z");
  await new Promise((resolve) => setTimeout(resolve, 5));
  assert.equal(read(), before);

  store.load(deskOf([run("r1", "erlich", { approvals: [approval("a1")] })]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.notEqual(read(), before);
});

test("a usage pause changes the signature of a desk that waits for it", () => {
  const paused = { paused: true, reason: "usage_limit" as const, resumes_at: "2026-11-27T21:40:00Z", detail: "" };
  const waits = { runs: [run("r1", "dinesh", { state: "hibernated" })], tasks: [holding("r1")] };

  assert.notEqual(floorSignature(floor({ ...waits, lane: noLane })), floorSignature(floor({ ...waits, lane: paused })));
});

function seeded(seed: number) {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

test("on generated states, the floor and the Inbox badge never disagree and every item lands once on the right owner", () => {
  const random = seeded(20261127);
  const pick = <T>(items: readonly T[]): T => items[Math.floor(random() * items.length)];
  const chance = (p: number) => random() < p;
  for (let round = 0; round < 400; round++) {
    const people = [...roster, ...(chance(0.3) ? [{ id: "extra", name: "Extra", role: "builder" }] : [])];
    const owners = [...people.map((persona) => persona.id), "ghost", ""];
    const goals = Array.from({ length: Math.floor(random() * 4) }, (_, i) =>
      goal(`g${i}`, { state: pick(["planning", "proposed", "running", "ready_to_ship", "shipped", "cancelled"] as const), problem: chance(0.2) ? "failed" : "" }),
    );
    const tasks = Array.from({ length: Math.floor(random() * 8) }, (_, i) =>
      task(`t${i}`, {
        state: pick(["ready", "active", "verifying", "verified", "done", "frozen", "cancelled"] as const),
        attention: pick(["", "", "blocked", "frozen", "approve", "stalled"] as const),
        waiting_needs_you: chance(0.2),
        waiting: "a decision",
        persona_id: pick(owners),
        goal_id: chance(0.5) && goals.length > 0 ? pick(goals).id : "",
      }),
    );
    const runs = Array.from({ length: Math.floor(random() * 6) }, (_, i) =>
      run(`r${i}`, pick(owners), { state: pick(["live", "starting", "hibernated", "interrupted", "ended"] as const), approvals: Array.from({ length: Math.floor(random() * 3) }, (_, k) => approval(`a${i}-${k}`)) }),
    );
    const store = new Store();
    store.setPersonas(people);
    store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals });
    const view = floorOf({
      roster: store.roster, runs: store.runs, tasks: store.tasks, goals: store.goals ?? [], cards: store.openCards, tasksWaiting: store.tasksWaiting,
      goalsWaiting: store.goalsWaiting, suggestionsWaiting: store.suggestionsWaiting, notesWaiting: store.notesWaiting, rooms: store.rooms ?? [], lane: null, pack: showPack, now: 0, done: [],
    });

    const expected = new Map<string, string>();
    const hostId = people.find((persona) => persona.role === "host")!.id;
    const onRoster = new Set(people.map((persona) => persona.id));
    for (const { run: r, approval: a } of store.openCards) expected.set(`card:${a.id}`, onRoster.has(r.persona_id) ? r.persona_id : "you");
    for (const t of store.tasksWaiting) expected.set(`task:${t.id}`, onRoster.has(t.persona_id) ? t.persona_id : "you");
    for (const { goal: g, need } of store.goalsWaiting) expected.set(`goal:${g.id}:${need.kind}`, hostId);

    const inbox = store.openCards.length + store.tasksWaiting.length + store.goalsWaiting.length;
    const placed = new Map<string, string>();
    for (const desk of view.desks) for (const need of desk.needs) assert.equal(placed.has(need.key), false, `${need.key} twice in round ${round}`), placed.set(need.key, desk.personaId);
    for (const need of view.you) assert.equal(placed.has(need.key), false, `${need.key} twice in round ${round}`), placed.set(need.key, "you");
    assert.deepEqual(placed, expected, `round ${round}`);
    assert.equal(placed.size, inbox, `round ${round}`);
    assert.equal(view.waiting, placed.size, `round ${round}`);
    for (const desk of view.desks) {
      const loud = desk.needs.filter((need) => !need.key.startsWith("task:") || !tasks.find((t) => `task:${t.id}` === need.key && t.attention === "frozen"));
      assert.equal(desk.state.kind === "needs_you", loud.length > 0, `round ${round} ${desk.personaId}`);
      if (desk.state.kind === "coned_off") assert.ok(desk.needs.length > 0 && loud.length === 0);
    }
  }
});

const placedCount = (view: FloorView) => view.desks.reduce((total, desk) => total + desk.needs.length, 0) + view.you.length;

type Fixture = { desk: Snapshot; board: Board; goals: GoalList };
const fixture = (name: string): Fixture => JSON.parse(readFileSync(new URL(`./testdata/${name}.json`, import.meta.url), "utf8"));

function floorOfFixture(name: string) {
  const { desk, board, goals } = fixture(name);
  const store = new Store();
  store.setPersonas(roster);
  store.load(desk, null, { board, usage: {} as never, goals: goals.goals });
  const view = floorOf(inputOf({ roster: store.roster, runs: store.runs, tasks: store.tasks, goals: store.goals ?? [], lane: desk.lane }));
  return { view, store, groups: byAttention(view).map((group) => [group.state, group.desks.map((desk) => desk.name)] as const) };
}

test("a snapshot taken while the demo's plan was ready puts the plan on Erlich and agrees with the badge", () => {
  const { view, store, groups } = floorOfFixture("floor-plan-ready");

  assert.deepEqual(groups[0], ["needs_you", ["Erlich"]]);
  assert.equal(groups[1][1].length, 14);
  assert.equal(deskLine(deskOfPersona(view, "erlich")), "Read the plan and approve it");
  assert.equal(placedCount(view), store.waitingCount);
  assert.equal(view.waiting, 1);
});

test("a snapshot taken while three builders waited on review shows them in review and Gilfoyle working", () => {
  const { view, store, groups } = floorOfFixture("floor-building");

  assert.deepEqual(groups.map(([state, names]) => [state, names.length]), [["working", 1], ["in_review", 3], ["idle", 11]]);
  assert.deepEqual(groups[0], ["working", ["Gilfoyle"]]);
  assert.equal(deskLine(deskOfPersona(view, "gilfoyle")), "3 tasks in review");
  assert.equal(deskLine(deskOfPersona(view, "bighead")), "Build the beta module, with Gilfoyle");
  assert.equal(placedCount(view), store.waitingCount);
  assert.equal(view.waiting, 0);
});

test("a snapshot taken when the goal was ready to push puts the push on Erlich and nobody else", () => {
  const { view, store, groups } = floorOfFixture("floor-ready-to-push");

  assert.deepEqual(groups.map(([state, names]) => [state, names.length]), [["needs_you", 1], ["idle", 14]]);
  assert.equal(deskLine(deskOfPersona(view, "erlich")), "Approve the push");
  assert.equal(deskHref(deskOfPersona(view, "erlich")), "#/goals/e9eadd1a-5a74-4b91-bd36-c19cc87f8ed1");
  assert.equal(placedCount(view), store.waitingCount);
});

test("a live run with no turn running is a conversation that is only listening, and reads idle; with a turn running or a task held it works", () => {
  assert.equal(deskOfPersona(floor({ runs: [run("r1", "dinesh", { turn_running: false })] }), "dinesh").state.kind, "idle");
  assert.equal(deskOfPersona(floor({ runs: [run("r1", "dinesh", { turn_running: true })] }), "dinesh").state.kind, "working");
  const held = deskOfPersona(floor({ runs: [run("r1", "dinesh", { turn_running: false })], tasks: [task("t1", { title: "Held", persona_id: "dinesh", run_id: "r1", state: "active" })] }), "dinesh");
  assert.equal(held.state.kind, "working");
  assert.equal(deskLine(held), "Held");
});

test("a run that is starting or resuming is working, whether or not a turn is running", () => {
  for (const state of ["starting", "resuming"] as const) {
    assert.equal(deskOfPersona(floor({ runs: [run("r1", "dinesh", { state, turn_running: false })] }), "dinesh").state.kind, "working", state);
  }
});

test("only the persona's active task headlines the working line: an old done task that names the run does not", () => {
  const old = task("t1", { title: "Old work", persona_id: "dinesh", run_id: "r1", state: "done" });
  const dinesh = deskOfPersona(floor({ runs: [run("r1", "dinesh")], tasks: [old] }), "dinesh");

  assert.equal(dinesh.state.kind, "working");
  assert.equal(deskLine(dinesh), "");
  assert.equal(deskHref(dinesh), null);
});

test("a task sent back for changes reads idle until the scheduler starts it again", () => {
  const view = floor({ tasks: [task("t1", { persona_id: "dinesh", state: "changes_requested" })] });

  assert.equal(deskOfPersona(view, "dinesh").state.kind, "idle");
});

test("two planning goals are both named and the line links to the first", () => {
  const view = floor({
    runs: [run("r1", "erlich")],
    goals: [goal("g1", { brief: "One\nmore" }), goal("g2", { brief: "Two" })],
  });
  const erlich = deskOfPersona(view, "erlich");

  assert.equal(deskLine(erlich), "Planning: One; Two");
  assert.equal(deskHref(erlich), "#/goals/g1");
});

test("goal needs go to the first host when the roster has two", () => {
  const view = floorOf(inputOf({
    roster: [...roster, { id: "host-2", name: "Second Host", role: "host" }],
    goals: [goal("g1", { state: "proposed" }), goal("g2", { state: "ready_to_ship" })],
  }));

  assert.equal(deskOfPersona(view, "erlich").needs.length, 2);
  assert.equal(deskOfPersona(view, "host-2").needs.length, 0);
});

test("the line separates the words the app wrote from the words a model wrote", () => {
  const kinds = (desk: Desk) => deskParts(desk).map((part) => `${part.kind}:${part.text}`);
  const cards = floor({ runs: [run("r1", "dinesh", { approvals: [approval("a1"), approval("a2")] })] });
  assert.deepEqual(kinds(deskOfPersona(cards, "dinesh")), ["model:Bash: echo a1", "app:, and 1 more"]);

  assert.deepEqual(kinds(deskOfPersona(floor({ goals: [goal("g1", { state: "proposed" })] }), "erlich")), ["app:Read the plan and approve it"]);

  const frozen = floor({ tasks: [task("t1", { title: "Split it", persona_id: "gwart", state: "frozen", attention: "frozen", frozen: "safety stop" })] });
  assert.deepEqual(kinds(deskOfPersona(frozen, "gwart")), ["model:safety stop", "app:: ", "model:Split it"]);

  const review = floor({ tasks: [task("t1", { title: "Retry", persona_id: "dinesh", state: "verifying" })] });
  assert.deepEqual(kinds(deskOfPersona(review, "dinesh")), ["model:Retry", "app:, with ", "model:Gilfoyle"]);

  const planning = floor({ runs: [run("r1", "erlich")], goals: [goal("g1", { brief: "One" }), goal("g2", { brief: "Two" })] });
  assert.deepEqual(kinds(deskOfPersona(planning, "erlich")), ["app:Planning: ", "model:One", "app:; ", "model:Two"]);

  const reviewing = floor({ runs: [run("r1", "gilfoyle")], tasks: [task("t1", { persona_id: "dinesh", state: "verifying" })] });
  assert.deepEqual(kinds(deskOfPersona(reviewing, "gilfoyle")), ["app:1 task in review"]);

  const away = floor({ runs: [run("r1", "dinesh", { state: "hibernated" })], tasks: [holding("r1")] });
  assert.deepEqual(kinds(deskOfPersona(away, "dinesh")), []);
});


const listOf = (runId: string, at: string, ...items: [string, "pending" | "doing" | "done"][]) => ({ runId, at, items: items.map(([text, state]) => ({ text, state })) });
const factsOf = (...lists: ReturnType<typeof listOf>[]) => ({ lists, conversations: new Map(), tasks: new Map() });

test("a person who is not working any more does not show an item as being done right now", () => {
  const list = listOf("r1", "2026-11-27T11:50:00Z", ["Write the plan", "done"], ["Hand it in", "doing"], ["Tidy up", "pending"]);
  const states = (view: FloorView, id: string) => deskOfPersona(view, id).progress?.items.map((item) => item.state);

  const ended = floor({ runs: [run("r1", "erlich", { state: "ended" })], progress: factsOf(list) });
  assert.deepEqual(states(ended, "erlich"), ["done", "done", "pending"]);

  const working = floor({ runs: [run("r1", "erlich")], tasks: [task("t1", { persona_id: "erlich", run_id: "r1", state: "active" })], progress: factsOf(list) });
  assert.deepEqual(states(working, "erlich"), ["done", "doing", "pending"]);
});

test("a suggested goal is a need of the host's desk, shown with its own words", () => {
  const view = floor({ suggestions: [{ id: "s1", brief: "Add a logo\nand more", at: null }] });
  const erlich = deskOfPersona(view, "erlich");

  assert.deepEqual(erlich.needs, [{ key: "suggestion:s1", text: "Suggests a goal", href: "#/inbox", source: "app", about: "Add a logo", reason: "Decision", since: Date.parse("2026-11-27T12:00:00Z") }]);
  assert.equal(erlich.state.kind, "needs_you");
  assert.deepEqual(view.you, []);
  assert.equal(view.waiting, 1);
});

test("a waiting note sits on the owner's own figure and leaves its author's desk as it was", () => {
  const view = floor({ notes: [note("n1", "dinesh", { title: "Deploys on Friday" })] });

  assert.deepEqual(view.you, [{ key: "note:n1", text: "A note waits for you to accept", href: "#/inbox", source: "app", about: "Deploys on Friday", reason: "Decision", since: Date.parse("2026-12-01T12:00:00Z") }]);
  assert.equal(deskOfPersona(view, "dinesh").state.kind, "idle");
  assert.deepEqual(deskOfPersona(view, "dinesh").needs, []);
  assert.equal(view.waiting, 1);
});

const asksWire = parseAskList(JSON.parse(readFileSync(new URL("./testdata/asks_wire.json", import.meta.url), "utf8"))) as AskList;
const askOf = (id: string) => asksWire.open.find((candidate) => candidate.id === id)!;
const confirmationOf = (extra: Parameters<typeof confirmationWire>[0]) => parseConfirmation(confirmationWire(extra)) as Confirmation;

test("every kind of need carries the reason it waits", () => {
  const input = inputOf({
    roster,
    runs: [run("r1", "dinesh", { approvals: [approval("a1")] })],
    tasks: [task("t1", { persona_id: "carla", state: "active", attention: "blocked" }), task("t9", { goal_id: "cancelled" })],
    goals: [
      goal("plan", { state: "proposed" }),
      goal("ship", { state: "ready_to_ship" }),
      goal("failed", { problem: "no plan" }),
      goal("answered", { answered: true }),
      goal("amended", { state: "ready_to_ship", amendment: { reason: "r", brief: "", added: [], dropped: [] } }),
      goal("cancelled", { state: "cancelled", tasks: [{ task_id: "t9", key: "k", title: "t", state: "ready", persona_id: "", kind: "code", attempts: 0, attention: "" }] }),
    ],
    hires: [{ role: "builder", reason: "1 task is waiting for a builder.", tasks: [], candidates: [] }],
    rooms: [room("rm1", { state: "escalated" })],
    suggestions: [{ id: "s1", brief: "Add a logo", at: null }],
    notes: [note("n1", "dinesh")],
  });
  const view = floorOf({
    ...input,
    asks: [askOf("ask-db"), askOf("ask-plan")],
    confirmations: [confirmationOf({ id: "c1", command: "approval.decide", approval_id: "a9", persona_id: "dinesh" }), confirmationOf({ id: "c2", command: "git.push", persona_id: "dinesh" })],
    redPulls: [{ address: "o/r#1", repo: "o/r", number: 1, title: "t", tries: 0, reason: "host_off" }],
  });
  const needs = [...view.desks.flatMap((desk) => desk.needs), ...view.you];

  assert.deepEqual(Object.fromEntries(needs.map((need) => [need.key, need.reason])), {
    "card:a1": "Permission",
    "confirmation:c1": "Permission",
    "confirmation:c2": "Decision",
    "ask:ask-db": "Question",
    "ask:ask-plan": "Plan",
    "task:t1": "Stuck",
    "goal:plan:plan": "Plan",
    "goal:ship:ship": "Push",
    "goal:failed:plan_failed": "Stuck",
    "goal:answered:answered": "Decision",
    "goal:amended:amendment": "Decision",
    "goal:cancelled:cancel_open": "Decision",
    "hire:builder": "Hire",
    "room:rm1": "Decision",
    "suggestion:s1": "Decision",
    "note:n1": "Decision",
    "pull:o/r#1": "Decision",
  });
});

test("a need with a time on the wire is as old as that time", () => {
  const view = floorOf({
    ...inputOf({ roster, runs: [run("r1", "dinesh", { approvals: [approval("a1", { opened_at: "2026-11-27T11:00:00Z" })] })] }),
    asks: [askOf("ask-db")],
    confirmations: [confirmationOf({ id: "c2", command: "git.push", persona_id: "dinesh", requested_at: "2026-11-27T11:30:00Z" })],
    seen: new Map([["card:a1", 5]]),
  });

  assert.deepEqual(Object.fromEntries(view.desks.flatMap((desk) => desk.needs).map((need) => [need.key, need.since])), {
    "card:a1": Date.parse("2026-11-27T11:00:00Z"),
    "confirmation:c2": Date.parse("2026-11-27T11:30:00Z"),
    "ask:ask-db": Date.parse(askOf("ask-db").askedAt),
  });
});

test("a suggestion, a note and a task waiting for approval are as old as their time on the wire", () => {
  const before = "2026-11-27T09:00:00Z";
  const view = floor({
    tasks: [task("t1", { persona_id: "carla", state: "verified", attention: "approve", state_since: before }), task("t2", { persona_id: "gabe", state: "active", attention: "blocked", state_since: before })],
    suggestions: [{ id: "s1", brief: "Add a logo", at: before }],
    notes: [note("n1", "dinesh", { proposed_at: before })],
  });
  const since = Object.fromEntries([...view.desks.flatMap((desk) => desk.needs), ...view.you].map((need) => [need.key, need.since]));

  assert.deepEqual(since, { "task:t1": Date.parse(before), "task:t2": Date.parse("2026-11-27T12:00:00Z"), "suggestion:s1": Date.parse(before), "note:n1": Date.parse(before) });
});

test("a person only waits when none of their runs is busy with a turn", () => {
  const waitsOnly = (runs: ReturnType<typeof run>[], asks = [] as ReturnType<typeof askOf>[]) => deskOfPersona(floorOf({ ...inputOf({ roster, runs, tasks: [task("t1", { persona_id: "dinesh", state: "active", attention: "blocked" })] }), asks }), "dinesh").waitsOnly;
  const asking = (blocking: boolean) => [{ ...askOf("ask-db"), runId: "r1", blocking }];

  assert.equal(waitsOnly([]), true);
  assert.equal(waitsOnly([run("r1", "dinesh")]), false);
  assert.equal(waitsOnly([run("r1", "dinesh", { turn_running: false })]), true);
  assert.equal(waitsOnly([run("r1", "dinesh", { waiting: true })]), true);
  assert.equal(waitsOnly([run("r1", "dinesh", { approvals: [approval("a1")] })]), true);
  assert.equal(waitsOnly([run("r1", "dinesh")], asking(true)), true);
  assert.equal(waitsOnly([run("r1", "dinesh")], asking(false)), false);
  assert.equal(waitsOnly([run("r1", "dinesh", { waiting: true }), run("r2", "dinesh")]), false);
  assert.equal(waitsOnly([run("r2", "carla")]), true);
});
