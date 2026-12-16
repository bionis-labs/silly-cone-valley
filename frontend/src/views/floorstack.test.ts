import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Usage } from "../api.ts";
import { clockTime } from "../format.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;
const realFetch = globalThis.fetch;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
  globalThis.fetch = realFetch;
});

const wall = Date.parse("2026-11-28T12:00:00Z");
const fakeCliReset = "2100-01-01T00:00:00Z";
const window = (kind: string, utilization: number, over: Partial<Usage["windows"][number]> = {}): Usage["windows"][number] => ({ kind, status: "allowed", utilization, resets_at: "2026-11-28T15:00:00Z", seen_at: "2026-11-28T11:59:00Z", ...over });
const usageOf = (windows: Usage["windows"]): Usage => ({ as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, windows, personas: [], rooms: {} as never });

function open(usage: Usage | null, options: { width?: number; height?: number; reduced?: boolean } = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { width: options.width ?? 1000, height: options.height ?? 760, wall, reduced: options.reduced ?? false });
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage: usage as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, store, host, stop };
}

type Harness = ReturnType<typeof open>;

const stageOf = (host: TestElement) => host.find("div").filter((node) => node.className === "floor-stage")[0];
const stackTag = (host: TestElement) => stageOf(host).find("button").find((node) => node.id === "tag-stack")!;
const popupOf = (host: TestElement, kind: string) => host.find("section").find((node) => node.getAttribute("data-popup") === kind)!;
const personaTags = (host: TestElement) => stageOf(host).find("button").filter((node) => node.className === "floor-tag");
const signsOf = (host: TestElement) => popupOf(host, "usage");
const usageLines = (host: TestElement) => signsOf(host).find("ul").find((list) => list.getAttribute("aria-label") === "Usage windows")!.find("li").map((row) => row.textContent);
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};
const refresh = (h: Harness, usage: Usage | null) => {
  h.store.usage = usage;
  h.store.setConnection("live");
  h.t.flush();
};

test("the stack is a button that opens the usage popup, among the things of the office, and its name is the facts of the window it shows", () => {
  const h = open(usageOf([window("five_hour", 0.42), window("seven_day", 0.3)]));
  const tag = stackTag(h.host);
  assert.equal(tag.getAttribute("href"), null);
  assert.equal(popupOf(h.host, "usage").hidden, true);
  tag.fire("click", { clientX: 0, clientY: 0 });
  assert.equal(popupOf(h.host, "usage").hidden, false);
  assert.equal(tag.getAttribute("aria-label"), `Weekly window: 30% used, resets at ${clockTime("2026-11-28T15:00:00Z", wall)}`);
  assert.equal(tag.textContent, "Weekly window: 30% used");
  const group = stageOf(h.host).find("div").find((node) => node.className === "floor-instruments")!;
  assert.equal(group.getAttribute("aria-label"), "Things in the office");
  assert.deepEqual(group.find("button").map((node) => node.id).filter((id) => ["tag-lamp", "tag-stack", "tag-wall"].includes(id)), ["tag-lamp", "tag-stack", "tag-wall"]);
});

test("the popup says which window the stack shows and lists only the windows the CLI reports", () => {
  const h = open(usageOf([window("seven_day", 0.87)]));
  assert.match(signsOf(h.host).textContent, /The stack of pizza boxes in the Pitch deck shows the weekly window, one box for each tenth used\./);
  assert.deepEqual(usageLines(h.host).map((line) => line.split(":")[0]), ["Weekly window"]);
  refresh(h, usageOf([window("five_hour", 0.1)]));
  assert.match(signsOf(h.host).textContent, /shows the 5-hour window,/);
});

test("an office the CLI has said nothing about shows unknown, in words, and never a full or empty stack", () => {
  for (const usage of [null, {} as Usage, usageOf([])]) {
    const h = open(usage);
    assert.equal(stackTag(h.host).getAttribute("aria-label"), "Weekly window: unknown, the Claude CLI has not reported it yet");
    assert.equal(stackTag(h.host).textContent, "Weekly window: unknown");
    assert.deepEqual(usageLines(h.host), ["Weekly window: unknown, the Claude CLI has not reported it yet"]);
  }
});

test("Details lists every window the CLI reports, the weekly one first, and a link to the Usage page", () => {
  const h = open(usageOf([window("seven_day_opus", 0.7), window("seven_day", 0.3), window("five_hour", 0.1), window("seven_day_sonnet", 0.2)]));
  assert.deepEqual(usageLines(h.host).map((line) => line.split(":")[0]), ["Weekly window", "5-hour window", "Weekly window, Opus", "Weekly window, Sonnet"]);
  assert.equal(signsOf(h.host).find("a").find((link) => link.getAttribute("href") === "#/usage")!.textContent, "Open the Usage page");
});

test("the stack follows the store: a new report changes the name, the tag and Details, and a window that has reset becomes unknown", () => {
  const h = open(usageOf([window("seven_day", 0.2)]));
  assert.match(stackTag(h.host).getAttribute("aria-label")!, /20% used/);
  refresh(h, usageOf([window("seven_day", 0.85)]));
  assert.match(stackTag(h.host).getAttribute("aria-label")!, /85% used/);
  assert.equal(stackTag(h.host).textContent, "Weekly window: 85% used");
  assert.match(usageLines(h.host)[0], /85% used/);
  refresh(h, usageOf([window("seven_day", 0.85, { resets_at: "2026-11-28T11:00:00Z" })]));
  assert.equal(stackTag(h.host).getAttribute("aria-label"), "Weekly window: reset since the last report");
  refresh(h, null);
  assert.match(stackTag(h.host).getAttribute("aria-label")!, /has not reported it yet/);
});

test("the stack is not a person: the roving group keeps its one tab stop, and the stack adds a Tab stop after it", () => {
  const h = open(usageOf([window("seven_day", 0.2)]));
  assert.equal(personaTags(h.host).length, roster.length);
  assert.equal(personaTags(h.host).filter((node) => node.getAttribute("tabindex") === "0").length, 1);
  assert.equal(stackTag(h.host).getAttribute("tabindex"), null);
});

test("the stack's tag has a place on the stage at a wide and at a narrow window, and the same words with reduced motion", () => {
  for (const options of [{ width: 1000, height: 760 }, { width: 400, height: 520 }, { width: 1000, height: 760, reduced: true }]) {
    const h = open(usageOf([window("seven_day", 0.9)]), options);
    const at = positionOf(stackTag(h.host));
    assert.ok(at.x > 0 && at.x < options.width && at.y > 0 && at.y < options.height, `${JSON.stringify(at)} in ${options.width}`);
    assert.match(stackTag(h.host).getAttribute("aria-label")!, /^Weekly window: 90% used/);
  }
});

test("the Floor follows the usage windows only while it is open, and asks for them after a turn is done and not before", async () => {
  const asked: string[] = [];
  const timers: { id: number; ms: number; run: () => void }[] = [];
  let next = 0;
  (globalThis as { window?: unknown }).window = {
    setTimeout: (run: () => void, ms: number) => (timers.push({ id: ++next, ms, run }), next),
    clearTimeout: (id: number) => void timers.splice(0, timers.length, ...timers.filter((timer) => timer.id !== id)),
  };
  globalThis.fetch = (async (input: string | URL | Request) => {
    asked.push(String(input));
    return new Response(JSON.stringify(usageOf([window("five_hour", 0.5)])), { status: 200, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage: usageOf([]), goals: [] });
  const turn = { seq: 5, type: "run.turn.completed" as const, v: 1, at: "2026-11-28T12:00:00Z", data: { run_id: "r1", is_error: false, terminal_reason: "", turns: 1, input: 1, output: 1, cache_read: 0, cache_write: 0, cost_usd: 0, context_tokens: 0 } };
  const usageAsks = () => asked.filter((url) => url.endsWith("/snapshot/usage")).length;
  const waiting = () => timers.filter((timer) => timer.ms === 300);
  const settle = async () => {
    for (const timer of waiting()) {
      timers.splice(timers.indexOf(timer), 1);
      timer.run();
    }
    await new Promise((resolve) => setImmediate(resolve));
  };
  store.ingest(turn);
  assert.deepEqual(waiting(), [], "nobody follows, so no request is scheduled");
  await settle();
  assert.equal(usageAsks(), 0, "nobody follows, nothing is asked");
  const stop = store.followUsage();
  assert.equal(usageAsks(), 0, "following asks nothing by itself");
  store.ingest({ ...turn, seq: 6 });
  store.ingest({ ...turn, seq: 7 });
  assert.equal(waiting().length, 1, "a burst of turns schedules one request");
  await settle();
  assert.equal(usageAsks(), 1, "a burst of turns is one request");
  assert.equal(store.usage?.windows[0].utilization, 0.5);
  store.ingest({ ...turn, seq: 8 });
  assert.equal(waiting().length, 1, "a request is waiting");
  stop();
  assert.deepEqual(waiting(), [], "stopping the follow clears the request that was waiting");
  store.ingest({ ...turn, seq: 9 });
  assert.deepEqual(waiting(), [], "after the Floor closes no turn schedules anything");
  await settle();
  assert.equal(usageAsks(), 1);
});

test("Tab to the wall or the stack brings it onto the stage when a zoom pushed it off", () => {
  let pushed = 0;
  for (const [width, height] of [[768, 684], [1000, 760], [375, 337]]) {
    for (const id of ["wall", "stack"]) {
      for (const corner of [{ clientX: 0, clientY: 0 }, { clientX: width, clientY: height }, { clientX: width, clientY: 0 }, { clientX: 0, clientY: height }]) {
        const h = open(usageOf([window("five_hour", 0.4)]), { width, height, reduced: true });
        for (let step = 0; step < 6; step += 1) stageOf(h.host).fire("wheel", { deltaY: -400, deltaMode: 0, ...corner });
        h.t.flush();
        const button = stageOf(h.host).find("button").find((candidate) => candidate.id === `tag-${id}`)!;
        if (button.getAttribute("data-off") !== "true") continue;
        pushed += 1;
        button.focus();
        assert.equal(button.getAttribute("data-off"), "false", `${id} at ${width}`);
        const spot = positionOf(button);
        assert.ok(spot.x > 0 && spot.x < width && spot.y > 0 && spot.y < height, `${id} ${JSON.stringify(spot)} at ${width}`);
      }
    }
  }
  assert.ok(pushed >= 6, `${pushed} cases pushed off the stage`);
  const near = open(usageOf([window("five_hour", 0.4)]));
  const before = positionOf(stackTag(near.host));
  stackTag(near.host).focus();
  assert.deepEqual(positionOf(stackTag(near.host)), before, "at the fit nothing pans");
});

test("the stack and its tag are not on the stage while the usage is unknown, and appear once a reading is known", () => {
  const hidden = (usage: Usage | null) => stackTag(open(usage).host).hidden;
  assert.equal(hidden(null), true);
  assert.equal(hidden(usageOf([{ kind: "seven_day", status: "allowed", utilization: null, resets_at: "2026-11-28T15:00:00Z", seen_at: "2026-11-28T11:59:00Z" } as never])), true);
  assert.equal(hidden(usageOf([window("seven_day", 0.9, { status: "allowed_warning" })])), false);
});
