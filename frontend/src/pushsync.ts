import { phoneHrefOf, routeHref } from "./mobilemodel.ts";
import { pushSettingsOf } from "./pushmodel.ts";

export type PushBridge = { configure(json: string): boolean; state(): string; takeLink(): string };
export type PushWindow = { ScvPush?: PushBridge };
export type PushSyncEnv = {
  win: PushWindow;
  read: () => Promise<unknown>;
  send: (command: "push.register", body: object) => Promise<void>;
  live?: (run: () => void) => () => void;
  after?: (run: () => void, ms: number) => () => void;
  setHash?: (hash: string) => void;
};

const RETRY_MS = 2000;
const RETRY_LIMIT = 15;
const SAFE_HREF = /^#\/[A-Za-z0-9._~%/?=&-]{0,200}$/;

const text = (raw: unknown): string => (typeof raw === "string" ? raw : "");

export function phoneRouteOf(href: unknown): string | null {
  if (typeof href !== "string" || !SAFE_HREF.test(href)) return null;
  return phoneHrefOf(href) ?? routeHref("inbox");
}

function nativeState(bridge: PushBridge): { token: string; remote: string; phone: string } {
  try {
    const raw = JSON.parse(bridge.state()) as Record<string, unknown>;
    return { token: text(raw.token), remote: text(raw.remote), phone: text(raw.phone) };
  } catch {
    return { token: "", remote: "", phone: "" };
  }
}

export function startPushSync(env: PushSyncEnv): () => void {
  const bridge = env.win.ScvPush;
  if (bridge === undefined) return () => {};
  const after = env.after ?? ((run, ms) => {
    const timer = setTimeout(run, ms);
    return () => clearTimeout(timer);
  });
  const setHash = env.setHash ?? ((hash) => void (location.hash = hash));
  const whenLive = env.live ?? ((run) => (run(), () => {}));
  let configured = "";
  let registered = "";
  let round = 0;
  let cancel = () => {};

  function configureFrom(wire: unknown): boolean {
    const settings = pushSettingsOf(wire);
    if (settings === null) return false;
    const key = JSON.stringify(settings);
    try {
      if (key !== configured && bridge!.configure(key)) configured = key;
    } catch {
      return false;
    }
    return true;
  }

  function applyLink() {
    const route = phoneRouteOf(bridge!.takeLink());
    if (route !== null) setHash(route);
  }

  async function look(mine: number, pushOn: boolean): Promise<boolean> {
    if (mine !== round) return false;
    try {
      applyLink();
      if (!pushOn) return false;
      const state = nativeState(bridge!);
      if (state.token === "" || state.remote === "" || state.phone === "") return false;
      const key = JSON.stringify(state);
      if (key === registered) return true;
      registered = key;
      try {
        await env.send("push.register", state);
      } catch {
        if (registered === key) registered = "";
        return false;
      }
      return mine === round;
    } catch {
      return false;
    }
  }

  function retry(mine: number, pushOn: boolean, attempt: number) {
    void look(mine, pushOn).then((done) => {
      if (mine !== round || done || attempt >= RETRY_LIMIT) return;
      cancel = after(() => retry(mine, pushOn, attempt + 1), RETRY_MS);
    });
  }

  async function sync() {
    const mine = ++round;
    cancel();
    const pushOn = configureFrom(await env.read().catch(() => null));
    if (mine === round) retry(mine, pushOn, 0);
  }

  const unsubscribe = whenLive(() => void sync());
  return () => {
    round += 1;
    cancel();
    unsubscribe();
  };
}
