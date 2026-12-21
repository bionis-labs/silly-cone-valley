import type { ConnectionState } from "../connection.ts";
import { h } from "../dom.ts";

export const NOTICE_GRACE_MS = 2000;

const noticeText: Partial<Record<ConnectionState, string>> = {
  reconnecting: "The engine isn't responding. It keeps trying.",
  ended: "Your session ended. Reopen the app to continue.",
};

type Watched = { connection: ConnectionState; subscribe: (listener: () => void) => () => void };
type Visibility = Pick<Document, "visibilityState" | "addEventListener" | "removeEventListener">;

export type MobileNotice = { node: HTMLElement; stop: () => void };

export function createMobileNotice(store: Watched, page: Visibility): MobileNotice {
  const text = h("p", { class: "mobile-notice-text", role: "status" });
  const body = h("div", { class: "mobile-notice-body", "aria-hidden": "true" }, text);
  const node = h("div", { class: "mobile-notice" }, body);
  let waiting: number | undefined;

  const open = (line: string) => {
    text.textContent = line;
    body.removeAttribute("aria-hidden");
    node.setAttribute("data-open", "true");
  };

  const close = () => {
    clearTimeout(waiting);
    waiting = undefined;
    if (node.getAttribute("data-open") !== "true") return;
    body.setAttribute("aria-hidden", "true");
    node.setAttribute("data-open", "false");
  };

  const follow = () => {
    const line = noticeText[store.connection];
    if (line === undefined || page.visibilityState === "hidden") return close();
    if (store.connection === "ended" || node.getAttribute("data-open") === "true") {
      clearTimeout(waiting);
      waiting = undefined;
      return open(line);
    }
    if (waiting === undefined)
      waiting = window.setTimeout(() => {
        waiting = undefined;
        open(line);
      }, NOTICE_GRACE_MS);
  };

  const unsubscribe = store.subscribe(follow);
  page.addEventListener("visibilitychange", follow);
  follow();
  return {
    node,
    stop() {
      unsubscribe();
      page.removeEventListener("visibilitychange", follow);
      clearTimeout(waiting);
    },
  };
}
