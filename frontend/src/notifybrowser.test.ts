import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, Desk, Goal, Persona } from "./api.ts";
import { browserNotifications, startNotifications, type BrowserNotifications } from "./notifybrowser.ts";
import type { Notice, NotifyPrefs, Permission } from "./notifymodel.ts";
import { Store } from "./store.ts";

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

const env = (search: string, hasFocus = false, visibilityState = "visible") => ({ Notification: FakeNotification as never, location: { search }, document: { hasFocus: () => hasFocus, visibilityState } });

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
  assert.equal(browser.focused(), false);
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

test("focus means the document has it and is visible", () => {
  assert.equal(browserNotifications(env("", true)).focused(), true);
  assert.equal(browserNotifications(env("", true, "hidden")).focused(), false);
  assert.equal(browserNotifications(env("", false)).focused(), false);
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

function rig(options: { permission?: Permission; inShell?: boolean; focused?: boolean; prefs?: NotifyPrefs | Error } = {}) {
  reset(options.permission ?? "granted");
  const store = new Store();
  store.setPersonas([{ id: "richard", name: "Richard" }] as Persona[]);
  load(store, quietFloor());
  const timers: { run: () => void; ms: number; cleared: boolean }[] = [];
  const clock = { at: new Date(2026, 11, 3, 12, 0, 0).getTime(), focused: options.focused ?? false };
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
    focused: () => clock.focused,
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

test("while the tab is in front nothing is posted, and the need it saw never comes later", async () => {
  const { store, timers, clock, settle, posted } = rig({ focused: true });
  await settle();
  timers[0].run();
  clock.at += 60_000;
  load(store, withApproval("a1"));
  timers[0].run();
  clock.focused = false;
  clock.at += 60_000;
  timers[0].run();
  assert.deepEqual(posted, []);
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
