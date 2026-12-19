import { defaults, type PrefStore, type Prefs } from "./prefs.ts";

export type ColourEngine = {
  readonly connection: string;
  can: (command: string) => boolean;
  subscribe: (listener: () => void) => () => void;
};

const pairOf = (prefs: Prefs) => `${prefs.primary} ${prefs.accent} ${prefs.theme}`;

export function startOwnerColours(engine: ColourEngine, prefs: PrefStore, send: (primary: string, accent: string, theme: string) => Promise<unknown>) {
  let sent = pairOf(defaults);
  const push = () => {
    if (engine.connection !== "live" || !engine.can("appearance.set")) return;
    const picked = prefs.get();
    const pair = pairOf(picked);
    if (pair === sent) return;
    const before = sent;
    sent = pair;
    send(picked.primary, picked.accent, picked.theme).catch((error) => {
      sent = before;
      console.error(error);
    });
  };
  engine.subscribe(push);
  prefs.subscribe(push);
  push();
}
