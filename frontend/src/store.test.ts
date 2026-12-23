import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";
import type { Board, Desk, Goal, Room, Task } from "./api.ts";
import { floorOf } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { decodeEvent } from "./events.ts";
import { parseAsk } from "./askmodel.ts";
import { parseConfirmationList, unconfirmedCards } from "./confirmmodel.ts";
import { Store } from "./store.ts";
import { confirmationWire } from "./testing/confirmkit.ts";
import { approval, goal as goalOf, projectAt, room, rootAt, run as runOf, task as taskOf } from "./testing/floorkit.ts";

const at = "2026-11-26T12:00:00Z";
const later = "2099-01-01T00:00:00Z";
const event = (type: string, data: object, seq = 1) => {
  const decoded = decodeEvent({ seq, type, v: 1, at, data });
  assert.ok(decoded);
  return decoded;
};

const plan = {
  rationale: "a first",
  items: [{ key: "a", contract: { title: "Task a", objective: "do a", criteria: ["a exists"], constraints: [], scope: [] }, role: "builder", size: "S", depends_on: [] }],
};

const desk = (hostRun: boolean): Desk => ({
  as_of_seq: 1, lane_paused: false, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, runtimes: { claude: { state: "ok", blocked: false, found: "2.1.332", minimum: "2.1.332", tested: "2.1.332", path: "/usr/local/bin/claude", printed: "" } }, first_run: { state: "open" }, owner: { look: null }, chip: false, max_live: 4,
  runs: hostRun ? [{ id: "r1", persona_id: "erlich", state: "live", waiting: false, turn_running: true, turns: 1, model: "m", workspace: "w", confined: true, ended_as: "", session: "", resumes_session: false, approvals: [] }] : [],
});

const task = (id: string, extra: Partial<Task> = {}): Task => ({
  id, project_id: "p", title: `Task ${id}`, objective: "o", criteria: [], constraints: [], scope: [], state: "ready", persona_id: "", run_id: "", attempts: 0,
  branch: "", blocker: "", frozen: "", bases: [], commit: "", delivery: [], landings: [], checklist: [], attention: "",
  goal_id: "", deps: [], role: "", size: "", stalled: "", merge: "", waiting: "", waiting_needs_you: false, ...extra,
});

const board = (tasks: Task[]): Board => ({ as_of_seq: 1, projects: [projectAt("p", "Demo", rootAt("/r", "main"))], tasks });

const fetches: string[] = [];
let lanePaused = false;
let roomsAnswer: Room[] = [];
let boardAnswer: Task[] | null = null;
const realWindow = (globalThis as { window?: unknown }).window;
const realFetch = globalThis.fetch;

beforeEach(() => {
  fetches.length = 0;
  lanePaused = false;
  roomsAnswer = [];
  boardAnswer = null;
  (globalThis as { window?: unknown }).window = globalThis;
  globalThis.fetch = (async (input: string | URL | Request) => {
    fetches.push(String(input));
    const body = String(input).endsWith("/snapshot/desk")
      ? { ...desk(false), lane: { paused: lanePaused, reason: "usage_limit", resumes_at: null, detail: "" } }
      : String(input).endsWith("/snapshot/rooms")
        ? { as_of_seq: 9, rooms: roomsAnswer }
        : String(input).endsWith("/snapshot/board") && boardAnswer !== null
          ? board(boardAnswer)
          : { as_of_seq: 9, goals: [], projects: [], tasks: [] };
    return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
});

const opened: Store[] = [];

afterEach(() => {
  for (const store of opened.splice(0)) store.stopSnoozeTimer();
  (globalThis as { window?: unknown }).window = realWindow;
  globalThis.fetch = realFetch;
});

function loaded(tasks: Task[] = [], goals: Goal[] = [], hostRun = false): Store {
  const store = new Store();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }]);
  store.load(desk(hostRun), null, { board: board(tasks), usage: {} as never, goals });
  return store;
}

test("goal events update the goals of the store at once, and each change reaches the listeners", () => {
  const store = loaded();
  let changes = 0;
  store.subscribe(() => (changes += 1));

  store.ingest(event("goal.submitted", { goal_id: "g1", project_id: "p", brief: "Add a thing" }));
  assert.deepEqual(store.goals?.map((g) => [g.id, g.state]), [["g1", "planning"]]);
  store.ingest(event("goal.plan_proposed", { goal_id: "g1", plan }));
  assert.equal(store.goalById("g1")?.state, "proposed");
  assert.deepEqual(store.goalsWaiting.map(({ goal, need }) => [goal.id, need.kind]), [["g1", "plan"]]);
  store.ingest(event("goal.approved", { goal_id: "g1", task_ids: ["t1"], approved_by: "owner", note: "" }));
  assert.equal(store.goalById("g1")?.state, "running");
  assert.deepEqual(store.goalsWaiting, [], "an approved goal waits for nothing");
  store.ingest(event("goal.ready", { goal_id: "g1" }));
  assert.deepEqual(store.goalsWaiting.map(({ need }) => need.kind), ["ship"]);
  store.ingest(event("goal.shipped", { goal_id: "g1", landings: [{ root: "r", branch: "b", pushed: true, pull_request: "", compare: "https://github.com/o/r/compare/main...b" }] }));
  assert.equal(store.goalById("g1")?.state, "shipped");
  assert.deepEqual(store.goalsWaiting, []);
  assert.equal(changes, 5);
  assert.deepEqual(fetches, [], "events the client can apply need no reload");
});

test("an event about a goal the store does not hold reloads the goals", async () => {
  const store = loaded();

  store.ingest(event("goal.ready", { goal_id: "unknown" }));
  await new Promise((resolve) => setTimeout(resolve, 200));

  assert.deepEqual(fetches, ["/api/v1/snapshot/goals"]);
});

test("the goal page hears about its goal and about its tasks, and only those", () => {
  const store = loaded([task("t1", { goal_id: "g1" }), task("solo")]);
  const heard: string[] = [];
  store.onGoalActivity((goalId) => heard.push(goalId));

  store.ingest(event("goal.cancelled", { goal_id: "g1" }));
  store.ingest(event("task.merged", { task_id: "t1", goal_id: "g1", commit: "c" }));
  store.ingest(event("task.ready", { task_id: "t1" }));
  store.ingest(event("task.ready", { task_id: "solo" }));
  store.ingest(event("run.hibernated", { run_id: "r1" }));

  assert.deepEqual(heard, ["g1", "g1", "g1"]);
});

test("the inbox counts what the owner must do: a verified single task, a stalled task, a plan, but not a verified task of a goal", () => {
  const store = loaded([
    task("single", { state: "verified", attention: "approve" }),
    task("merging", { state: "verified", goal_id: "g1" }),
    task("stuck", { state: "verifying", goal_id: "g1", attention: "stalled" }),
  ], [{ id: "g1", state: "ready_to_ship" } as Goal]);

  assert.deepEqual(store.tasksWaiting.map((t) => t.id), ["single", "stuck"]);
});

test("the inbox counts a goal task that used its attempts and a dependent of a cancelled task, so the owner is told", () => {
  const goal = { id: "g1", state: "running", brief: "x", tasks: [{ task_id: "spent" }, { task_id: "orphan" }, { task_id: "waits" }], total: 3, merged: 0, cancelled: 0, problem: "", plan: { rationale: "", items: [] } } as unknown as Goal;
  const store = loaded([
    task("spent", { goal_id: "g1", state: "changes_requested", waiting: "needs you: it has used its 3 attempts", waiting_needs_you: true }),
    task("orphan", { goal_id: "g1", waiting: "needs you: waiting on Build alpha, which was cancelled. Cancel this task too to finish the goal without it, or cancel the goal.", waiting_needs_you: true }),
    task("waits", { goal_id: "g1", waiting: "waiting for Task a" }),
  ], [goal]);

  assert.deepEqual(store.tasksWaiting.map((t) => t.id), ["spent", "orphan"]);
  assert.equal(store.waitingCount, 2);
});

test("a cancelled goal with an open task is counted among the goals that need the owner", () => {
  const goal = { id: "g1", state: "cancelled", brief: "x", tasks: [{ task_id: "a" }], total: 1, merged: 0, cancelled: 0, problem: "", plan: { rationale: "", items: [] } } as unknown as Goal;
  const store = loaded([task("a", { goal_id: "g1", state: "active" })], [goal]);

  assert.deepEqual(store.goalsWaiting.map(({ need }) => need.kind), ["cancel_open"]);
  assert.equal(store.waitingCount, 1);
  assert.deepEqual(store.goalsWaiting.map(({ goal }) => goal.id), ["g1"]);
});

test("a failed plan asks for a retry until the replan event clears the failure, whatever the desk says", () => {
  const failed = { id: "g1", state: "planning", problem: "a cycle", brief: "x", tasks: [], plan: { rationale: "", items: [] } } as unknown as Goal;
  const store = loaded([], [failed], true);

  assert.deepEqual(store.goalsWaiting.map(({ need }) => need.kind), ["plan_failed"]);
  store.ingest(event("goal.replanning", { goal_id: "g1" }));
  assert.deepEqual(store.goalsWaiting, []);
  assert.equal(store.goalById("g1")?.problem, "");
  assert.equal(loaded().hostName(), "Erlich");
});

const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

test("when the lane pauses or resumes the board is read again, because the waiting reasons of tasks change with it", async () => {
  await pause(250);
  const store = loaded();
  fetches.length = 0;
  lanePaused = true;

  await store.refresh();
  await pause(250);

  assert.deepEqual(fetches, ["/api/v1/snapshot/desk", "/api/v1/snapshot/board"]);
  fetches.length = 0;
  await store.refresh();
  await pause(250);
  assert.deepEqual(fetches, ["/api/v1/snapshot/desk"], "an unchanged lane reads nothing else");
});

test("live reply text is dropped when the run ends or is interrupted, so a resumed run does not append to it", () => {
  const store = loaded([], [], true);
  const live = () => store.liveTextOf("r1");

  for (const [type, data] of [
    ["run.message", { run_id: "r1", role: "assistant", text: "done" }],
    ["run.turn.completed", { run_id: "r1", is_error: false, terminal_reason: "", turns: 1, input: 1, output: 1, cache_read: 0, cache_write: 0, cost_usd: 0, context_tokens: 1 }],
    ["run.turn.interrupted", { run_id: "r1", escalated: false }],
    ["run.ended", { run_id: "r1", outcome: "stopped", exit_code: 0, swept: 0 }],
    ["run.interrupted", { run_id: "r1", reason: "crash" }],
  ] as const) {
    store.appendLive("r1", "partial reply", later);
    assert.equal(live(), "partial reply");
    store.ingest(event(type, data));
    assert.equal(live(), "", `${type} clears the partial reply`);
  }
});

test("live text of one run is kept when another run ends", () => {
  const store = loaded([], [], true);
  store.appendLive("r1", "still talking", later);

  store.ingest(event("run.ended", { run_id: "r2", outcome: "stopped", exit_code: 0, swept: 0 }));

  assert.equal(store.liveTextOf("r1"), "still talking");
});

type Reply = { resolve: (body: object) => void };

function slowFetch(): Reply[] {
  const waiting: Reply[] = [];
  globalThis.fetch = (() =>
    new Promise<Response>((resolve) => {
      waiting.push({ resolve: (body) => resolve(new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } })) });
    })) as typeof fetch;
  return waiting;
}

test("a board snapshot that lands after a newer one is dropped", async () => {
  const store = loaded();
  const waiting = slowFetch();
  const older = store.refreshBoard();
  const newer = store.refreshBoard();

  waiting[1].resolve({ as_of_seq: 7, projects: [], tasks: [task("new")] });
  await newer;
  waiting[0].resolve({ as_of_seq: 5, projects: [], tasks: [task("old")] });
  await older;

  assert.deepEqual(store.tasks.map((t) => t.id), ["new"]);
});

test("a board snapshot older than the one the store holds is dropped", async () => {
  const store = loaded([task("held")]);
  const waiting = slowFetch();
  const stale = store.refreshBoard();

  waiting[0].resolve({ as_of_seq: 0, projects: [], tasks: [] });
  await stale;

  assert.deepEqual(store.tasks.map((t) => t.id), ["held"]);
});

test("a goals snapshot that lands after a newer one is dropped", async () => {
  const store = loaded();
  const waiting = slowFetch();
  const older = store.refreshGoals();
  const newer = store.refreshGoals();

  waiting[1].resolve({ as_of_seq: 8, goals: [{ id: "g-new" }] });
  await newer;
  waiting[0].resolve({ as_of_seq: 6, goals: [{ id: "g-old" }] });
  await older;

  assert.deepEqual(store.goals?.map((g) => g.id), ["g-new"]);
});

test("a listener hears every decoded event, persona events included", async () => {
  const store = loaded();
  const heard: string[] = [];
  store.onEvent((e) => heard.push(e.type));

  store.ingest(event("persona.message_queued", { persona_id: "erlich", message_id: "m", text: "hi" }));
  store.ingest(event("run.hibernated", { run_id: "r1" }));
  store.ingest(event("goal.cancelled", { goal_id: "g1" }));

  assert.deepEqual(heard, ["persona.message_queued", "run.hibernated", "goal.cancelled"]);
  await new Promise((resolve) => setTimeout(resolve, 200));
});

test("a persona event is not a run event even when it names a run: no feed, no desk reload", async () => {
  const store = loaded([], [], true);

  store.ingest(event("persona.message_delivered", { persona_id: "erlich", message_id: "m", run_id: "r1" }));
  await new Promise((resolve) => setTimeout(resolve, 200));

  assert.deepEqual(fetches, []);
});

test("persona created and updated events change the roster of the store", () => {
  const store = loaded();

  store.ingest(event("persona.created", { persona_id: "jared", name: "Jared", role: "builder", custom: false }));
  store.ingest(event("persona.updated", { persona_id: "erlich", from: "Erlich", to: "Erlich B." }));
  store.ingest(event("persona.updated", { persona_id: "ghost", from: "a", to: "b" }));

  assert.deepEqual(store.roster.map((p) => [p.id, p.name, p.role]), [["erlich", "Erlich B.", "host"], ["jared", "Jared", "builder"]]);
});

test("a custom persona arrives and a role change moves the host", () => {
  const store = loaded();

  store.ingest(event("persona.created", { persona_id: "celeste", name: "Celeste", role: "pm", custom: true }));
  assert.deepEqual(store.personaOf("celeste"), { id: "celeste", name: "Celeste", role: "pm", custom: true });
  store.ingest(event("persona.role_changed", { persona_id: "erlich", from: "host", to: "pm" }));
  store.ingest(event("persona.role_changed", { persona_id: "celeste", from: "pm", to: "host" }));
  store.ingest(event("persona.role_changed", { persona_id: "ghost", from: "pm", to: "host" }));

  assert.equal(store.hostName(), "Celeste");
  assert.equal(store.roster.filter((persona) => persona.role === "host").length, 1);
  assert.equal(store.personaOf("erlich")?.role, "pm");
  store.ingest(event("persona.brief_set", { persona_id: "celeste" }));
});

test("the owner's look starts as the desk's, an owner.look_set event replaces it and tells open pages, and null goes back to none", () => {
  const store = loaded([], [], true);
  assert.equal(store.ownerLook, null);
  const look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: ["headset"] };
  let changes = 0;
  store.subscribe(() => void changes++);

  store.ingest(event("owner.look_set", { look }));
  assert.deepEqual(store.ownerLook, look);
  assert.equal(changes, 1, "open pages are told");
  store.ingest(event("owner.look_set", { look: null }));

  assert.equal(store.ownerLook, null);
  assert.equal(changes, 2);
});

test("a look set on a persona reaches the roster, a null look clears it, and an unknown persona is ignored", () => {
  const store = loaded([], [], true);
  store.ingest(event("persona.created", { persona_id: "celeste", name: "Celeste", role: "pm", custom: true }));
  const look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: ["headset"] };
  let changes = 0;
  store.subscribe(() => void changes++);

  store.ingest(event("persona.look_set", { persona_id: "celeste", look }));
  assert.deepEqual(store.personaOf("celeste")?.look, look);
  assert.equal(changes, 1, "open pages are told");
  store.ingest(event("persona.look_set", { persona_id: "ghost", look }));
  assert.equal(store.personaOf("ghost"), undefined);
  store.ingest(event("persona.look_set", { persona_id: "celeste", look: null }));

  assert.equal(store.personaOf("celeste")?.look, undefined);
  assert.equal("look" in store.personaOf("celeste")!, false);
  assert.deepEqual(store.personaOf("celeste"), { id: "celeste", name: "Celeste", role: "pm", custom: true });
});

test("a person of the show can be dressed and returned to the show's look, and the pack's look is never written", () => {
  const store = loaded();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }, { id: "richard", name: "Richard", role: "architect" }]);
  const look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: ["headset"] };
  const packBefore = JSON.stringify(showPack.looks.richard);

  store.ingest(event("persona.look_set", { persona_id: "richard", look }));
  assert.deepEqual(store.personaOf("richard")?.look, look);
  store.ingest(event("persona.look_set", { persona_id: "erlich", look }));
  assert.deepEqual(store.personaOf("erlich")?.look, look, "the host can be dressed too");
  store.ingest(event("persona.look_set", { persona_id: "richard", look: null }));

  assert.equal("look" in store.personaOf("richard")!, false, "the override is removed, not replaced by a copy of the pack's look");
  assert.equal(JSON.stringify(showPack.looks.richard), packBefore);
  assert.deepEqual(store.personaOf("erlich")?.look, look);
});

test("someone sent home keeps the look the owner gave them in the hire list, a look set while they are away follows, and being hired back by event keeps it", () => {
  const store = loaded();
  const look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: [] };
  const other = { ...look, style: "bun" };
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }, { id: "dinesh", name: "Dinesh", role: "builder", look }]);

  store.ingest(event("persona.dismissed", { persona_id: "dinesh" }));
  assert.deepEqual(store.hirable.find((entry) => entry.id === "dinesh")?.look, look, "sent home with the look");
  store.ingest(event("persona.look_set", { persona_id: "dinesh", look: other }));
  assert.deepEqual(store.hirable.find((entry) => entry.id === "dinesh")?.look, other, "dressed while away");
  store.ingest(event("persona.rehired", { persona_id: "dinesh", name: "Dinesh", role: "builder", custom: false }));

  assert.deepEqual(store.personaOf("dinesh")?.look, other, "back on the floor in the look they left in");
  assert.equal(store.hirable.some((entry) => entry.id === "dinesh"), false);
  store.ingest(event("persona.dismissed", { persona_id: "dinesh" }));
  store.ingest(event("persona.look_set", { persona_id: "dinesh", look: null }));
  assert.equal("look" in store.hirable.find((entry) => entry.id === "dinesh")!, false, "the override cleared while away");
});

test("the persona of a run is read from the desk, and learned from run.started before the desk has it", () => {
  const store = loaded([], [], true);

  assert.equal(store.personaOfRun("r1"), "erlich");
  assert.equal(store.personaOfRun("r2"), "");
  store.ingest(event("run.started", { run_id: "r2", persona_id: "jared", workspace: "w", model: "m", confined: true }));
  assert.equal(store.personaOfRun("r2"), "jared");
});

test("a reload of the store is told apart from an ordinary change, so a page can read again what it missed", () => {
  const store = loaded();
  const before = store.epoch;

  store.setConnection("live");
  assert.equal(store.epoch, before);
  store.load(desk(false), null);
  assert.equal(store.epoch, before + 1);
});

test("a firstrun.closed event, from another window, reads the desk again so this window learns that setup ended", async () => {
  const store = loaded();
  await pause(300);
  fetches.length = 0;

  store.ingest(event("firstrun.closed", { state: "skipped" }));
  await new Promise((resolve) => setTimeout(resolve, 250));

  assert.ok(fetches.some((url) => url.endsWith("/snapshot/desk")));
});

test("the setup facts say nothing is loaded until the desk, the board and the goals are all in", () => {
  const empty = new Store();
  assert.equal(empty.setupFacts.loaded, false);
  assert.equal(empty.setupFacts.state, "open");

  const deskOnly = new Store();
  deskOnly.load(desk(false), null);
  assert.equal(deskOnly.setupFacts.loaded, false, "the board and the goals are not in yet");

  const store = loaded();
  assert.equal(store.setupFacts.loaded, true);
  assert.deepEqual(store.setupFacts.projects.map((p) => p.name), ["Demo"]);
  store.setFirstRun("skipped");
  assert.equal(store.setupFacts.state, "skipped");
});

const roomEvent = (type: string, data: object, seq = 1) => event(type, data, seq);

test("a room event reloads the rooms once, tells the room page about its room only, and never reaches a run's feed", async () => {
  const store = loaded();
  const heard: string[] = [];
  store.onRoomEvent((roomId) => heard.push(roomId));
  roomsAnswer = [room("r1", { state: "decided" })];

  store.ingest(roomEvent("room.said", { room_id: "r1", turn: 1, part: "statement", persona_id: "dinesh", run_id: "run-7", round: 1, stance: "propose", text: "t", rationale: "", refs: [] }));
  store.ingest(roomEvent("room.decided", { room_id: "r1", decision: "d", rationale: "", by: "engine", replaces: "" }, 2));
  await new Promise((resolve) => setTimeout(resolve, 200));

  assert.deepEqual(heard, ["r1", "r1"]);
  assert.deepEqual([...new Set(fetches)].sort(), ["/api/v1/snapshot/board", "/api/v1/snapshot/rooms"], "a decision moves its task's need, so the board is read too, and the run id inside the event reloads no desk");
  assert.equal(fetches.filter((path) => path.endsWith("/snapshot/rooms")).length, 1, "two events, one reload of the rooms");
  assert.deepEqual(store.rooms?.map((r) => r.state), ["decided"]);
  assert.equal(store.roomById("r1")?.state, "decided");
});

const stuckTask = (needs: boolean) => task("t1", { goal_id: "g1", persona_id: "dinesh", state: "changes_requested", attempts: 2, waiting: needs ? "needs you: Gilfoyle objected." : "in a war room: Tests", waiting_needs_you: needs });
const taskRoom = (state: Room["state"]) => room("tr1", { state, kind: "review_pingpong", task_id: "t1", goal_id: "g1", attempt: 2, topic: "Tests" });

test("an escalated task room raises its task's need at once: the event reloads the board, which is where the engine says the task needs you", async () => {
  const store = loaded([stuckTask(false)]);
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }, { id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.rooms = [taskRoom("open")];
  assert.equal(store.waitingCount, 0);
  roomsAnswer = [taskRoom("escalated")];
  boardAnswer = [stuckTask(true)];

  store.ingest(roomEvent("room.escalated", { room_id: "tr1", reason: "Gilfoyle objected." }));
  await new Promise((resolve) => setTimeout(resolve, 250));

  assert.ok(fetches.includes("/api/v1/snapshot/board"));
  assert.deepEqual(store.tasksWaiting.map((t) => t.id), ["t1"]);
  assert.equal(store.waitingCount, 1, "counted once, through the task");
  const view = floorOf({
    roster: store.roster, runs: store.runs, tasks: store.tasks, goals: store.goals ?? [], cards: store.openCards, tasksWaiting: store.tasksWaiting, goalsWaiting: store.goalsWaiting, suggestionsWaiting: store.suggestionsWaiting, notesWaiting: store.notesWaiting,
    rooms: store.rooms ?? [], lane: null, pack: showPack, now: 0, done: [],
  });
  assert.equal(view.waiting, 1);
  assert.deepEqual(view.desks.find((desk) => desk.personaId === "dinesh")?.needs.map((need) => need.key), ["task:t1"]);
});

test("a decision on an escalated task room clears its task's need, with the persona busy or not", async () => {
  const store = loaded([stuckTask(true)]);
  store.rooms = [taskRoom("escalated")];
  assert.equal(store.waitingCount, 1);
  roomsAnswer = [taskRoom("decided")];
  boardAnswer = [{ ...stuckTask(false), waiting: "waiting for Dinesh, who was in the war room" }];

  store.ingest(roomEvent("room.decided", { room_id: "tr1", decision: "d", rationale: "", by: "owner", replaces: "" }));
  await new Promise((resolve) => setTimeout(resolve, 250));

  assert.equal(store.waitingCount, 0);
  assert.deepEqual(store.tasksWaiting, []);
});

test("the desk and the rooms of a run that starts land in one change, so a party never reads Working for a round trip before In a war room", async () => {
  const store = loaded();
  store.rooms = [room("r1", { state: "open" })];
  roomsAnswer = [room("r1", { state: "open", turn_run_id: "run-1" })];
  let changes = 0;
  store.subscribe(() => (changes += 1));

  store.ingest(event("run.started", { run_id: "run-1", persona_id: "dinesh", workspace: "w", model: "m", confined: true }));
  const afterIngest = changes;
  await new Promise((resolve) => setTimeout(resolve, 250));

  assert.equal(store.rooms?.[0].turn_run_id, "run-1");
  assert.equal(changes - afterIngest, 1, "one change for the desk and the rooms together");
  assert.equal(fetches.filter((path) => path.endsWith("/snapshot/desk")).length, 1);
  assert.equal(fetches.filter((path) => path.endsWith("/snapshot/rooms")).length, 1);
});

test("an escalated owner room is counted by the store once, and a room of a task is not", () => {
  const store = loaded([task("t1", { waiting_needs_you: true, waiting: "needs you: x" })]);
  store.rooms = [room("a", { state: "escalated" }), room("b", { state: "escalated", task_id: "t1", kind: "review_pingpong" }), room("c", { state: "open" })];

  assert.deepEqual(store.roomsWaiting.map((r) => r.id), ["a"]);
  assert.equal(store.waitingCount, 2);
});

test("a run that starts or ends reloads the rooms while one is live, and not otherwise", async () => {
  const store = loaded();
  store.rooms = [room("r1", { state: "decided" })];

  store.ingest(event("run.started", { run_id: "run-1", persona_id: "dinesh", workspace: "w", model: "m", confined: true }));
  await new Promise((resolve) => setTimeout(resolve, 200));
  assert.ok(!fetches.includes("/api/v1/snapshot/rooms"));

  store.rooms = [room("r1", { state: "open" })];
  store.ingest(event("run.ended", { run_id: "run-1", outcome: "ok", exit_code: 0, swept: 0 }, 2));
  await new Promise((resolve) => setTimeout(resolve, 200));
  assert.ok(fetches.includes("/api/v1/snapshot/rooms"));
});

test("a title and desk props set by event are kept on the persona, cleared by null and by the empty list, and ignored for someone unknown", () => {
  const store = loaded();
  store.setPersonas([{ id: "richard", name: "Richard", role: "architect" }]);
  let changes = 0;
  store.subscribe(() => void changes++);

  store.ingest(event("persona.title_set", { persona_id: "richard", title: "Chief of Vibes" }));
  store.ingest(event("persona.props_set", { persona_id: "richard", props: ["mug", "plant"] }));
  assert.equal(store.personaOf("richard")?.title, "Chief of Vibes");
  assert.deepEqual(store.personaOf("richard")?.props, ["mug", "plant"]);
  assert.equal(store.titleOf("richard"), "Chief of Vibes");
  assert.equal(changes, 2, "open pages are told");
  store.ingest(event("persona.title_set", { persona_id: "ghost", title: "Boo" }));
  assert.equal(store.personaOf("ghost"), undefined);
  store.ingest(event("persona.title_set", { persona_id: "richard", title: null }));
  store.ingest(event("persona.props_set", { persona_id: "richard", props: [] }));

  assert.equal("title" in store.personaOf("richard")!, false);
  assert.equal("props" in store.personaOf("richard")!, false);
  assert.equal(store.titleOf("richard"), "");
  assert.equal(store.titleOf("ghost"), "");
});

test("someone sent home keeps their title and props in the hire list, one set while they are away follows, and being hired back by event keeps them", () => {
  const store = loaded();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }, { id: "dinesh", name: "Dinesh", role: "builder", title: "Chief of Vibes", props: ["lamp"] }]);

  store.ingest(event("persona.dismissed", { persona_id: "dinesh" }));
  const away = () => store.hirable.find((entry) => entry.id === "dinesh")!;
  assert.equal(away().title, "Chief of Vibes", "sent home with the title");
  assert.deepEqual(away().props, ["lamp"]);
  assert.equal(store.titleOf("dinesh"), "Chief of Vibes", "the header of their page still says it");
  store.ingest(event("persona.title_set", { persona_id: "dinesh", title: "Night Watch" }));
  store.ingest(event("persona.props_set", { persona_id: "dinesh", props: ["frame", "books"] }));
  assert.equal(away().title, "Night Watch");
  assert.deepEqual(away().props, ["frame", "books"]);
  store.ingest(event("persona.rehired", { persona_id: "dinesh", name: "Dinesh", role: "builder", custom: false }));

  assert.equal(store.personaOf("dinesh")?.title, "Night Watch", "back on the floor with it");
  assert.deepEqual(store.personaOf("dinesh")?.props, ["frame", "books"]);
  store.ingest(event("persona.dismissed", { persona_id: "dinesh" }));
  store.ingest(event("persona.title_set", { persona_id: "dinesh", title: null }));
  store.ingest(event("persona.props_set", { persona_id: "dinesh", props: [] }));
  assert.equal("title" in away(), false, "cleared while away");
  assert.equal("props" in away(), false);
});

test("the wire shapes of the two events are checked: a title is text or null and props are a list of text", () => {
  assert.ok(decodeEvent({ seq: 1, type: "persona.title_set", v: 1, at, data: { persona_id: "richard", title: null } }));
  assert.throws(() => decodeEvent({ seq: 1, type: "persona.title_set", v: 1, at, data: { persona_id: "richard", title: 4 } }), /title/);
  assert.ok(decodeEvent({ seq: 1, type: "persona.props_set", v: 1, at, data: { persona_id: "richard", props: [] } }));
  assert.throws(() => decodeEvent({ seq: 1, type: "persona.props_set", v: 1, at, data: { persona_id: "richard", props: "mug" } }), /props/);
  assert.throws(() => decodeEvent({ seq: 1, type: "persona.props_set", v: 1, at, data: { persona_id: "richard", props: [1] } }), /props/);
});

test("a project's root changing reads the board again, the way every project event does", async () => {
  const store = loaded();
  fetches.length = 0;
  store.ingest(event("project.root_changed", { project_id: "p", root: "repo", branch: "main" }));
  await pause(250);
  assert.ok(fetches.some((path) => path.endsWith("/snapshot/board")));
});

test("projects are kept in alphabetical order, whether the board is loaded or refreshed", async () => {
  const names = (store: Store) => store.board?.projects.map((project) => project.name);
  const root = rootAt("/r", "main");
  const projects = ["solaz", "properfee", "_ops", "Centinela", "portfolio"].map((name) => projectAt(name, name, root));
  const store = new Store();
  store.load(desk(false), null, { board: { as_of_seq: 1, projects, tasks: [] }, usage: {} as never, goals: [] });
  assert.deepEqual(names(store), ["_ops", "Centinela", "portfolio", "properfee", "solaz"]);

  const waiting = slowFetch();
  const refreshed = store.refreshBoard();
  waiting[0].resolve({ as_of_seq: 2, projects: [projectAt("b", "beta", root), projectAt("a", "Alpha", root)], tasks: [] });
  await refreshed;
  assert.deepEqual(names(store), ["Alpha", "beta"]);
});

const askWire = JSON.parse(readFileSync(new URL("./testdata/asks_wire.json", import.meta.url), "utf8")) as { open: Record<string, unknown>[] };
const noon = Date.parse("2026-12-21T12:00:00Z");
const hourLater = "2026-12-21T13:00:00Z";

function needy(): { store: Store; clock: { now: number } } {
  const clock = { now: noon };
  const ask = parseAsk(askWire.open[0]);
  assert.ok(ask);
  const store = new Store();
  opened.push(store);
  store.now = () => clock.now;
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }]);
  store.load(
    { ...desk(false), runs: [runOf("r1", "erlich", { approvals: [approval("a1")] })] },
    null,
    {
      board: { ...board([taskOf("t1", { attention: "blocked" })]), hires: [{ role: "qa", reason: "x", tasks: [{ id: "t1", title: "Task t1" }], candidates: [] }] },
      usage: {} as never,
      goals: [goalOf("g1", { state: "ready_to_ship" })],
    },
  );
  store.asks = { asOfSeq: 1, open: [ask], recent: [] };
  return { store, clock };
}

const snoozed = (key: string, until = hourLater) => event("need.snoozed", { key, until });

test("every kind of need the owner can snooze is counted before, and one fewer once it is snoozed", () => {
  const keys = ["approval:a1", `ask:${parseAsk(askWire.open[0])?.id}`, "goal:g1:ship", "task:t1", "hire:qa"];
  const { store } = needy();
  assert.equal(store.attentionCount, 5);

  for (const key of keys) {
    const { store } = needy();
    store.ingest(snoozed(key));
    assert.equal(store.attentionCount, 4, key);
    assert.equal(store.isSnoozed(key), true, key);
  }
  const { store: all } = needy();
  for (const key of keys) all.ingest(snoozed(key));
  assert.deepEqual([all.openCards, all.asksWaiting, all.goalsWaiting, all.tasksWaiting, all.hiresWaiting].map((list) => list.length), [0, 0, 0, 0, 0]);
  assert.equal(all.waitingCount, 0);
});

test("a need.woken event brings the need back", () => {
  const { store } = needy();
  store.ingest(snoozed("approval:a1"));
  assert.equal(store.openCards.length, 0);

  store.ingest(event("need.woken", { key: "approval:a1" }, 2));

  assert.deepEqual(store.openCards.map(({ approval: card }) => card.id), ["a1"]);
  assert.equal(store.attentionCount, 5);
});

test("a snoozed need returns by itself when the clock passes its time, and the page is told", async () => {
  const { store, clock } = needy();
  let changes = 0;
  store.subscribe(() => (changes += 1));
  store.ingest(event("need.snoozed", { key: "task:t1", until: new Date(noon + 40).toISOString() }));
  assert.equal(store.tasksWaiting.length, 0);
  const before = changes;

  clock.now = noon + 80;
  await pause(120);

  assert.ok(changes > before, "the timer asked the page to draw again");
  assert.deepEqual(store.tasksWaiting.map((t) => t.id), ["t1"]);
});

test("each snooze wakes at its own time, with no other event in between", async () => {
  const { store, clock } = needy();
  store.ingest(event("need.snoozed", { key: "task:t1", until: new Date(noon + 40).toISOString() }));
  store.ingest(event("need.snoozed", { key: "hire:qa", until: new Date(noon + 120).toISOString() }, 2));
  let changes = 0;
  store.subscribe(() => (changes += 1));
  assert.equal(store.attentionCount, 3);

  clock.now = noon + 80;
  await pause(70);
  assert.ok(changes > 0, "the first wake asked the page to draw again");
  assert.deepEqual(store.tasksWaiting.map((t) => t.id), ["t1"]);
  assert.equal(store.hiresWaiting.length, 0);
  const afterFirst = changes;

  clock.now = noon + 160;
  await pause(90);
  assert.ok(changes > afterFirst, "the second wake asked the page to draw again");
  assert.deepEqual(store.hiresWaiting.map((h) => h.role), ["qa"]);
});

test("a snooze more than 25 days away does not fire at once", async () => {
  const { store } = needy();
  let changes = 0;
  store.subscribe(() => (changes += 1));

  store.ingest(event("need.snoozed", { key: "task:t1", until: new Date(noon + 30 * 24 * 3_600_000).toISOString() }));
  const afterEvent = changes;
  await pause(50);

  assert.equal(changes, afterEvent);
  assert.equal(store.tasksWaiting.length, 0);
});

test("stopping the snooze timer cancels the wake", async () => {
  const { store, clock } = needy();
  store.ingest(event("need.snoozed", { key: "task:t1", until: new Date(noon + 40).toISOString() }));
  let changes = 0;
  store.subscribe(() => (changes += 1));

  store.stopSnoozeTimer();
  clock.now = noon + 80;
  await pause(120);

  assert.equal(changes, 0);
});

test("the snoozed list holds the needs that are still there, with their wake time, and drops one whose need ended", () => {
  const { store } = needy();
  store.ingest(snoozed("approval:a1"));
  store.ingest(snoozed("hire:qa", "2026-12-21T16:00:00Z"));
  store.ingest(snoozed("task:gone"));

  assert.deepEqual(store.snoozedNeeds.map(({ need, until }) => [need.key, until]), [["approval:a1", hourLater], ["hire:qa", "2026-12-21T16:00:00Z"]]);

  store.load({ ...desk(false), runs: [] }, null, { board: { ...board([taskOf("t1", { attention: "blocked" })]), hires: [] }, usage: {} as never, goals: [] });
  assert.deepEqual(store.snoozedNeeds, []);
});

test("an expired snooze is not listed", () => {
  const { store, clock } = needy();
  store.ingest(snoozed("approval:a1"));

  clock.now = Date.parse(hourLater);

  assert.deepEqual(store.snoozedNeeds, []);
  assert.equal(store.openCards.length, 1);
});

test("a task whose war room needs the owner is snoozed under the room, not under the task", () => {
  const { store } = needy();
  const waiting = taskOf("t2", { state: "changes_requested", attempts: 2, waiting: "needs you", waiting_needs_you: true });
  store.board = { ...board([waiting]), hires: [] };
  store.rooms = [room("rm1", { state: "escalated", task_id: "t2", attempt: 2 })];
  assert.deepEqual(store.tasksWaiting.map((t) => t.id), ["t2"]);

  store.ingest(snoozed("task:t2"));
  assert.deepEqual(store.tasksWaiting.map((t) => t.id), ["t2"], "the task key does not hide a task that needs its room");

  store.ingest(snoozed("room:rm1"));
  assert.deepEqual(store.tasksWaiting, []);
  assert.deepEqual(store.snoozedNeeds.map(({ need }) => need.key), ["room:rm1"]);
});

test("a confirmation snoozed with its card keeps the card hidden", () => {
  const { store } = needy();
  store.confirmations = { asOfSeq: 1, open: [{ id: "c1", approvalId: "a1", personaId: "erlich", command: "", text: "Push main.", state: "open" } as never], recent: [] };
  const shown = () => unconfirmedCards(store.openCards, store.openConfirmations).length;
  assert.equal(shown(), 0, "the confirmation stands for the card");

  store.ingest(snoozed("confirmation:c1"));

  assert.equal(store.openConfirmations.length, 0);
  assert.equal(shown(), 0);
  assert.deepEqual(store.snoozedNeeds.map(({ need }) => need.key), ["confirmation:c1"]);
});

const confirming = (store: Store, ...open: Parameters<typeof confirmationWire>[0][]) => {
  store.confirmations = parseConfirmationList({ as_of_seq: 3, open: open.map((extra) => confirmationWire(extra)), recent: [] });
};

test("a push confirmation goes with its goal's ship need, counts one fewer, comes back on waking, and the goal is listed once", () => {
  const { store } = needy();
  confirming(store, { id: "c2", command: "goal.ship", goal_id: "g1" });
  const before = store.attentionCount;
  assert.deepEqual(store.openConfirmations.map((c) => c.id), ["c2"]);

  store.ingest(snoozed("goal:g1:ship"));

  assert.deepEqual(store.openConfirmations, []);
  assert.equal(store.attentionCount, before - 2, "the goal and its push");
  assert.deepEqual(store.snoozedNeeds.map(({ need }) => need.key), ["goal:g1:ship"]);

  store.ingest(event("need.woken", { key: "goal:g1:ship" }, 3));
  assert.deepEqual(store.openConfirmations.map((c) => c.id), ["c2"]);
  assert.equal(store.attentionCount, before);
});

test("a task approval confirmation goes with its task, or with the room that stands for the task", () => {
  const { store } = needy();
  confirming(store, { id: "c3", command: "task.approve", task_id: "t1" });
  assert.deepEqual(store.openConfirmations.map((c) => c.id), ["c3"]);

  store.ingest(snoozed("task:t1"));
  assert.deepEqual(store.openConfirmations, []);
  store.ingest(event("need.woken", { key: "task:t1" }, 3));
  assert.deepEqual(store.openConfirmations.map((c) => c.id), ["c3"]);

  const waiting = taskOf("t2", { state: "changes_requested", attempts: 2, waiting: "needs you", waiting_needs_you: true });
  store.board = { ...board([waiting]), hires: [] };
  store.rooms = [room("rm1", { state: "escalated", task_id: "t2", attempt: 2 })];
  confirming(store, { id: "c4", command: "task.approve", task_id: "t2" });
  store.ingest(snoozed("task:t2", hourLater));
  assert.deepEqual(store.openConfirmations.map((c) => c.id), ["c4"], "the task key does not hide what its room stands for");
  store.ingest(snoozed("room:rm1"));
  assert.deepEqual(store.openConfirmations, []);
});

test("a confirmation that stands alone is hidden only by its own key, whatever goal or task it names", () => {
  const { store } = needy();
  confirming(store, { id: "c5", command: "goal.ship", goal_id: "g1", approval_id: "a1", persona_id: "erlich" });

  store.ingest(snoozed("goal:g1:ship"));
  assert.deepEqual(store.openConfirmations.map((c) => c.id), ["c5"]);
  store.ingest(snoozed("confirmation:c5", hourLater));
  assert.deepEqual(store.openConfirmations, []);
});

test("a snapshot of the snoozes replaces the held ones, but an event newer than the snapshot wins", async () => {
  const { store } = needy();
  store.ingest(snoozed("approval:a1"));
  let answer: { as_of_seq: number; snoozes: { key: string; until: string }[] } = { as_of_seq: 10, snoozes: [{ key: "hire:qa", until: hourLater }] };
  globalThis.fetch = (async () => new Response(JSON.stringify(answer), { status: 200, headers: { "Content-Type": "application/json" } })) as typeof fetch;

  await store.refreshSnoozes();
  assert.deepEqual([...store.snoozes.keys()], ["hire:qa"]);

  store.ingest(event("need.snoozed", { key: "task:t1", until: hourLater }, 12));
  answer = { as_of_seq: 11, snoozes: [{ key: "hire:qa", until: hourLater }] };
  await store.refreshSnoozes();
  assert.deepEqual([...store.snoozes.keys()].sort(), ["hire:qa", "task:t1"]);
});

test("a snoozed need whose words are blank is listed under the notification's sentence", () => {
  const { store } = needy();
  confirming(store, { id: "c9", command: "git.push", text: "", persona_id: "erlich" });

  store.ingest(snoozed("confirmation:c9"));

  const [entry] = store.snoozedNeeds.filter(({ need }) => need.key === "confirmation:c9");
  assert.equal(entry.label, entry.need.detail);
  assert.notEqual(entry.label, "");
});

const suggested = (id: string, brief: string, seq: number) => event("persona.goal_suggested", { persona_id: "erlich", suggestion_id: id, brief, from: "dinesh", project_id: "p" }, seq);
const resolved = (id: string, seq: number) => event("persona.suggestion_resolved", { persona_id: "erlich", suggestion_id: id, outcome: "dismissed", goal_id: "" }, seq);
const waitingSuggestions = (store: Store) => store.suggestionsWaiting.map(({ personaId, suggestion }) => `${personaId}:${suggestion.id}`);

test("a suggested goal waits from its event until it is resolved, once however often the event arrives", () => {
  const { store } = needy();
  const before = store.waitingCount;

  store.ingest(suggested("s1", "Add a logo", 2));
  store.ingest(suggested("s2", "Write the post", 3));
  store.ingest(suggested("s2", "Write the post", 4));

  assert.deepEqual(waitingSuggestions(store), ["erlich:s1", "erlich:s2"]);
  assert.deepEqual(store.suggestionsWaiting[0].suggestion, { id: "s1", brief: "Add a logo", at, from: "dinesh", project_id: "p" });
  assert.equal(store.waitingCount, before + 2);

  store.ingest(resolved("s1", 5));

  assert.deepEqual(waitingSuggestions(store), ["erlich:s2"]);
  store.ingest(resolved("s2", 6));
  store.ingest(resolved("s2", 7));
  assert.equal("suggestions" in store.personaOf("erlich")!, false);
  assert.equal(store.waitingCount, before);
});

test("a pending note waits and a decided one does not, and a snoozed note or suggestion leaves the list and the count", () => {
  const { store } = needy();
  const before = store.waitingCount;
  const note = { id: "n1", persona_id: "erlich", run_id: "r1", title: "Deploys on Friday", text: "x", state: "pending" as const, proposed_at: at, decided_at: null, record_id: "", reason: "" };
  store.proposals = [note, { ...note, id: "n2", state: "accepted" }];
  store.ingest(suggested("s1", "Add a logo", 2));

  assert.deepEqual(store.notesWaiting.map(({ id }) => id), ["n1"]);
  assert.equal(store.waitingCount, before + 2);

  store.ingest(snoozed("note:n1"));
  store.ingest(snoozed("suggestion:s1"));

  assert.deepEqual(store.notesWaiting, []);
  assert.deepEqual(store.suggestionsWaiting, []);
  assert.equal(store.waitingCount, before);
  assert.deepEqual(store.snoozedNeeds.map(({ need, label }) => [need.key, label]).sort(), [["note:n1", "Deploys on Friday"], ["suggestion:s1", "Add a logo"]]);
});

test("a persona's Chrome choice, or the one for everyone, marks open settings stale", () => {
  const store = new Store();
  let heard = 0;
  store.subscribe(() => void heard++);
  const before = store.editRevision;
  const at = "2026-12-03T10:00:00Z";

  store.ingest({ seq: 1, type: "persona.chrome_set", v: 1, at, data: { persona_id: "dinesh", chrome: "on" } } as never);
  assert.equal(store.editRevision, before + 1);
  store.ingest({ seq: 2, type: "settings.changed", v: 1, at, data: { key: "chrome", from: "off", to: "on" } } as never);
  assert.equal(store.editRevision, before + 2);
  assert.equal(heard, 2);
  store.ingest({ seq: 3, type: "settings.changed", v: 1, at, data: { key: "max_live", from: null, to: "2" } } as never);
  assert.equal(store.editRevision, before + 2);
});

test("two weather requests in flight leave one timer", async () => {
  const pending = new Set<number>();
  let ids = 0;
  const real = { window: (globalThis as { window?: unknown }).window, fetch: globalThis.fetch };
  Object.assign(globalThis, { window: { setTimeout: () => (pending.add(++ids), ids), clearTimeout: (id: number) => void pending.delete(id) } });
  globalThis.fetch = (async () => new Response(JSON.stringify({ set: true, place: "Testville", outside: null }), { status: 200, headers: { "Content-Type": "application/json" } })) as typeof fetch;
  try {
    const store = new Store();
    store.capabilities = ["snapshot.weather"];
    store.followWeather();
    await store.refreshWeather();
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(pending.size, 1);
  } finally {
    Object.assign(globalThis, { window: real.window });
    globalThis.fetch = real.fetch;
  }
});
