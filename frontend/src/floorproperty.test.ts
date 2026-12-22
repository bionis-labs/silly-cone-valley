import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Lane, Persona, Run, Task } from "./api.ts";
import { deskHref, floorOf, type DoneMark } from "./floormodel.ts";
import { facing, FIGURE_HEIGHT, fitCamera, layoutOf, planOf, project, sceneOf, TAG_EDGE, tagsOf, roomTagsOf, boxOf, shownThing, thingsOf } from "./floorscene.ts";
import { showPack } from "./pack.ts";
import { hrefOf } from "./router.ts";
import { Store } from "./store.ts";
import { coneLabel } from "./floorneeds.ts";
import { approval, boardOf, deskOf, goal, run, task, everySeat } from "./testing/floorkit.ts";
import { testStage } from "./testing/stageenv.ts";
import { installDocument, TestElement } from "./testing/testdom.ts";
import { mountFloor } from "./views/floor.ts";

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
  const lane: Lane = pick([
    { paused: false, reason: "", resumes_at: null, detail: "" },
    { paused: true, reason: "usage_limit", resumes_at: "2026-11-27T21:40:00Z", detail: "" },
    { paused: true, reason: "usage_limit", resumes_at: "2020-01-01T00:00:00Z", detail: "" },
    { paused: true, reason: "usage_limit", resumes_at: null, detail: "" },
    { paused: true, reason: "owner", resumes_at: null, detail: "" },
    { paused: true, reason: "login", resumes_at: "2026-11-27T21:40:00Z", detail: "" },
  ] as Lane[]);
  const done: DoneMark[] = Array.from({ length: Math.floor(r() * 7) }, () => ({ taskId: chance(0.15) || tasks.length === 0 ? "ghost" : pick(tasks).id, at: Date.parse("2026-11-27T12:00:00Z") - Math.floor(r() * 90_000) + 10_000, cause: pick(["verified", "pushed"] as const) }));
  return { personas, goals, tasks, runs, lane, done };
}

const plan = planOf(showPack);
const fake = installDocument();

test("on 3,000 random worlds the scene, the tags and the things agree with the floor model at four stage sizes", () => {
  let figures = 0;
  for (let seed = 1; seed <= 3000; seed++) {
    const w = world(seed * 2654435761);
    const store = new Store();
    store.setPersonas(w.personas);
    store.load(deskOf(w.runs, w.lane), null, { board: boardOf(w.tasks), usage: {} as never, goals: w.goals });
    const view = floorOf({ roster: store.roster, runs: store.runs, tasks: store.tasks, goals: store.goals ?? [], cards: store.openCards, tasksWaiting: store.tasksWaiting, goalsWaiting: store.goalsWaiting, suggestionsWaiting: store.suggestionsWaiting, notesWaiting: store.notesWaiting, rooms: store.rooms ?? [], lane: store.desk?.lane ?? null, pack: showPack, now: Date.parse("2026-11-27T12:00:00Z"), done: w.done });
    assert.equal(view.waiting, store.waitingCount, `seed ${seed} waiting`);
    const scene = sceneOf(showPack, view);
    const figs = scene.objects.filter((o) => o.kind === "figure" && o.personaId !== null);
    const seated = view.desks.filter((d) => d.at !== null);
    assert.equal(figs.length, seated.length, `seed ${seed} figure count`);
    for (const desk of seated) {
      const mine = figs.filter((o) => o.kind === "figure" && o.personaId === desk.personaId);
      assert.equal(mine.length, 1, `seed ${seed} ${desk.personaId} figures`);
      const f = mine[0] as Extract<typeof mine[0], { kind: "figure" }>;
      assert.equal(f.pose, showPack.art.states[desk.state.kind].pose, `seed ${seed} pose`);
      assert.equal(f.x, desk.at![0] + 1);
      figures++;
    }
    const cones = scene.objects.filter((o) => o.kind === "cone").length;
    assert.equal(cones, seated.filter((d) => d.state.kind === "coned_off").length, `seed ${seed} cones`);
    for (const [W, H, r] of [[1440, 820, 0], [341, 336, 1], [4000, 832, 2], [300, 288, 3], [1440, 820, 1], [341, 336, 3], [1000, 760, 0.37]]) {
      const layout = layoutOf(plan, W, H, fitCamera(plan, r));
      const tags = tagsOf(showPack, view, layout);
      assert.equal(tags.length, seated.filter((d) => d.room !== null).length, `seed ${seed} tags`);
      for (const tag of tags) {
        const desk = view.desks.find((d) => d.personaId === tag.personaId)!;
        assert.equal(tag.state, desk.state.kind);
        assert.equal(tag.href, hrefOf.persona(desk.personaId));
        assert.ok(Number.isFinite(tag.x) && Number.isFinite(tag.y), `seed ${seed} finite`);
        const head = project(layout, desk.at![0] + 1, desk.at![1] - 0.5, FIGURE_HEIGHT);
        assert.ok(Math.abs(tag.x - Math.min(Math.max(head[0], TAG_EDGE), Math.max(TAG_EDGE, W - TAG_EDGE))) < 1e-9, `seed ${seed} ${tag.personaId} sits over its desk at turn ${r}`);
        assert.ok(tag.x >= 0 && tag.x <= W && tag.y >= 0 && tag.y <= H, `seed ${seed} ${tag.personaId} inside ${W}x${H}: ${tag.x},${tag.y}`);
        assert.ok(tag.label.startsWith(`⁨${desk.name.replace(/[\u202A-\u202E\u2066-\u2069\u200E\u200F\u061C]/g, "")}⁩, `));
      }
      for (const r of roomTagsOf(showPack, view, layout)) assert.ok(Number.isFinite(r.x) && Number.isFinite(r.width) && r.width >= 0);
      for (const thing of thingsOf(showPack)) {
        const box = boxOf(layout, thing.foot, thing.low, thing.high);
        assert.ok(Number.isFinite(box.x) && Number.isFinite(box.y) && box.w >= 0 && box.h >= 0, `seed ${seed} ${thing.id} box`);
        assert.equal(shownThing(layout, thing), !thing.back || facing(layout, "N"));
      }
    }
  }
  assert.ok(figures > 10000, String(figures));
});

test("on 300 random worlds the mounted Map and List agree", () => {
  for (let seed = 1; seed <= 300; seed++) {
    const w = world(seed * 2654435761);
    const t = testStage(fake, { width: 1000, height: 760 }, { floorView: "map" });
    const store = new Store();
    store.setPersonas(w.personas);
    store.load(deskOf(w.runs, w.lane), null, { board: boardOf(w.tasks), usage: {} as never, goals: w.goals });
    const host = new TestElement("section", fake);
    const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
    t.flush();
    const rows = host.find("tr").filter((row) => row.getAttribute("data-state") !== null);
    const links = host.find("a").filter((a) => a.className === "floor-tag");
    for (const link of links) {
      const id = link.id.slice(4);
      const row = rows.find((r) => r.find("a")[0].getAttribute("href") === hrefOf.persona(id));
      assert.ok(row, `seed ${seed} ${id} row`);
      assert.equal(link.getAttribute("data-state"), row!.getAttribute("data-state"), `seed ${seed} ${id}`);
    }
    const cone = host.find("button").find((b) => b.id === "tag-cone");
    if (rows.length > 0) assert.equal(cone!.getAttribute("aria-label"), coneLabel(store.waitingCount), `seed ${seed}`);
    stop();
  }
});
