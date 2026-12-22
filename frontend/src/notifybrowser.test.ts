import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Board, Desk, Goal, Persona } from "./api.ts";
import { browserNotifications, startNotifications, type BrowserNotifications } from "./notifybrowser.ts";
import type { Notice, NotifyPrefs, Permission } from "./notifymodel.ts";
import { Store } from "./store.ts";
import { confirmationWire } from "./testing/confirmkit.ts";
import { installPage } from "./testing/pageenv.ts";

const page = installPage();

class FakeNotification {
  static permission: Permission = "granted";
  static asked = 0;
  static shown: FakeNotification[] = [];
  onclick: (() => void) | null = null;
  closed = false;
  title: string;
  options: Record<string, unknown>;
  constructor(title: string, options: Record<string, unknown> = {}) {
    this.title = title;
    this.options = options;
    FakeNotification.shown.push(this);
  }
  static async requestPermission() {
    FakeNotification.asked += 1;
    FakeNotification.permission = "granted";
    return "granted" as const;
  }
  close() {
    this.closed = true;
  }
}

const reset = (permission: Permission) => {
  FakeNotification.permission = permission;
  FakeNotification.asked = 0;
  FakeNotification.shown = [];
};

const env = (search: string) => ({ Notification: FakeNotification as never, location: { search } });

test("the page knows it is inside the app by the mark the app adds to its address, and nothing else", () => {
  assert.equal(browserNotifications(env("?shell=1")).inShell, true);
  assert.equal(browserNotifications(env("")).inShell, false);
  assert.equal(browserNotifications(env("?shell=0")).inShell, false);
  assert.equal(browserNotifications(env("?x=1&shell=1")).inShell, true);
  assert.equal(browserNotifications({}).inShell, false);
});

test("a browser without the API is unsupported and never throws", async () => {
  const browser = browserNotifications({ location: { search: "" } });
  assert.equal(browser.permission(), "unsupported");
  assert.equal(await browser.request(), "unsupported");
  assert.doesNotThrow(() => browser.post({ title: "t", body: "b", href: "#/inbox" }, () => {}));
});

test("a browser notification carries a title, one line and a tag so several tabs show it once, and nothing else, and a click opens the link and closes it", () => {
  reset("granted");
  const opened: string[] = [];
  browserNotifications(env("")).post({ title: "A plan needs you", body: "A plan is ready for you to read.", href: "#/goals/g1", keys: ["goal:g1:plan"] }, (href) => opened.push(href));
  const [shown] = FakeNotification.shown;
  assert.equal(shown.title, "A plan needs you");
  assert.deepEqual(shown.options, { body: "A plan is ready for you to read.", tag: "scv:goal:g1:plan" });
  shown.onclick?.();
  assert.deepEqual(opened, ["#/goals/g1"]);
  assert.equal(shown.closed, true);
});

test("two needs that share a link get different tags, so one never replaces the other in silence, and a summary is tagged by every need in it", () => {
  reset("granted");
  const browser = browserNotifications(env(""));
  browser.post({ title: "a", body: "b", href: "#/inbox", keys: ["approval:a1"] }, () => {});
  browser.post({ title: "a", body: "b", href: "#/inbox", keys: ["approval:a2"] }, () => {});
  browser.post({ title: "2 things need you", body: "b", href: "#/inbox", keys: ["approval:a1", "hire:tester"] }, () => {});
  const tags = FakeNotification.shown.map((shown) => shown.options.tag);
  assert.deepEqual(tags, ["scv:approval:a1", "scv:approval:a2", "scv:approval:a1,hire:tester"]);
  assert.equal(new Set(tags).size, 3);
});

type Fixture = { desk: unknown; board: unknown; goals: { goals: unknown[] }; rooms: { rooms: unknown[] } };

const quietFloor = (): Fixture => ({
  desk: { runtimes: { claude: { blocked: false } }, lane: { paused: false, reason: "" }, runs: [] },
  board: { tasks: [], hires: [] },
  goals: { goals: [] },
  rooms: { rooms: [] },
});

function load(store: Store, fixture: Fixture) {
  store.load(fixture.desk as Desk, null, { board: { projects: [], ...(fixture.board as object) } as Board, usage: {} as never, goals: fixture.goals.goals as Goal[], rooms: { as_of_seq: 0, rooms: fixture.rooms.rooms as never } });
}

const withApproval = (id: string): Fixture => ({ ...quietFloor(), desk: { runtimes: { claude: { blocked: false } }, lane: { paused: false, reason: "" }, runs: [{ persona_id: "richard", approvals: [{ id }] }] } });

function rig(options: { permission?: Permission; inShell?: boolean; prefs?: NotifyPrefs | Error; unread?: boolean } = {}) {
  reset(options.permission ?? "granted");
  const store = new Store();
  store.setPersonas([{ id: "richard", name: "Richard" }] as Persona[]);
  load(store, quietFloor());
  if (!options.unread) {
    store.proposals = [];
    store.asks = { asOfSeq: 0, open: [], recent: [] } as never;
    store.confirmations = { asOfSeq: 0, open: [], recent: [] };
    store.snoozesRead = true;
  }
  const timers: { run: () => void; ms: number; cleared: boolean }[] = [];
  const clock = { at: new Date(2026, 11, 3, 12, 0, 0).getTime() };
  const posted: Notice[] = [];
  const opened: string[] = [];
  let prefsReads = 0;
  let requests = 0;
  const browser: BrowserNotifications = {
    inShell: options.inShell ?? false,
    permission: () => FakeNotification.permission,
    request: async () => {
      requests += 1;
      return "granted";
    },
    post: (notice) => void posted.push(notice),
  };
  const stop = startNotifications(
    store,
    browser,
    (href) => opened.push(href),
    { now: () => clock.at, setInterval: (run, ms) => timers.push({ run, ms, cleared: false }) - 1, clearInterval: (id) => void (timers[id].cleared = true) },
    async () => {
      prefsReads += 1;
      const prefs = options.prefs ?? { disabled: [], quiet: "" };
      if (prefs instanceof Error) throw prefs;
      return prefs;
    },
  );
  const settle = () => new Promise((resolve) => setTimeout(resolve, 1));
  return { store, stop, timers, clock, posted, opened, settle, prefsReads: () => prefsReads, requests: () => requests };
}

test("inside the app the page starts nothing: no timer, no read, no notification", async () => {
  const { timers, settle, prefsReads, posted } = rig({ inShell: true });
  await settle();
  assert.equal(timers.length, 0);
  assert.equal(prefsReads(), 0);
  assert.deepEqual(posted, []);
});

test("without the permission nothing is read or posted, even when a need arises", async () => {
  const { store, timers, clock, settle, prefsReads, posted } = rig({ permission: "default" });
  await settle();
  clock.at += 60_000;
  load(store, withApproval("a1"));
  timers[0].run();
  await settle();
  assert.equal(prefsReads(), 0);
  assert.deepEqual(posted, []);
});

test("a need that arises while the tab is away is posted once, in plain words, and a need that was there at the start is not", async () => {
  const { store, timers, clock, settle, posted } = rig();
  load(store, withApproval("a0"));
  await settle();
  timers[0].run();
  clock.at += 60_000;
  load(store, withApproval("a0"));
  timers[0].run();
  assert.deepEqual(posted, []);
  const both = withApproval("a0");
  (both.desk as { runs: { approvals: { id: string }[] }[] }).runs[0].approvals.push({ id: "a1" });
  load(store, both);
  timers[0].run();
  timers[0].run();
  assert.deepEqual(posted, [{ title: "Needs your approval", body: "Richard is waiting for your approval.", href: "#/inbox", keys: ["approval:a1"] }]);
});

test("a need that appears after the first look is posted at once, whether or not the tab is in front", async () => {
  const { store, timers, clock, settle, posted } = rig();
  await settle();
  timers[0].run();
  clock.at += 1_000;
  load(store, withApproval("a1"));
  timers[0].run();
  assert.deepEqual(posted, [{ title: "Needs your approval", body: "Richard is waiting for your approval.", href: "#/inbox", keys: ["approval:a1"] }]);
});

test("a kind the owner switched off is not posted", async () => {
  const { store, timers, clock, settle, posted } = rig({ prefs: { disabled: ["approval"], quiet: "" } });
  await settle();
  timers[0].run();
  clock.at += 60_000;
  load(store, withApproval("a1"));
  timers[0].run();
  assert.deepEqual(posted, []);
});

test("a failed read of the settings keeps the page quiet instead of guessing", async () => {
  const { store, timers, clock, settle, posted } = rig({ prefs: new Error("down") });
  await settle();
  clock.at += 60_000;
  load(store, withApproval("a1"));
  timers[0].run();
  assert.deepEqual(posted, []);
});

test("stopping clears both timers and the store listener", async () => {
  const { stop, timers, store, clock, settle, posted } = rig();
  await settle();
  stop();
  assert.ok(timers.every((timer) => timer.cleared));
  clock.at += 60_000;
  load(store, withApproval("a1"));
  assert.deepEqual(posted, []);
});

test("the page never asks for the permission itself, whatever happens: only the Settings button does", async () => {
  for (const permission of ["default", "granted", "denied"] as const) {
    const { store, timers, clock, settle, requests } = rig({ permission });
    await settle();
    for (const approval of ["a1", "a2", "a3"]) {
      clock.at += 60_000;
      load(store, withApproval(approval));
      for (const timer of timers) timer.run();
      await settle();
    }
    assert.equal(requests(), 0, permission);
    assert.equal(FakeNotification.asked, 0, permission);
  }
});

const note = { id: "n1", persona_id: "richard", run_id: "r", title: "t", text: "x", state: "pending", proposed_at: "2026-12-03T10:00:00Z", decided_at: null, record_id: "", reason: "" };
const askWire = (JSON.parse(readFileSync(new URL("./testdata/asks_wire.json", import.meta.url), "utf8")) as { open: object[] }).open;

type Snapshot = "note-proposals" | "asks" | "confirmations" | "snoozes";

function serve(waiting: { notes?: object[]; asks?: object[]; confirmations?: object[]; snoozes?: object[] }, broken: Set<Snapshot> = new Set()) {
  const answer = (name: Snapshot, body: object) => () => (broken.has(name) ? { status: 500, body: { error: { code: "internal", message: "no" } } } : { status: 200, body });
  page.reset({
    "/api/v1/snapshot/note-proposals": answer("note-proposals", { as_of_seq: 1, proposals: waiting.notes ?? [], limits: { per_persona: 20, total: 100 } }),
    "/api/v1/snapshot/asks": answer("asks", { as_of_seq: 1, open: waiting.asks ?? [], past_deadline: [], recent: [] }),
    "/api/v1/snapshot/confirmations": answer("confirmations", { as_of_seq: 1, open: waiting.confirmations ?? [], recent: [] }),
    "/api/v1/snapshot/snoozes": answer("snoozes", { as_of_seq: 1, snoozes: waiting.snoozes ?? [] }),
  });
}

const reads = { "note-proposals": (store: Store) => store.refreshProposals(), asks: (store: Store) => store.refreshAsks(), confirmations: (store: Store) => store.refreshConfirmations(), snoozes: (store: Store) => store.refreshSnoozes() };

async function arrive(running: ReturnType<typeof rig>, order: Snapshot[]) {
  await running.settle();
  running.timers[0].run();
  for (const name of order) {
    running.clock.at += 60_000;
    await reads[name](running.store);
    running.timers[0].run();
  }
}

const allReads: Snapshot[] = ["note-proposals", "asks", "confirmations", "snoozes"];

for (const [name, waiting] of [
  ["a note", { notes: [note] }],
  ["a question", { asks: [askWire[0]] }],
  ["a confirmation", { confirmations: [confirmationWire({ id: "c1", command: "git.push", text: "Push main.", persona_id: "richard" })] }],
] as const) {
  test(`${name} already waiting when the page loads is not announced, however late it is read`, async () => {
    serve(waiting as never);
    const running = rig({ unread: true });
    await arrive(running, allReads);
    assert.equal(running.store.waitingCount, 1);
    assert.deepEqual(running.posted, []);
    running.stop();
  });
}

test("a snoozed note is not announced when the snoozes are the last thing read", async (t) => {
  const running = rig({ unread: true });
  t.after(() => running.store.stopSnoozeTimer());
  serve({ notes: [note], snoozes: [{ key: "note:n1", until: new Date(running.clock.at + 3_600_000).toISOString() }] });
  running.store.now = () => running.clock.at;
  await arrive(running, allReads);
  assert.deepEqual(running.posted, []);
  running.stop();
});

test("a note that arrives after everything was read once is announced", async () => {
  serve({});
  const running = rig({ unread: true });
  await arrive(running, allReads);
  serve({ notes: [note] });
  running.clock.at += 60_000;
  await running.store.refreshProposals();
  running.timers[0].run();
  assert.deepEqual(running.posted.map((notice) => notice.body), ["Richard has a note for you to accept."]);
  running.stop();
});

for (const failing of allReads) {
  test(`a failed read of the ${failing} is asked for again, so the page is not quiet for good`, async () => {
    const broken = new Set<Snapshot>([failing]);
    serve({}, broken);
    const running = rig({ unread: true });
    await arrive(running, allReads);
    broken.clear();
    for (const timer of running.timers) timer.run();
    await running.settle();
    running.timers[0].run();
    running.clock.at += 60_000;
    load(running.store, withApproval("a1"));
    running.timers[0].run();
    assert.deepEqual(running.posted.map((notice) => notice.title), ["Needs your approval"]);
    running.stop();
  });
}
