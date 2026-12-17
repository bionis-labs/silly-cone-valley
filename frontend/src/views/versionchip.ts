import type { UpdateWire } from "../api.ts";
import { h } from "../dom.ts";

export const CHECK_EVERY_MS = 10 * 60_000;
export const UPGRADE_POLL_MS = 3000;

export type VersionEnv = {
  read: () => Promise<UpdateWire>;
  upgrade: () => Promise<UpdateWire>;
  every: (run: () => void, ms: number) => void;
  later: (run: () => void, ms: number) => void;
  failed: (text: string) => void;
};

export type VersionAction = { label: string; to: string | null; busy: boolean };

export type VersionView = { version: string; action: VersionAction | null; note: string | null };

export const versionText = (current: string): string => (/^\d/.test(current) ? `v${current}` : current);

export function viewOf(wire: UpdateWire): VersionView {
  const version = versionText(wire.current);
  if (wire.phase === "upgrading") return { version, action: { label: "Updating…", to: null, busy: true }, note: null };
  if (wire.phase === "upgraded") return { version, action: null, note: `Restart to use ${wire.latest}` };
  if (wire.available) return { version, action: wire.phase === "failed" ? { label: "Retry update", to: null, busy: false } : { label: "Update", to: wire.latest, busy: false }, note: null };
  return { version, action: null, note: null };
}

export function createVersionChip(root: HTMLElement, env: VersionEnv) {
  let shown: UpdateWire | null = null;
  let started = false;

  function render(wire: UpdateWire) {
    const view = viewOf(wire);
    const children: (HTMLElement | string)[] = [h("span", { class: "version-number" }, view.version)];
    if (view.note !== null) children.push(h("span", { class: "version-note" }, view.note));
    if (view.action !== null) {
      const { label, to, busy } = view.action;
      const text: (HTMLElement | string)[] = to === null ? [label] : [label, h("span", { class: "version-latest" }, ` to ${to}`)];
      children.push(h("button", { type: "button", class: "version-update", disabled: busy, "aria-label": to === null ? undefined : `${label} to ${to}`, onclick: () => void install() }, ...text));
    }
    root.replaceChildren(...children);
    root.hidden = false;
  }

  async function refresh() {
    let wire: UpdateWire;
    try {
      wire = await env.read();
    } catch {
      return;
    }
    const wasUpgrading = shown?.phase === "upgrading";
    shown = wire;
    render(wire);
    if (wire.phase === "upgrading") env.later(() => void refresh(), UPGRADE_POLL_MS);
    else if (wasUpgrading && wire.phase === "failed") env.failed(wire.failure);
  }

  async function install() {
    try {
      shown = await env.upgrade();
    } catch (error) {
      env.failed(error instanceof Error ? error.message : "The update did not start.");
      return;
    }
    render(shown);
    env.later(() => void refresh(), UPGRADE_POLL_MS);
  }

  return {
    start() {
      if (started) return;
      started = true;
      void refresh();
      env.every(() => void refresh(), CHECK_EVERY_MS);
    },
  };
}
