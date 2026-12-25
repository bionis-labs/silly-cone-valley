import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Usage } from "../api.ts";
import { parseConfirmationList } from "../confirmmodel.ts";
import type { AnyEvent } from "../events.ts";
import { SHIP_MS } from "../floorcelebrate.ts";
import { DRILL_NOTE, DRILL_STAY } from "../floordrill.ts";
import { REST_MAX } from "../floorowner.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, goal, run, task, team } from "../testing/floorkit.ts";
import { confirmationWire } from "../testing/confirmkit.ts";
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
const fixed = (value: number) => () => value;
const usageOf = (utilization: number): Usage => ({ as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, windows: [{ kind: "seven_day", status: "allowed", utilization, resets_at: "2100-01-01T00:00:00Z", seen_at: "2026-12-04T11:59:00Z" }], personas: [], rooms: {} as never });

type Options = { reduced?: boolean; usage?: Usage; motion?: "system" | "reduced"; fidget?: (() => number) | null };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: true, width: 1000, height: 760, time: 1000, wall: WALL, fidget: options.fidget === undefined ? fixed(0.5) : options.fidget }, { floorView: "map", motion: options.motion ?? "system" });
  const store = new Store();
  store.effectEnv = { wall: () => t.state.wall };
  store.setPersonas(roster);
  store.load({ ...deskOf([run("r9", "dinesh", { state: "ended" })]), as_of_seq: 1 }, null, { board: boardOf([task("t1", { persona_id: "dinesh", title: "Fix the door", goal_id: "g1" })]), usage: (options.usage ?? {}) as never, goals: [goal("g1", { brief: "Ship the thing" })] });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    store,
    host,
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

let seq = 500;
const shipped = (h: Harness): AnyEvent => ({ seq: (seq += 1), type: "goal.shipped", v: 1, at: new Date(h.t.state.wall).toISOString(), data: { goal_id: "g1", branch: "b", pull_request: "", compare: "" } });
const tripped = (h: Harness): AnyEvent => ({ seq: (seq += 1), type: "run.breaker_tripped", v: 1, at: new Date(h.t.state.wall).toISOString(), data: { run_id: "r9", breaker: "forbidden", action: "freeze", tool: "Read", count: 3, detail: "d", enforced: true } });
const pushWaits = (h: Harness, waiting: boolean) => {
  h.store.confirmations = parseConfirmationList({ as_of_seq: 3, open: waiting ? [confirmationWire({ id: "c1", command: "approval.decide", approval_id: "ap1", persona_id: "dinesh", text: "Dinesh asks to push." })] : [], recent: [] });
  h.store.setPersonas(roster);
  h.t.flush();
};
const byId = (host: TestElement, id: string) => host.find("button").find((node) => node.id === id)!;
const line = (host: TestElement): string | null => {
  const node = host.find("p").find((candidate) => candidate.className.split(" ").includes("floor-you-now"))!;
  return node.hidden ? null : node.textContent;
};
const openYou = (h: Harness) => byId(h.host, "tag-you").fire("click", { clientX: 0, clientY: 0 });
const toast = (host: TestElement) => {
  const node = host.find("p").find((candidate) => candidate.className === "floor-toast")!;
  return node.hidden ? null : node.find("bdi")[0].textContent;
};
const quiet = (h: Harness): boolean => {
  h.t.flush();
  return h.t.frames.length === 0;
};

test("a push that waits makes the owner look up, the You popup says so, and the figure goes back to resting when it is decided", () => {
  const h = open();
  openYou(h);
  assert.equal(line(h.host), null);
  pushWaits(h, true);
  assert.equal(line(h.host), "You are looking up: a push is waiting.");
  assert.deepEqual(h.t.spoken, [], "the line is quiet, never announced");
  assert.equal(quiet(h), true, "a held pose asks for no frames");
  h.elapse(REST_MAX * 1000);
  assert.equal(line(h.host), "You are looking up: a push is waiting.", "no fidget interrupts a reaction");
  pushWaits(h, false);
  assert.equal(line(h.host), null);
});

test("a high usage stack slumps the owner, a low one does not, and a waiting push wins over the slump", () => {
  const low = open({ usage: usageOf(0.3) });
  openYou(low);
  assert.equal(line(low.host), null);
  const high = open({ usage: usageOf(0.9) });
  openYou(high);
  assert.equal(line(high.host), "You are slumped: the usage stack is high.");
  pushWaits(high, true);
  assert.equal(line(high.host), "You are looking up: a push is waiting.");
  pushWaits(high, false);
  assert.equal(line(high.host), "You are slumped: the usage stack is high.");
});

test("a shipped goal makes the owner cheer for the length of the celebration and then the old reaction or rest comes back", () => {
  const h = open({ usage: usageOf(0.9) });
  openYou(h);
  h.store.ingest(shipped(h));
  assert.equal(line(h.host), "You are cheering: a goal was pushed.");
  h.elapse(SHIP_MS - 500);
  assert.equal(line(h.host), "You are cheering: a goal was pushed.");
  h.elapse(1000);
  assert.equal(line(h.host), "You are slumped: the usage stack is high.");
});

test("with Motion off, reduced motion or a hidden page the owner does not react and nothing is scheduled", () => {
  for (const options of [{ motion: "reduced" as const }, { reduced: true }]) {
    const h = open({ ...options, usage: usageOf(0.9) });
    openYou(h);
    pushWaits(h, true);
    assert.equal(line(h.host), null, JSON.stringify(options));
    assert.equal(quiet(h), true);
  }
  const h = open({ usage: usageOf(0.9) });
  openYou(h);
  assert.equal(line(h.host), "You are slumped: the usage stack is high.");
  h.t.state.visible = false;
  h.t.changed();
  assert.equal(line(h.host), null);
});

test("a breaker's siren sends the idle people out for the fire drill, says so once with the siren's words, and brings them back", () => {
  const h = open();
  h.store.ingest(tripped(h));
  assert.equal(h.t.spoken.length, 1);
  assert.ok(h.t.spoken[0].endsWith(DRILL_NOTE), h.t.spoken[0]);
  assert.equal(toast(h.host)?.endsWith(DRILL_NOTE), true);
  h.elapse(2000);
  assert.ok(h.t.frames.length > 0, "people are walking");
  h.elapse((DRILL_STAY + 25) * 1000);
  assert.equal(quiet(h), true, "everyone is back at a desk and nothing moves");
  assert.equal(h.t.spoken.length, 1, "never said twice");
});

test("a person out for the drill is drawn outside until it ends", () => {
  const h = open();
  const home = byId(h.host, "tag-dinesh").style.transform;
  h.store.ingest(tripped(h));
  h.elapse(15_000);
  assert.notEqual(byId(h.host, "tag-dinesh").style.transform, home, "standing outside, not back at the desk");
  h.elapse((DRILL_STAY + 25) * 1000);
  assert.equal(byId(h.host, "tag-dinesh").style.transform, home);
});

test("the drill is words only with Motion off, and a second siren inside a drill starts no second one", () => {
  const off = open({ motion: "reduced" });
  off.store.ingest(tripped(off));
  assert.equal(off.t.spoken[0].endsWith(DRILL_NOTE), false);
  const h = open();
  h.store.ingest(tripped(h));
  h.elapse(5000);
  h.store.ingest({ ...tripped(h), data: { ...(tripped(h).data as object), run_id: "r9" } } as AnyEvent);
  const drills = h.t.spoken.filter((said) => said.endsWith(DRILL_NOTE));
  assert.equal(drills.length <= 1, true);
});

test("a single task landing does not make the owner cheer, though the floor celebrates it", () => {
  const h = open();
  openYou(h);
  h.store.ingest({ seq: (seq += 1), type: "task.landed", v: 1, at: new Date(h.t.state.wall).toISOString(), data: { task_id: "t1", goal_id: "g1", landings: [{ root_id: "r", branch: "b", pushed: true, pull_request: "", compare: "" }] } } as unknown as AnyEvent);
  h.elapse(500);
  assert.equal(h.t.spoken.length, 1, "the floor did celebrate it");
  assert.equal(line(h.host), null);
});
