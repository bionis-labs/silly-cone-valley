import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Lane, Persona, Room, Run, Task } from "./api.ts";
import { byAttention, deskHref, deskLine, deskParts, describeFloor, DONE_MS, floorOf, floorSignature, type DoneMark, type StateKind } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { Store } from "./store.ts";
import { approval, boardOf, deskOf, goal, room, run, task, everySeat, note } from "./testing/floorkit.ts";

function rng(seed: number) {
  let s = seed >>> 0;
  return () => {
    s ^= s << 13;
    s >>>= 0;
    s ^= s >>> 17;
    s ^= s << 5;
    s >>>= 0;
    return s / 4294967296;
  };
}

const runStates = ["starting", "live", "resuming", "hibernated", "interrupted", "ended"] as const;
const taskStates = ["draft", "ready", "active", "verifying", "changes_requested", "verified", "done", "frozen", "deferred", "cancelled"] as const;
const attentions = ["", "", "", "blocked", "frozen", "approve", "stalled"] as const;
const goalStates = ["planning", "proposed", "running", "ready_to_ship", "shipped", "cancelled"] as const;
const roles = ["host", "architect", "pm", "builder", "builder", "reviewer", "qa", "researcher", "growth", "legal", "devops", "ux"];

const NOW = Date.parse("2026-11-27T12:00:00Z");

function expectedState(p: Persona, owned: { frozen: boolean }[], runs: Run[], tasks: Task[], done: DoneMark[], rooms: Room[]): StateKind {
  if (owned.some((o) => !o.frozen)) return "needs_you";
  if (owned.length > 0) return "coned_off";
  const mine = runs.filter((r) => r.persona_id === p.id);
  const holds = (r: Run) => tasks.some((t) => t.run_id === r.id && t.state === "active");
  const working = (r: Run) => (r.state === "live" && (r.turn_running || holds(r))) || r.state === "starting" || r.state === "resuming";
  const talking = rooms.filter((r) => (r.state === "open" || r.state === "deciding") && (r.moderator.id === p.id || r.parties.some((party) => party.id === p.id)));
  if (mine.some(working)) return talking.some((r) => r.turn_run_id !== "" && mine.some((m) => working(m) && m.id === r.turn_run_id)) ? "in_war_room" : "working";
  if (talking.length > 0) return "in_war_room";
  if (tasks.some((t) => t.persona_id === p.id && t.state === "verifying")) return "in_review";
  const latest = mine[mine.length - 1];
  if (latest !== undefined && (latest.state === "hibernated" || latest.state === "interrupted") && holds(latest)) return "away";
  if (done.some((m) => NOW - m.at < DONE_MS && tasks.find((t) => t.id === m.taskId)?.persona_id === p.id)) return "done";
  return "idle";
}

function world(seed: number) {
  const r = rng(seed);
  const pick = <T>(xs: readonly T[]): T => xs[Math.floor(r() * xs.length)];
  const chance = (p: number) => r() < p;
  const size = pick([0, 1, 3, 15, 15, 15, 40, 100]);
  const personas: Persona[] = Array.from({ length: size }, (_, i) => {
    const known = Object.keys(everySeat);
    const id = i < known.length && chance(0.8) ? known[i] : `p${i}`;
    return { id, name: chance(0.1) ? "‮evil‬" : `Name ${i}`, role: i === 0 && chance(0.85) ? "host" : pick(roles) };
  });
  const ids = [...new Set(personas.map((p) => p.id))];
  const owners = [...ids, "ghost", "", "ghost2"];
  const goals: Goal[] = Array.from({ length: Math.floor(r() * 6) }, (_, i) =>
    goal(`g${i}`, { state: pick(goalStates), problem: chance(0.25) ? "failed" : "", plan_wait: chance(0.25) ? "slots_full" : "" }),
  );
  const tasks: Task[] = Array.from({ length: Math.floor(r() * 25) }, (_, i) =>
    task(`t${i}`, {
      state: pick(taskStates),
      attention: pick(attentions),
      frozen: chance(0.5) ? "safety stop" : "",
      waiting_needs_you: chance(0.2),
      waiting: chance(0.5) ? "a decision" : "",
      persona_id: pick(owners),
      run_id: chance(0.6) ? `r${Math.floor(r() * 20)}` : "",
      goal_id: goals.length > 0 && chance(0.6) ? pick(goals).id : "",
    }),
  );
  for (const g of goals) g.tasks = tasks.filter((t) => t.goal_id === g.id && chance(0.8)).map((t) => ({ task_id: t.id, key: t.id, title: t.title, state: t.state, persona_id: t.persona_id, attempts: 0, attention: t.attention }));
  const runs: Run[] = Array.from({ length: Math.floor(r() * 20) }, (_, i) =>
    run(`r${i}`, pick(owners), {
      state: pick(runStates),
      turn_running: chance(0.5),
      approvals: Array.from({ length: chance(0.3) ? Math.floor(r() * 4) : 0 }, (_, k) => approval(`a${i}-${k}`, { expires_at: new Date(Date.UTC(2026, 10, 27, 12, Math.floor(r() * 59))).toISOString() })),
    }),
  );
  const states = ["open", "deciding", "decided", "escalated", "closed"] as const;
  const people = (id: string) => ({ id, name: id, role: "builder" });
  const rooms: Room[] = Array.from({ length: Math.floor(r() * 5) }, (_, i) => {
    const [first, second, mod] = [pick(owners), pick(owners), pick(owners)];
    return room(`room${i}`, {
      state: pick(states), parties: [people(first), people(second)], moderator: people(mod), task_id: chance(0.5) && tasks.length > 0 ? pick(tasks).id : "",
      turn_run_id: chance(0.5) ? `r${Math.floor(r() * 20)}` : "",
    });
  });
  const lane: Lane = pick([
    { paused: false, reason: "", resumes_at: null, detail: "" },
    { paused: true, reason: "usage_limit", resumes_at: "2026-11-27T21:40:00Z", detail: "" },
    { paused: true, reason: "usage_limit", resumes_at: "2020-01-01T00:00:00Z", detail: "" },
    { paused: true, reason: "usage_limit", resumes_at: null, detail: "" },
    { paused: true, reason: "owner", resumes_at: null, detail: "" },
    { paused: true, reason: "login", resumes_at: "2026-11-27T21:40:00Z", detail: "" },
  ] as Lane[]);
  const done: DoneMark[] = Array.from({ length: Math.floor(r() * 7) }, () => ({ taskId: chance(0.15) || tasks.length === 0 ? "ghost" : pick(tasks).id, at: Date.parse("2026-11-27T12:00:00Z") - Math.floor(r() * 90_000) + 10_000, cause: pick(["verified", "pushed"] as const) }));
  for (const persona of personas) if (persona.role === "host") persona.suggestions = Array.from({ length: Math.floor(r() * 3) }, (_, i) => ({ id: `${persona.id}-s${i}`, brief: `Idea ${i}`, at: null }));
  const proposals = Array.from({ length: Math.floor(r() * 3) }, (_, i) => note(`n${i}`, pick(owners), { state: pick(["pending", "accepted"] as const) }));
  return { personas, goals, tasks, runs, rooms, lane, done, proposals };
}

test("on 3,000 adversarial worlds every desk, need and seat agrees with an oracle written from the plan's tables", () => {
  let checked = 0;
  let doneDesks = 0;
  let warDesks = 0;
  for (let seed = 1; seed <= 3000; seed++) {
    const w = world(seed * 2654435761);
    const store = new Store();
    store.setPersonas(w.personas);
    store.load(deskOf(w.runs, w.lane), null, { board: boardOf(w.tasks), usage: {} as never, goals: w.goals, rooms: { as_of_seq: 1, rooms: w.rooms } });
    store.proposals = w.proposals;
    const view = floorOf({
      suggestionsWaiting: store.suggestionsWaiting, notesWaiting: store.notesWaiting,
      roster: store.roster, runs: store.runs, tasks: store.tasks, goals: store.goals ?? [], cards: store.openCards, tasksWaiting: store.tasksWaiting,
      goalsWaiting: store.goalsWaiting, rooms: store.rooms ?? [], lane: store.desk?.lane ?? null, pack: showPack, now: NOW, done: w.done,
    });
    const roster = store.roster;
    const onRoster = new Set(roster.map((p) => p.id));
    const host = roster.find((p) => p.role === "host")?.id;
    const owned = new Map<string, { frozen: boolean }[]>();
    let you = 0;
    const own = (who: string | undefined, frozen: boolean) => {
      if (who !== undefined && onRoster.has(who)) owned.set(who, [...(owned.get(who) ?? []), { frozen }]);
      else you++;
    };
    for (const p of roster) for (const _ of p.suggestions ?? []) own(host, false);
    for (const _ of w.proposals.filter((proposal) => proposal.state === "pending")) you++;
    for (const c of store.openCards) own(c.run.persona_id, false);
    for (const t of store.tasksWaiting) own(t.persona_id, t.attention === "frozen");
    for (const _ of store.goalsWaiting) own(host, false);
    for (const _ of w.rooms.filter((r) => r.state === "escalated" && r.task_id === "")) own(host, false);

    const total = [...view.desks.map((d) => d.needs.length), view.you.length].reduce((a, b) => a + b, 0);
    assert.equal(total, store.waitingCount, `seed ${seed}: placed ${total} vs badge ${store.waitingCount}`);
    assert.equal(view.you.length, you, `seed ${seed}: you`);
    assert.equal(view.desks.length, roster.length);
    assert.equal(byAttention(view).flatMap((g) => g.desks).length, roster.length, `seed ${seed}: a desk missing from the List`);
    for (const desk of view.desks) {
      const p = roster.find((x) => x.id === desk.personaId)!;
      assert.equal(desk.needs.length, (owned.get(p.id) ?? []).length, `seed ${seed} ${p.id}: needs`);
      assert.equal(desk.state.kind, expectedState(p, owned.get(p.id) ?? [], store.runs, store.tasks, w.done, w.rooms), `seed ${seed} ${p.id}`);
      assert.equal(desk.name, p.name);
      if (desk.state.kind === "done") doneDesks++;
      if (desk.state.kind === "in_war_room") warDesks++;
      assert.equal(deskParts(desk).map((part) => part.text).join(""), deskLine(desk));
      const href = deskHref(desk);
      if (href !== null) assert.match(href, /^#\/(inbox|tasks\/|goals\/|rooms\/)/);
      if (desk.state.kind === "away" && desk.state.back !== null) {
        assert.ok(w.lane.paused && w.lane.reason === "usage_limit" && w.lane.resumes_at !== null);
        assert.match(desk.state.back, /^Back (at .+|soon)$/);
      }
    }
    const seated = view.desks.filter((d) => d.at !== null).map((d) => d.at!.join(","));
    assert.equal(new Set(seated).size, seated.length, `seed ${seed}: two desks share a seat`);
    describeFloor(view);
    floorSignature(view);
    assert.equal(floorSignature(view), floorSignature(JSON.parse(JSON.stringify(view))));
    checked++;
  }
  assert.equal(checked, 3000);
  assert.ok(doneDesks > 50, `done desks seen: ${doneDesks}`);
  assert.ok(warDesks > 50, `war room desks seen: ${warDesks}`);
});
