import { fetchNotify } from "./api.ts";
import { minutesOfDay, needsOf, Notifier, type Notice, type NotifyPrefs, type Permission } from "./notifymodel.ts";
import type { Store } from "./store.ts";

export type BrowserNotifications = {
  inShell: boolean;
  permission: () => Permission;
  request: () => Promise<Permission>;
  post: (notice: Notice, open: (href: string) => void) => void;
};

type NotificationLike = {
  permission: NotificationPermission;
  requestPermission: () => Promise<NotificationPermission>;
  new (title: string, options?: { body?: string; tag?: string }): { onclick: (() => void) | null; close: () => void };
};

type Env = { Notification?: NotificationLike; location?: { search: string } };

const shellMark = "shell";

export function browserNotifications(env: Env = globalThis as unknown as Env): BrowserNotifications {
  const permission = (): Permission => (env.Notification === undefined ? "unsupported" : env.Notification.permission);
  return {
    inShell: new URLSearchParams(env.location?.search ?? "").get(shellMark) === "1",
    permission,
    async request() {
      if (env.Notification === undefined) return "unsupported";
      return env.Notification.requestPermission();
    },
    post(notice, open) {
      const Shown = env.Notification;
      if (Shown === undefined) return;
      const shown = new Shown(notice.title, { body: notice.body, tag: `scv:${(notice.keys ?? [notice.href]).join(",")}` });
      shown.onclick = () => {
        open(notice.href);
        shown.close();
      };
    },
  };
}

export const siteNotifications: BrowserNotifications = browserNotifications();

const TICK_MS = 1000;
const PREFS_MS = 5000;

type Clock = { now: () => number; setInterval: (run: () => void, ms: number) => number; clearInterval: (id: number) => void };

const realClock: Clock = { now: () => Date.now(), setInterval: (run, ms) => window.setInterval(run, ms), clearInterval: (id) => window.clearInterval(id) };

export function startNotifications(store: Store, browser: BrowserNotifications, open: (href: string) => void, clock: Clock = realClock, loadPrefs: () => Promise<NotifyPrefs> = fetchNotify): () => void {
  if (browser.inShell || browser.permission() === "unsupported") return () => {};
  const notifier = new Notifier();
  let prefs: NotifyPrefs = { disabled: [], quiet: "" };
  let prefsReady = false;
  let stopped = false;
  let readingPrefs = false;
  let readingUnread = false;
  const sources: { read: () => boolean; refresh: () => Promise<void> }[] = [
    { read: () => store.proposals !== null, refresh: () => store.refreshProposals() },
    { read: () => store.asks !== null, refresh: () => store.refreshAsks() },
    { read: () => store.confirmations !== null, refresh: () => store.refreshConfirmations() },
    { read: () => store.snoozesRead, refresh: () => store.refreshSnoozes() },
  ];
  const unread = () => sources.filter((source) => !source.read());

  async function readUnread() {
    if (readingUnread || browser.permission() !== "granted" || store.desk === null) return;
    readingUnread = true;
    await Promise.all(unread().map((source) => source.refresh()));
    readingUnread = false;
  }

  async function readPrefs() {
    if (readingPrefs || browser.permission() !== "granted") return;
    readingPrefs = true;
    try {
      const next = await loadPrefs();
      if (!stopped) {
        prefs = next;
        prefsReady = true;
      }
    } catch {
      // shortcut: a failed read keeps the last prefs, upgrade by telling the owner the settings did not load
    } finally {
      readingPrefs = false;
    }
  }

  function step() {
    if (!prefsReady || browser.permission() !== "granted" || store.desk === null || store.board === null || store.goals === null || store.rooms === null || unread().length > 0) return;
    const now = clock.now();
    const notice = notifier.step(now, minutesOfDay(new Date(now)), needsOf(store), prefs);
    if (notice !== null) browser.post(notice, open);
  }

  const stepTimer = clock.setInterval(step, TICK_MS);
  const retryTimer = clock.setInterval(() => {
    void readPrefs();
    void readUnread();
  }, PREFS_MS);
  void readPrefs();
  const unsubscribe = store.subscribe(step);
  return () => {
    stopped = true;
    unsubscribe();
    clock.clearInterval(stepTimer);
    clock.clearInterval(retryTimer);
  };
}
