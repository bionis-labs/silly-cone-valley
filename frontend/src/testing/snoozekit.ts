import type { Board, Goal, GoalAmendment, HireNeed } from "../api.ts";
import type { AskList } from "../askmodel.ts";
import { parseConfirmationList } from "../confirmmodel.ts";
import { decodeEvent } from "../events.ts";
import { Store } from "../store.ts";
import { confirmationWire } from "./confirmkit.ts";
import { approval, boardOf, deskOf, goal, room, run, task } from "./floorkit.ts";

export const noon = new Date(2026, 11, 21, 12, 0).getTime();

const amendment: GoalAmendment = { reason: "More pages", brief: "", added: [], dropped: [] };

const planned = (id: string, extra: Partial<Goal> = {}): Goal => goal(id, { project_id: "p", brief: `Brief ${id}`, ...extra });

export function snoozedEvent(key: string, seq = 2, until = new Date(noon + 3_600_000).toISOString()) {
  const decoded = decodeEvent({ seq, type: "need.snoozed", v: 1, at: "2026-12-21T12:00:00Z", data: { key, until } });
  if (decoded === undefined) throw new Error(`the event for ${key} did not decode`);
  return decoded;
}

export function wokenEvent(key: string, seq = 90) {
  const decoded = decodeEvent({ seq, type: "need.woken", v: 1, at: "2026-12-21T12:00:00Z", data: { key } });
  if (decoded === undefined) throw new Error(`the event for ${key} did not decode`);
  return decoded;
}

export const askKeys = (store: Store): string[] => store.asksWaiting.map((ask) => `ask:${ask.id}`);

export const snoozableKeys = (store: Store): string[] => [
  "approval:a1",
  "confirmation:c1",
  ...askKeys(store),
  "goal:g1:ship",
  "goal:g2:plan_failed",
  "goal:g3:plan",
  "goal:g4:answered",
  "goal:g5:cancel_open",
  "goal:g6:amendment",
  "task:t1",
  "room:rm1",
  "hire:builder",
];

export function needyStore(asks: AskList): Store {
  const store = new Store();
  store.now = () => noon;
  store.setPersonas([
    { id: "erlich", name: "Erlich", role: "host" },
    { id: "dinesh", name: "Dinesh", role: "builder" },
    { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" },
    { id: "laurie", name: "Laurie", role: "researcher" },
    { id: "jared", name: "Jared", role: "pm" },
  ]);
  store.setCapabilities(["approval.decide", "ask.answer", "ask.dismiss", "persona.hire"]);
  store.setHirable([{ id: "bighead", name: "Big Head", role: "builder", dismissed: false }]);
  const hire: HireNeed = { role: "builder", reason: "1 task is waiting for a builder.", tasks: [{ id: "t1", title: "Add a limiter" }], candidates: ["bighead"] };
  const board: Board = { ...boardOf([task("t1", { attention: "blocked", title: "Add a limiter" }), task("t9", { goal_id: "g5", state: "ready" })]), hires: [hire] };
  const goals = [
    planned("g1", { state: "ready_to_ship" }),
    planned("g2", { state: "planning", problem: "no plan" }),
    planned("g3", { state: "proposed" }),
    planned("g4", { state: "planning", answered: true }),
    planned("g5", { state: "cancelled", tasks: [{ task_id: "t9", key: "k", title: "Task t9", state: "ready", persona_id: "", kind: "code", attempts: 0, attention: "" }] }),
    planned("g6", { state: "ready_to_ship", amendment }),
  ];
  store.load(deskOf([run("r1", "dinesh", { approvals: [approval("a1")] })]), null, { board, usage: {} as never, goals, rooms: { as_of_seq: 1, rooms: [room("rm1", { state: "escalated", topic: "Who owns the cache" })] } });
  store.asks = asks;
  store.confirmations = parseConfirmationList({
    as_of_seq: 3,
    open: [confirmationWire({ id: "c1", command: "git.push", text: "Push main.", persona_id: "dinesh" }), confirmationWire({ id: "c2", command: "goal.ship", goal_id: "g1", text: "Push the goal \"Brief g1\"." })],
    recent: [],
  });
  return store;
}
