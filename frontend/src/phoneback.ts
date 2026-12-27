import { trailAfter, trailFrom, type Move } from "./backtrail.ts";
import { parseRoute } from "./mobilemodel.ts";

export type BackWindow = Pick<Window, "location" | "addEventListener"> & { scvBack?: () => boolean };
type BackPage = Pick<Document, "addEventListener" | "querySelectorAll">;

const moveOf = (target: EventTarget | null): Move => {
  const link = (target as Element | null)?.closest?.("a") ?? null;
  return link?.matches(".mobile-tab") ? "tab" : link?.matches(".mobile-back") ? "up" : "go";
};

function closeTop(page: BackPage): boolean {
  const dialog = [...page.querySelectorAll<HTMLDialogElement>("dialog[open]")].at(-1);
  if (dialog !== undefined) {
    dialog.close();
    return true;
  }
  const item = page.querySelectorAll<HTMLElement>(".snooze-menu:not([hidden]) button")[0];
  item?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  return item !== undefined;
}

export function startPhoneBack(target: BackWindow, page: BackPage, searchHref: () => string) {
  let trail = trailFrom(target.location.hash);
  let move: Move = "go";
  page.addEventListener("click", (event) => void (move = moveOf(event.target)), true);
  target.addEventListener("hashchange", () => {
    trail = trailAfter(trail, target.location.hash, move);
    move = "go";
  });
  target.scvBack = () => {
    if (closeTop(page)) return true;
    const to = trail.at(-2);
    if (to === undefined) return false;
    trail = trail.slice(0, -1);
    move = "go";
    target.location.hash = parseRoute(to).screen === "search" ? searchHref() : to;
    return true;
  };
}
