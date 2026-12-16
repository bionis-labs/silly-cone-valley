import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";
import type { Desk } from "./api.ts";
import { decodeEvent } from "./events.ts";
import { Store } from "./store.ts";

const at = "2026-12-04T12:00:00Z";
const event = (type: string, data: object, seq = 1) => {
  const decoded = decodeEvent({ seq, type, v: 1, at, data });
  assert.ok(decoded);
  return decoded;
};

const desk = (): Desk => ({
  as_of_seq: 1, lane_paused: false, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, runtimes: { claude: { state: "ok", blocked: false, found: "2.1.332", minimum: "2.1.332", tested: "2.1.332", path: "/usr/local/bin/claude", printed: "" } }, first_run: { state: "open" }, owner: { look: null }, chip: false, max_live: 4, runs: [],
});

const fetches: string[] = [];
let opened = 0;
const realWindow = (globalThis as { window?: unknown }).window;
const realFetch = globalThis.fetch;
const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
const metricsFetches = () => fetches.filter((url) => url.endsWith("/snapshot/metrics")).length;
const runEnded = (n: number) => event("run.ended", { run_id: `r${n}`, outcome: "stopped", exit_code: 0, swept: 0 });

beforeEach(() => {
  fetches.length = 0;
  opened = 0;
  (globalThis as { window?: unknown }).window = globalThis;
  globalThis.fetch = (async (input: string | URL | Request) => {
    const url = String(input);
    fetches.push(url);
    const body = url.endsWith("/snapshot/metrics") ? { as_of_seq: 1, cards_opened: ++opened, cards_decided: 0, active_seconds: 0 } : url.endsWith("/snapshot/desk") ? desk() : {};
    return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
  globalThis.fetch = realFetch;
});

function loaded(): Store {
  const store = new Store();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }]);
  store.load(desk(), null, null);
  return store;
}

test("the page asks for the metrics only while a view that shows them is open", async () => {
  const store = loaded();

  store.ingest(runEnded(1));
  store.ingest(event("approval.opened", { run_id: "r1", approval_id: "a1", tool_use_id: "t", tool: "Bash", input: "ls", hash: "h", tier: "T2", cause: "runtime_ask", reason: "", rules: [], keeps: [], expires_at: at }));
  await pause(250);

  assert.equal(metricsFetches(), 0, "no view is open, so nothing is asked");
  assert.equal(store.metrics, null);
});

test("opening the view reads the metrics once, and an approval or a run ending reads them again", async () => {
  const store = loaded();
  let now = 0;
  store.now = () => now;

  const stop = store.followMetrics();
  await pause(30);
  assert.equal(metricsFetches(), 1);
  assert.equal(store.metrics?.cards_opened, 1);

  now = 10_000;
  store.ingest(runEnded(1));
  await pause(250);
  assert.equal(metricsFetches(), 2);
  assert.equal(store.metrics?.cards_opened, 2);
  stop();
});

test("events inside the minimum interval are answered by one read at the end of it, never one each", async () => {
  const store = loaded();
  let now = 0;
  store.now = () => now;
  const stop = store.followMetrics();
  await pause(30);
  const base = metricsFetches();

  now = 1_000;
  for (let n = 1; n <= 20; n++) store.ingest(runEnded(n));
  await pause(300);

  assert.equal(metricsFetches(), base, "the last read was one second ago");
  stop();
});

test("a view that closed stops the pending read and later events ask for nothing", async () => {
  const store = loaded();
  let now = 0;
  store.now = () => now;
  const stop = store.followMetrics();
  await pause(30);
  now = 10_000;
  store.ingest(runEnded(1));
  stop();
  await pause(250);
  const after = metricsFetches();
  store.ingest(runEnded(2));
  await pause(250);

  assert.equal(after, 1, "the read that was waiting was cancelled");
  assert.equal(metricsFetches(), after);
});

test("a reconnect while the Inbox is open keeps the figures it had and reads them again", async () => {
  const store = loaded();
  const stop = store.followMetrics();
  await pause(30);
  assert.equal(store.metrics?.cards_opened, 1);

  store.load(desk(), null, null);
  assert.equal(store.metrics?.cards_opened, 1, "the figures are not blanked while the new read is on its way");
  await pause(30);

  assert.equal(store.metrics?.cards_opened, 2);
  stop();
});

test("a desk refresh never reads the metrics", async () => {
  const store = loaded();
  const stop = store.followMetrics();
  await pause(30);
  fetches.length = 0;

  await store.refresh();

  assert.deepEqual(fetches, ["/api/v1/snapshot/desk"]);
  stop();
});

function fakeTimers() {
  const armed = new Map<number, { delay: number; run: () => void }>();
  const cleared: number[] = [];
  let next = 1;
  (globalThis as { window?: unknown }).window = {
    setTimeout: (run: () => void, delay: number) => {
      armed.set(next, { delay, run });
      return next++;
    },
    clearTimeout: (id: number) => {
      cleared.push(id);
      armed.delete(id);
    },
  };
  return { armed, cleared };
}

test("a stream of events inside the interval arms one read and never moves it later", async () => {
  const timers = fakeTimers();
  const store = loaded();
  let now = 0;
  store.now = () => now;
  const stop = store.followMetrics();
  await pause(30);
  const base = metricsFetches();

  now = 1_000;
  store.ingest(runEnded(1));
  const [[id, first]] = [...timers.armed.entries()].filter(([, t]) => t.delay >= 1000);
  now = 2_000;
  for (let n = 2; n <= 30; n++) store.ingest(runEnded(n));

  assert.equal([...timers.armed.values()].filter((t) => t.delay >= 1000).length, 1, "one metrics read is armed, not thirty");
  assert.ok(!timers.cleared.includes(id), "the armed read was not cancelled and re-armed later");
  assert.equal(first.delay, 4_000, "it is due five seconds after the last read, whatever came after");
  first.run();
  await pause(30);
  assert.equal(metricsFetches(), base + 1);
  stop();
});

test("two reads that overlap land in the order they were asked, so a slow old answer never replaces a newer one", async () => {
  (globalThis as { window?: unknown }).window = globalThis;
  const store = loaded();
  const answers: ((value: Response) => void)[] = [];
  globalThis.fetch = (async (input: string | URL | Request) => {
    if (!String(input).endsWith("/snapshot/metrics")) return new Response("{}", { status: 200 });
    return new Promise<Response>((resolve) => answers.push(resolve));
  }) as typeof fetch;
  const body = (seq: number, opened: number) => new Response(JSON.stringify({ as_of_seq: seq, cards_opened: opened, cards_decided: 0, active_seconds: 0 }), { status: 200, headers: { "Content-Type": "application/json" } });

  const slow = store.refreshMetrics();
  const fast = store.refreshMetrics();
  answers[1](body(2, 22));
  await fast;
  answers[0](body(1, 11));
  await slow;

  assert.equal(store.metrics?.cards_opened, 22);
});
