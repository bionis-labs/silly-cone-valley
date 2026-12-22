import { messageOf, snoozeNeed, wakeNeed, type SnoozeChoice } from "../api.ts";
import { h, keepFocus } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import { hrefOf } from "../router.ts";
import { placeMenu } from "../snoozeplace.ts";
import { refusalLine, snoozable, snoozeAriaLabel, snoozeChoices, snoozedLine, wakeAriaLabel, wakeLine } from "../snoozemodel.ts";
import type { SnoozedNeed, Store } from "../store.ts";
import { toast } from "./ui.ts";

export type SnoozeControls = { now: () => number; place: string; about: () => string; snoozed?: () => void };

const stepKeys: Record<string, number> = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 };

export function snoozeButton(key: string, controls: SnoozeControls): HTMLElement | null {
  if (!snoozable(key)) return null;
  const id = `snooze-${controls.place}-${key}`;
  const attempt = onceKey();
  const trigger = h("button", { type: "button", id: `${id}-button`, class: "snooze-button", "aria-haspopup": "menu", "aria-expanded": "false", "aria-controls": `${id}-menu` }, "Snooze");
  const nameTrigger = () => trigger.setAttribute("aria-label", snoozeAriaLabel(key, controls.about()));
  nameTrigger();
  trigger.addEventListener("focus", nameTrigger);
  const items = snoozeChoices.map(({ choice, label }) => {
    const item = h("button", { type: "button", role: "menuitem", tabindex: "-1" }, label);
    item.addEventListener("click", () => void choose(choice));
    return item;
  });
  const menu = h("div", { class: "more-list snooze-menu", id: `${id}-menu`, role: "menu", popover: "manual", "aria-labelledby": trigger.id, hidden: true }, ...items);
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const wrap = h("div", { class: "snooze" }, trigger, menu, problem);
  let busy = false;

  const outside = (event: Event) => {
    if (!trigger.isConnected) return close(false);
    if (!wrap.contains(event.target as Node | null)) close(false);
  };

  const boxOf = (node: HTMLElement) => {
    const { x, y, width, height } = node.getBoundingClientRect();
    return { x, y, w: width, h: height };
  };

  function place() {
    const anchor = boxOf(trigger);
    menu.style.minWidth = `max(9rem, ${anchor.w}px)`;
    const { x, y, side } = placeMenu(anchor, boxOf(menu), { w: window.innerWidth, h: window.innerHeight });
    menu.style.left = `${x}px`;
    menu.style.top = `${y}px`;
    menu.dataset.side = side;
  }

  function follow() {
    if (!trigger.isConnected) return close(false);
    const anchor = boxOf(trigger);
    if (anchor.y + anchor.h <= 0 || anchor.y >= window.innerHeight) close(true);
    else place();
  }

  function open(at: "first" | "last") {
    problem.hidden = true;
    menu.hidden = false;
    if (typeof menu.showPopover === "function" && !menu.matches(":popover-open")) menu.showPopover();
    place();
    trigger.setAttribute("aria-expanded", "true");
    document.addEventListener("click", outside);
    window.addEventListener("scroll", follow, true);
    window.addEventListener("resize", follow);
    items[at === "first" ? 0 : items.length - 1].focus({ preventScroll: true });
  }

  function close(refocus: boolean) {
    if (typeof menu.hidePopover === "function" && menu.matches(":popover-open")) menu.hidePopover();
    menu.hidden = true;
    trigger.setAttribute("aria-expanded", "false");
    document.removeEventListener("click", outside);
    window.removeEventListener("scroll", follow, true);
    window.removeEventListener("resize", follow);
    if (refocus) trigger.focus({ preventScroll: true });
  }

  function move(to: number) {
    items[(to + items.length) % items.length].focus({ preventScroll: true });
  }

  function leave(event: Event, refocus: boolean) {
    event.preventDefault();
    event.stopPropagation();
    close(refocus);
  }

  async function choose(choice: SnoozeChoice) {
    if (busy) return;
    busy = true;
    trigger.setAttribute("aria-disabled", "true");
    close(true);
    try {
      const { until } = await snoozeNeed(key, choice, attempt.for(choice));
      attempt.done();
      toast(snoozedLine(until, new Date(controls.now())));
      controls.snoozed?.();
    } catch (error) {
      problem.textContent = refusalLine("Not snoozed", messageOf(error));
      problem.hidden = false;
    } finally {
      busy = false;
      trigger.removeAttribute("aria-disabled");
    }
  }

  trigger.addEventListener("click", () => (menu.hidden ? open("first") : close(false)));
  trigger.addEventListener("keyup", (event) => {
    if ((event as KeyboardEvent).key === " ") event.preventDefault();
  });
  trigger.addEventListener("keydown", (event) => {
    const pressed = (event as KeyboardEvent).key;
    if (pressed === "Escape" && !menu.hidden) return leave(event, true);
    if (pressed === "ArrowUp") open("last");
    else if (pressed === "ArrowDown" || pressed === "Enter" || pressed === " ") open("first");
    else return;
    event.preventDefault();
  });
  for (const item of items)
    item.addEventListener("keydown", (event) => {
      const pressed = (event as KeyboardEvent).key;
      const at = items.indexOf(item);
      if (pressed === "Escape") return leave(event, true);
      if (pressed === "Tab") return close(true);
      if (pressed === "Home") move(0);
      else if (pressed === "End") move(items.length - 1);
      else if (pressed in stepKeys) move(at + stepKeys[pressed]);
      else return;
      event.preventDefault();
    });

  return wrap;
}

export function snoozeTriggerId(node: HTMLElement | null): string | null {
  if (node === null) return null;
  if (node.className === "snooze-button") return node.id;
  return node.getAttribute("role") === "menuitem" ? (node.parentElement?.getAttribute("aria-labelledby") ?? null) : null;
}

export function keepSnoozeFocus(root: HTMLElement, update: () => void) {
  const active = document.activeElement as HTMLElement | null;
  const trigger = root.contains(active) ? snoozeTriggerId(active) : null;
  keepFocus(root, update);
  if (trigger === null || root.contains(document.activeElement as HTMLElement | null)) return;
  [...root.querySelectorAll<HTMLElement>("button")].find((button) => button.id === trigger)?.focus({ preventScroll: true });
}

export function snoozeRow(key: string, controls: SnoozeControls): HTMLElement | null {
  const button = snoozeButton(key, controls);
  return button === null ? null : h("div", { class: "actions snooze-row" }, button);
}

export type SnoozedFold = { element: HTMLElement; render: () => void };

export function snoozedFold(store: Store, controls: { away: () => HTMLElement | null }): SnoozedFold {
  const summary = h("summary", { class: "snoozed-summary" });
  const list = h("ul", { class: "rows snoozed-rows", "aria-label": "Snoozed" });
  const element = h("details", { class: "snoozed-fold", hidden: true }, summary, list);
  const attempt = onceKey();
  const waking = new Set<string>();
  const failures = new Map<string, string>();
  let shown = "";

  async function wake(key: string) {
    if (waking.has(key)) return;
    waking.add(key);
    failures.delete(key);
    render();
    try {
      await wakeNeed(key, attempt.for(key));
      attempt.done();
      toast("Back in your Inbox.");
    } catch (error) {
      waking.delete(key);
      failures.set(key, refusalLine("Not woken", messageOf(error)));
    }
    render();
  }

  function row({ need, until, label }: SnoozedNeed, now: Date): HTMLElement {
    const button = h("button", { type: "button", id: `wake-${need.key}`, "aria-label": wakeAriaLabel(label), "aria-disabled": waking.has(need.key) ? "true" : undefined }, "Wake now");
    button.addEventListener("click", () => void wake(need.key));
    const failure = failures.get(need.key);
    return h(
      "li",
      { class: "row snoozed-row", "data-need": need.key },
      need.href === hrefOf.inbox ? h("span", { class: "row-title" }, label) : h("a", { class: "row-title", href: need.href }, label),
      h("span", { class: "row-meta" }, wakeLine(until, now)),
      button,
      failure === undefined ? null : h("p", { class: "field-error", role: "alert" }, failure),
    );
  }

  function render() {
    const snoozed = store.snoozedNeeds;
    for (const key of [...waking, ...failures.keys()]) {
      if (snoozed.some(({ need }) => need.key === key)) continue;
      waking.delete(key);
      failures.delete(key);
    }
    const signature = JSON.stringify([snoozed.map(({ need, until, label }) => [need.key, label, need.href, until]), [...waking], [...failures]]);
    const hadFocus = element.contains(document.activeElement as HTMLElement | null);
    element.hidden = snoozed.length === 0;
    summary.textContent = `Snoozed (${snoozed.length})`;
    if (signature !== shown) {
      shown = signature;
      const now = new Date(store.now());
      keepFocus(list, () => list.replaceChildren(...snoozed.map((entry) => row(entry, now))));
    }
    if (hadFocus && !element.contains(document.activeElement as HTMLElement | null)) (snoozed.length === 0 ? controls.away() : summary)?.focus();
  }

  return { element, render };
}
