import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Board, Desk, Goal, NoteProposals, Persona, Room } from "./api.ts";
import { parseAskList } from "./askmodel.ts";
import { parseConfirmationList } from "./confirmmodel.ts";
import { confirmationNeedKey, inQuiet, minutesOfDay, needKeyOf, needKinds, needsOf, Notifier, noticeOf, parseQuiet, taskNeedKey, type Need, type NeedKind } from "./notifymodel.ts";
import { parse } from "./router.ts";
import { Store } from "./store.ts";

type ScenarioNeed = { key: string; kind: NeedKind; detail: string; href: string };
type Scenario = {
  name: string;
  disabled: NeedKind[];
  quiet: string;
  steps: { at: string; needs: ScenarioNeed[]; expect: { title: string; body: string; href: string; keys: string[] } | null; disabled?: NeedKind[]; quiet?: string }[];
};

const scenarios = (JSON.parse(readFileSync(new URL("../../domain/testdata/notify_scenarios.json", import.meta.url), "utf8")) as { scenarios: Scenario[] }).scenarios;

const localTime = (text: string): { at: number; minutes: number } => {
  const [date, time] = text.split("T");
  const [year, month, day] = date.split("-").map(Number);
  const [hour, minute, second] = time.split(":").map(Number);
  const when = new Date(year, month - 1, day, hour, minute, second);
  return { at: when.getTime(), minutes: minutesOfDay(when) };
};

for (const scenario of scenarios) {
  test(`shared scenario: ${scenario.name}`, () => {
    let { disabled, quiet } = scenario;
    const notifier = new Notifier();
    scenario.steps.forEach((step, index) => {
      disabled = step.disabled ?? disabled;
      quiet = step.quiet ?? quiet;
      const { at, minutes } = localTime(step.at);
      const got = notifier.step(at, minutes, step.needs as Need[], { disabled, quiet });
      assert.deepEqual(got, step.expect, `step ${index} at ${step.at}`);
    });
  });
}

type Shown = { title: string; body: string; href: string };
type WireCase = { name: string; desk: unknown; board: unknown; goals: { goals: unknown[] }; rooms: { rooms: unknown[] }; roster: { personas: unknown[] }; asks: unknown; confirmations: unknown; proposals?: NoteProposals; needs: string[]; notices: Record<string, Shown>; summary?: Shown };

const wireFile = JSON.parse(readFileSync(new URL("../../domain/testdata/needs_wire.json", import.meta.url), "utf8")) as { secret: string; cases: WireCase[] };
const wire = wireFile.cases;

for (const wireCase of wire) {
  test(`the needs the Inbox lists, and the words they carry, are those of the shared fixture: ${wireCase.name}`, () => {
    const store = new Store();
    load(store, wireCase);
    const needs = needsOf(store);
    assert.deepEqual(needs.map((need) => need.key).sort(), [...wireCase.needs].sort());
    for (const need of needs) {
      const notice = noticeOf([need]);
      assert.deepEqual(notice, wireCase.notices[need.key], need.key);
      assert.ok(!(notice.title + notice.body + notice.href).includes("SECRET"), need.key);
    }
    if (wireCase.summary !== undefined) assert.deepEqual(noticeOf(needs), wireCase.summary);
  });
}

for (const wireCase of wire) {
  test(`what the page counts as waiting is what notifies: ${wireCase.name}`, () => {
    const store = new Store();
    load(store, wireCase);
    assert.equal(store.waitingCount, needsOf(store).filter((need) => need.kind !== "lane").length);
  });
}

test("the fixture really carries a secret in the fields a notice must never show", () => {
  assert.match(wireFile.secret, /^SECRET/);
  const first = wire[0] as unknown as { desk: { runs: { approvals: { input: string }[] }[] }; board: { tasks: { title: string; waiting: string }[]; hires: { reason: string }[] }; goals: { goals: { brief: string; problem: string }[] }; rooms: { rooms: { topic: string; ending: string }[] }; asks: { open: { why: string; place: string; body: { questions: { question: string }[]; plan: string } }[] } };
  const [blocking, plan] = first.asks.open;
  const carried = [first.desk.runs[0].approvals[0].input, first.board.tasks[0].title, first.board.tasks[0].waiting, first.board.hires[0].reason, first.goals.goals[0].brief, first.goals.goals[5].problem, first.rooms.rooms[0].topic, first.rooms.rooms[0].ending, blocking.why, blocking.place, blocking.body.questions[0].question, plan.body.plan];
  for (const text of carried) assert.ok(text.startsWith(wireFile.secret), text);
});

test("every kind of need has a title and a count word and is a kind the engine knows", () => {
  const kinds = readFileSync(new URL("../../domain/needs.go", import.meta.url), "utf8");
  for (const kind of needKinds) assert.match(kinds, new RegExp(`"${kind}"`), kind);
  assert.equal(needKinds.length, [...kinds.matchAll(/NeedKind = "/g)].length);
});

test("suggestions and notes are listed after the holds, as the engine lists them", () => {
  const store = new Store();
  load(store, wire[0]);
  store.setPersonas([...store.roster, { id: "host", name: "Host", role: "host", suggestions: [{ id: "s1", brief: "b", at: null }] }]);
  assert.equal(needsOf(store).at(-1)!.key, "suggestion:s1");
});

test("a notice is one short line with a title", () => {
  const store = new Store();
  load(store, wire[0]);
  for (const need of needsOf(store)) {
    const notice = noticeOf([need]);
    assert.ok(notice.title.length > 0 && notice.body.length < 80, need.key);
    assert.ok(!/\n/.test(notice.title + notice.body));
    assert.ok(notice.href.startsWith("#/"));
  }
});

test("quiet hours are HH:MM-HH:MM with two different valid times, and a window may cross midnight", () => {
  assert.deepEqual(parseQuiet("22:00-07:00"), { from: 1320, to: 420 });
  for (const bad of ["", "22:00", "22:00-22:00", "24:00-07:00", "22:60-07:00", "7:00-08:00", "+2:00-07:00"]) assert.equal(parseQuiet(bad), null, bad);
  assert.equal(inQuiet("22:00-07:00", 23 * 60), true);
  assert.equal(inQuiet("22:00-07:00", 6 * 60 + 59), true);
  assert.equal(inQuiet("22:00-07:00", 7 * 60), false);
  assert.equal(inQuiet("13:00-14:00", 13 * 60 + 30), true);
  assert.equal(inQuiet("", 0), false);
});

test("every link a need carries opens the page that holds it, the one the Inbox row links to", () => {
  const store = new Store();
  load(store, wire[0]);
  const expected: Record<string, (id: string) => unknown> = {
    approval: () => ({ name: "inbox" }),
    confirmation: () => ({ name: "inbox" }),
    ask: (id) => ({ name: "question", id }),
    goal: (id) => ({ name: "goal", id }),
    task: (id) => ({ name: "task", id }),
    room: (id) => ({ name: "room", id }),
    hire: () => ({ name: "inbox" }),
    persona: () => ({ name: "inbox" }),
    runtime: () => ({ name: "settings" }),
    lane: (id) => ({ name: id === "usage_limit" ? "usage" : "settings" }),
  };
  const needs = needsOf(store);
  assert.ok(needs.length > 10);
  for (const need of needs) {
    const [prefix, id] = need.key.split(":");
    assert.deepEqual(parse(need.href), expected[prefix](id), need.key);
  }
});

test("a link to something with an odd id decodes back to that id", () => {
  const odd = "id with space/and slash+plus:é";
  const store = new Store();
  const wireCase = wire[2];
  store.load(wireCase.desk as Desk, null, { board: { projects: [], tasks: [{ id: odd, attention: "blocked", state: "active", goal_id: "", waiting_needs_you: false, attempts: 0 }], hires: [] } as unknown as Board, usage: {} as never, goals: [], rooms: { as_of_seq: 0, rooms: [] } });
  const [need] = needsOf(store);
  assert.deepEqual(parse(need.href), { name: "task", id: odd });
});

function load(store: Store, fixture: WireCase) {
  store.setPersonas(fixture.roster.personas as Persona[]);
  store.load(fixture.desk as Desk, null, { board: { projects: [], ...(fixture.board as object) } as Board, usage: {} as never, goals: fixture.goals.goals as Goal[], rooms: { as_of_seq: 0, rooms: fixture.rooms.rooms as Room[] } });
  store.asks = parseAskList(fixture.asks);
  store.confirmations = parseConfirmationList(fixture.confirmations);
  store.proposals = fixture.proposals?.proposals ?? null;
}

test("the key of each kind of need is the engine's, built in one place for the notifier, the store and the views", () => {
  assert.equal(needKeyOf.approval("a1"), "approval:a1");
  assert.equal(needKeyOf.confirmation("c1"), "confirmation:c1");
  assert.equal(needKeyOf.ask("q1"), "ask:q1");
  assert.equal(needKeyOf.goal("g1", "ship"), "goal:g1:ship");
  assert.equal(needKeyOf.task("t1"), "task:t1");
  assert.equal(needKeyOf.room("rm1"), "room:rm1");
  assert.equal(needKeyOf.hire("qa"), "hire:qa");
  assert.equal(needKeyOf.suggestion("s1"), "suggestion:s1");
  assert.equal(needKeyOf.note("n1"), "note:n1");
});

test("every key needsOf yields for the Inbox's own kinds is one needKeyOf builds", () => {
  const store = new Store();
  load(store, wire[0]);
  const built = new Set<string>();
  for (const { approval } of store.openCards) built.add(needKeyOf.approval(approval.id));
  for (const confirmation of store.openConfirmations) built.add(needKeyOf.confirmation(confirmation.id));
  for (const ask of store.asksWaiting) built.add(needKeyOf.ask(ask.id));
  for (const { goal, need } of store.goalsWaiting) built.add(needKeyOf.goal(goal.id, need.kind));
  for (const task of store.tasksWaiting) built.add(taskNeedKey(task, store.rooms ?? []));
  for (const room of store.roomsWaiting) built.add(needKeyOf.room(room.id));
  for (const hire of store.hiresWaiting) built.add(needKeyOf.hire(hire.role));
  const inbox = needsOf(store).filter((need) => ["approval", "confirmation", "ask", "goal", "task", "room", "hire"].includes(need.key.split(":")[0]));
  assert.ok(inbox.length > 5);
  for (const need of inbox) assert.ok(built.has(need.key), need.key);
});

test("a confirmation is keyed by its own id when it stands alone, and by its goal's ship or its task's need when it only confirms that", () => {
  const confirmation = (extra: object) => parseConfirmationList({ as_of_seq: 1, open: [{ id: "c1", command: "x", text: "", persona_id: "", approval_id: "", requested_at: "", state: "open", ...extra }], recent: [] })!.open[0];
  const waiting = { id: "t2", attempts: 2, attention: "", waiting_needs_you: true };
  const rooms = [{ id: "rm1", task_id: "t2", attempt: 2, state: "escalated" }] as Room[];

  assert.equal(confirmationNeedKey(confirmation({ command: "project.set_auto_approval" }), [], []), "confirmation:c1");
  assert.equal(confirmationNeedKey(confirmation({ command: "goal.ship", approval_id: "a1", goal_id: "g1" }), [], []), "confirmation:c1");
  assert.equal(confirmationNeedKey(confirmation({ command: "goal.ship", goal_id: "g1" }), [], []), "goal:g1:ship");
  assert.equal(confirmationNeedKey(confirmation({ command: "task.approve", task_id: "t9" }), [], []), "task:t9");
  assert.equal(confirmationNeedKey(confirmation({ command: "task.approve", task_id: "t2" }), [waiting as never], rooms), "room:rm1");
  assert.equal(confirmationNeedKey(confirmation({ command: "goal.ship" }), [], []), "confirmation:c1", "an engine that names no goal leaves the key as it was");
});
