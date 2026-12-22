import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { byAttention, deskHref, deskLine, deskName, deskParts, describeFloor, floorOf, floorSignature, stateWord, type Desk, type FloorView } from "./floormodel.ts";
import { detailsOf } from "./floornav.ts";
import { showPack } from "./pack.ts";
import { Store } from "./store.ts";
import { approval, boardOf, deskOf, goal, inputOf, room, run, task, team, type World } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const floor = (world: Partial<Omit<World, "roster">> = {}) => floorOf(inputOf({ roster, ...world }));
const deskOfPersona = (view: FloorView, id: string): Desk => view.desks.find((desk) => desk.personaId === id)!;

test("a party of an open room between turns is In a war room, with the Bikeshed's line naming the other party and a link to the room", () => {
  const view = floor({ rooms: [room("r1", { topic: "Who owns the limiter" })] });
  const dinesh = deskOfPersona(view, "dinesh");

  assert.equal(dinesh.state.kind, "in_war_room");
  assert.equal(stateWord(dinesh.state), "In a war room");
  assert.equal(deskLine(dinesh), "Bikeshed: Who owns the limiter, with Gilfoyle");
  assert.equal(deskHref(dinesh), "#/rooms/r1");
  assert.deepEqual(deskParts(dinesh).map((part) => part.kind), ["app", "model", "app", "model"]);
  assert.equal(deskName(dinesh, "Stealth garage"), "Dinesh, in a war room, Bikeshed: Who owns the limiter, with Gilfoyle. builder, Stealth garage.");
  assert.equal(deskLine(deskOfPersona(view, "gilfoyle")), "Bikeshed: Who owns the limiter, with Dinesh");
});

test("the name of the war room in a desk's line comes from the pack", () => {
  const other = { ...showPack, warRoom: "Arbitration table" };
  const view = floorOf({ ...inputOf({ roster, rooms: [room("r1", { topic: "T" })] }), pack: other });

  assert.equal(deskLine(deskOfPersona(view, "dinesh")), "Arbitration table: T, with Gilfoyle");
});

test("the moderator is In a war room too, with both parties named, and a deciding room counts as open", () => {
  const view = floor({ rooms: [room("r1", { state: "deciding", topic: "T" })] });
  const erlich = deskOfPersona(view, "erlich");

  assert.equal(erlich.state.kind, "in_war_room");
  assert.equal(deskLine(erlich), "Bikeshed: T, with Dinesh and Gilfoyle");
  assert.equal(erlich.warRooms[0].role, "moderator");
});

test("a room that is decided, closed or sent to you puts nobody In a war room", () => {
  for (const state of ["decided", "closed", "escalated"] as const) {
    const view = floor({ rooms: [room("r1", { state, task_id: "t1", kind: "review_pingpong" })], tasks: [task("t1")] });
    assert.ok(!view.desks.some((desk) => desk.state.kind === "in_war_room"), state);
    assert.deepEqual(deskOfPersona(view, "dinesh").warRooms, [], state);
  }
});

test("In a war room wins over Working only while the working run is the room's turn", () => {
  const turn = run("turn-1", "dinesh", { turn_running: true });
  const review = run("review-1", "dinesh", { turn_running: true });
  const open = (turnRun: string) => room("r1", { turn_run_id: turnRun });

  assert.equal(deskOfPersona(floor({ runs: [turn], rooms: [open("turn-1")] }), "dinesh").state.kind, "in_war_room");
  assert.equal(deskOfPersona(floor({ runs: [review], rooms: [open("turn-1")] }), "dinesh").state.kind, "working", "a review run is not the turn");
  assert.equal(deskOfPersona(floor({ runs: [review], rooms: [open("")] }), "dinesh").state.kind, "working", "between turns another working run still reads Working");
  assert.equal(deskOfPersona(floor({ runs: [], rooms: [open("")] }), "dinesh").state.kind, "in_war_room", "between turns the party is in the room");
  assert.equal(deskOfPersona(floor({ runs: [turn], rooms: [open("turn-1")] }), "gilfoyle").state.kind, "in_war_room");
  const ended = run("turn-1", "dinesh", { state: "ended" });
  assert.equal(deskOfPersona(floor({ runs: [ended], rooms: [open("turn-1")] }), "dinesh").state.kind, "in_war_room", "an ended turn leaves the party in the room");
});

test("a persona in a war room who is also in review reads In a war room, and a need or a cone still wins over it", () => {
  const verifying = task("t9", { persona_id: "dinesh", state: "verifying" });
  assert.equal(deskOfPersona(floor({ tasks: [verifying], rooms: [room("r1")] }), "dinesh").state.kind, "in_war_room");
  assert.equal(deskOfPersona(floor({ tasks: [verifying] }), "dinesh").state.kind, "in_review");
  const asked = floor({ runs: [run("r2", "dinesh", { approvals: [approval("a")] })], rooms: [room("r1")] });
  assert.equal(deskOfPersona(asked, "dinesh").state.kind, "needs_you");
  assert.equal(deskOfPersona(asked, "dinesh").warRooms.length, 1, "the room is still listed for Details");
  const coned = floor({ tasks: [task("t1", { persona_id: "dinesh", state: "frozen", attention: "frozen", frozen: "safety stop", waiting_needs_you: true })], rooms: [room("r1")] });
  assert.equal(deskOfPersona(coned, "dinesh").state.kind, "coned_off");
});

test("In a war room sits right after Working in the List's order, and the summary counts it", () => {
  const busy = { runs: [run("r2", "carla")], tasks: [task("t1", { persona_id: "carla", run_id: "r2", state: "active" })] };
  const view = floor({ ...busy, rooms: [room("r1")] });
  const states = byAttention(view).map((group) => group.state);

  assert.deepEqual(states.slice(0, 3), ["working", "in_war_room", "idle"]);
  assert.match(describeFloor(view), /3 in a war room/);
  assert.notEqual(floorSignature(view), floorSignature(floor(busy)));
});

test("a war room moves only its own people: every other desk keeps its seat, and everyone keeps the desk that is theirs", () => {
  const without = floor();
  const within = floor({ rooms: [room("r1")] });
  const mine = new Set(["dinesh", "gilfoyle", "erlich"]);

  assert.deepEqual(within.desks.filter((desk) => !mine.has(desk.personaId)).map((desk) => [desk.personaId, desk.room, desk.at]), without.desks.filter((desk) => !mine.has(desk.personaId)).map((desk) => [desk.personaId, desk.room, desk.at]));
  assert.deepEqual(within.desks.map((desk) => [desk.personaId, desk.seat]), without.desks.map((desk) => [desk.personaId, desk.seat]));
});

test("the Details of a persona list the open room as a card that links the room page, even while another run reads Working", () => {
  const working = floor({ runs: [run("r2", "dinesh")], tasks: [task("t1", { persona_id: "dinesh", run_id: "r2", state: "active" })], rooms: [room("r1", { topic: "Topic" })] });
  const dinesh = deskOfPersona(working, "dinesh");
  const details = detailsOf(dinesh, showPack);

  assert.equal(dinesh.state.kind, "working");
  assert.deepEqual(details.warRooms, [{ id: "r1", topic: "Topic", role: "Party", with: "Gilfoyle", href: "#/rooms/r1" }]);
  assert.deepEqual(detailsOf(deskOfPersona(working, "erlich"), showPack).warRooms.map((card) => card.role), ["Moderator"]);
  assert.deepEqual(detailsOf(deskOfPersona(working, "carla"), showPack).warRooms, []);
});

test("Open a war room is offered on every desk but the host's", () => {
  const view = floor();

  assert.ok(detailsOf(deskOfPersona(view, "dinesh"), showPack).links.some((link) => link.label === "Open a war room" && link.href === "#/rooms/new/dinesh"));
  assert.ok(!detailsOf(deskOfPersona(view, "erlich"), showPack).links.some((link) => link.label === "Open a war room"));
});

test("an escalated owner room lands on the host's desk as a need, linking the room", () => {
  const view = floor({ rooms: [room("r1", { state: "escalated", topic: "Tabs or spaces", ending: "Gilfoyle objected." })] });
  const erlich = deskOfPersona(view, "erlich");

  assert.equal(erlich.state.kind, "needs_you");
  assert.deepEqual(erlich.needs.map((need) => [need.key, need.text, need.href]), [["room:r1", "War room needs you: Tabs or spaces", "#/rooms/r1"]]);
  assert.equal(detailsOf(erlich, showPack).needs[0].label, "Open the war room");
  assert.equal(view.waiting, 1);
});

test("with no host on the roster an escalated owner room is in the You list", () => {
  const view = floorOf(inputOf({ roster: roster.filter((persona) => persona.role !== "host"), rooms: [room("r1", { state: "escalated" })] }));

  assert.deepEqual(view.you.map((need) => need.key), ["room:r1"]);
  assert.equal(view.waiting, 1);
});

test("the needs on all desks plus the You list equal the Inbox count, with an escalated owner room and an escalated task room each counted once", () => {
  const running = goal("g1", { state: "running", tasks: [{ task_id: "t1", key: "a", title: "Build it", state: "changes_requested", persona_id: "dinesh", kind: "code", attempts: 2, attention: "" }] });
  const stuck = task("t1", { goal_id: "g1", persona_id: "dinesh", state: "changes_requested", attempts: 2, waiting: "needs you: Gilfoyle objected.", waiting_needs_you: true, title: "Build it" });
  const rooms = [
    room("owner", { state: "escalated", topic: "Owner topic" }),
    room("taskroom", { state: "escalated", kind: "review_pingpong", task_id: "t1", goal_id: "g1", attempt: 2, topic: "Task topic" }),
    room("talking", { state: "open" }),
    room("done", { state: "decided", ended_at: "2026-12-01T12:00:00Z" }),
  ];
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([stuck]), usage: {} as never, goals: [running], rooms: { as_of_seq: 1, rooms } });
  const view = floorOf({
    roster: store.roster, runs: store.runs, tasks: store.tasks, goals: store.goals ?? [], cards: store.openCards, tasksWaiting: store.tasksWaiting, goalsWaiting: store.goalsWaiting, suggestionsWaiting: store.suggestionsWaiting, notesWaiting: store.notesWaiting,
    rooms: store.rooms ?? [], lane: null, pack: showPack, now: 0, done: [],
  });

  const placed = [...view.desks.flatMap((desk) => desk.needs.map((need) => need.key)), ...view.you.map((need) => need.key)];
  assert.deepEqual(placed.sort(), ["room:owner", "task:t1"]);
  assert.equal(store.waitingCount, 2);
  assert.equal(view.waiting, store.waitingCount);
  assert.equal(placed.length, store.waitingCount);
  assert.equal(deskOfPersona(view, "dinesh").needs[0].key, "task:t1");
  assert.equal(deskOfPersona(view, "erlich").needs[0].key, "room:owner");
});

test("an escalated task room whose task no longer waits for you adds nothing: the task is the only count", () => {
  const rooms = [room("taskroom", { state: "escalated", kind: "review_pingpong", task_id: "t1", attempt: 2 })];
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([task("t1", { state: "active", attempts: 3 })]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms } });

  assert.equal(store.waitingCount, 0);
  assert.deepEqual(store.roomsWaiting, []);
});
