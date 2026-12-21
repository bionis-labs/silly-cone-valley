import type { ConnectionState } from "../connection.ts";
import { h } from "../dom.ts";

export const FAILURES_BEFORE_NOTICE = 2;

const noticeText: Partial<Record<ConnectionState, string>> = {
  reconnecting: "Reconnecting…",
  ended: "Session ended.",
};

type Watched = { connection: ConnectionState; connectionFailures: number; subscribe: (listener: () => void) => () => void };
type Visibility = Pick<Document, "visibilityState" | "addEventListener" | "removeEventListener">;

export type MobileNotice = { node: HTMLElement; stop: () => void };

export function createMobileNotice(store: Watched, page: Visibility): MobileNotice {
  const text = h("p", { class: "mobile-notice-text", role: "status" });
  const body = h("div", { class: "mobile-notice-body", "aria-hidden": "true" }, text);
  const node = h("div", { class: "mobile-notice" }, body);
  const open = (line: string) => {
    if (text.textContent !== line) text.textContent = line;
    body.removeAttribute("aria-hidden");
    node.setAttribute("data-open", "true");
  };

  const close = () => {
    if (node.getAttribute("data-open") !== "true") return;
    body.setAttribute("aria-hidden", "true");
    node.setAttribute("data-open", "false");
  };

  const follow = () => {
    const line = noticeText[store.connection];
    const failing = store.connection === "ended" || store.connectionFailures >= FAILURES_BEFORE_NOTICE;
    if (line === undefined || !failing || page.visibilityState === "hidden") return close();
    open(line);
  };

  const unsubscribe = store.subscribe(follow);
  page.addEventListener("visibilitychange", follow);
  follow();
  return {
    node,
    stop() {
      unsubscribe();
      page.removeEventListener("visibilitychange", follow);
    },
  };
}
