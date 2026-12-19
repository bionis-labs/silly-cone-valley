import { announce, h, type Child } from "../dom.ts";
import type { PixelIcon } from "../pixelart.ts";
import { pixelDigits, pixelIcon } from "../pixelsvg.ts";
import { browserMotion, leaveWithGhost } from "./motion.ts";

export { pixelDigits, pixelIcon };

const pageMotion = browserMotion();

export function showCount(element: HTMLElement, count: number, label: string) {
  const text = String(count);
  element.hidden = count === 0;
  element.setAttribute("aria-label", label);
  if (element.dataset.count === text) return;
  const before = element.dataset.count;
  element.dataset.count = text;
  element.replaceChildren(h("span", { class: "px-number" }, text), pixelDigits(count));
  if (before !== undefined && count > 0) element.dataset.tick = element.dataset.tick === "a" ? "b" : "a";
}

export type HeadNumber = { readonly label: string; readonly value: number };

export type PageHead = { readonly title: string; readonly purpose?: string; readonly numbers?: readonly HeadNumber[]; readonly actions?: readonly Child[] };

const numberNode = ({ label, value }: HeadNumber, ticked = false): HTMLElement =>
  h("div", { class: "page-number" }, h("dt", {}, label), h("dd", { "data-tick": ticked }, h("span", { class: "px-number" }, String(value)), pixelDigits(value)));

export function pageHead({ title, purpose, numbers = [], actions = [] }: PageHead): HTMLElement {
  return h(
    "header",
    { class: "page-head" },
    h("div", { class: "page-head-text" }, h("h1", { tabindex: -1 }, title), purpose === undefined ? null : h("p", { class: "page-purpose" }, purpose)),
    h("dl", { class: "page-numbers", hidden: numbers.length === 0 }, ...numbers.map((number) => numberNode(number))),
    actions.length === 0 ? null : h("div", { class: "page-actions" }, ...actions),
  );
}

export function showHeadNumbers(head: HTMLElement, numbers: readonly HeadNumber[]) {
  const list = head.querySelector<HTMLElement>("dl");
  if (list === null) return;
  const shown = JSON.stringify(numbers);
  if (list.dataset.shown === shown) return;
  const before = new Map((JSON.parse(list.dataset.shown ?? "[]") as HeadNumber[]).map(({ label, value }) => [label, value]));
  list.dataset.shown = shown;
  list.replaceChildren(...numbers.map((number) => numberNode(number, (before.get(number.label) ?? number.value) !== number.value)));
  list.hidden = numbers.length === 0;
}

export type Step = { readonly label: string; readonly state: "done" | "current" | "next" };

export function stepper(name: string, steps: readonly Step[]): HTMLElement {
  return h(
    "ol",
    { class: "stepper", "aria-label": name },
    ...steps.map((step, index) =>
      h(
        "li",
        { class: "stepper-item", "data-state": step.state, "aria-current": step.state === "current" ? "step" : undefined },
        h("span", { class: "stepper-mark", "aria-hidden": "true" }, step.state === "done" ? pixelIcon("check") : pixelDigits(index + 1)),
        h("span", { class: "stepper-label" }, step.label, step.state === "done" ? h("span", { class: "visually-hidden" }, ", done") : null),
      ),
    ),
  );
}

export type EmptyState = { readonly icon: PixelIcon; readonly title: string; readonly body: string; readonly action?: Child };

export function emptyState({ icon, title, body, action }: EmptyState): HTMLElement {
  return h("div", { class: "empty-state empty-panel" }, pixelIcon(icon), h("p", { class: "empty-title" }, title), h("p", {}, body), action ?? null);
}

export function alertBox(tone: "danger" | "warning", title: string, body: string, action?: Child): HTMLElement {
  return h("div", { class: "alert", "data-tone": tone }, pixelIcon("alert"), h("p", { class: "alert-title" }, title), h("p", { class: "alert-body" }, body), action ?? null);
}

export function skeleton(rows: number, label: string): HTMLElement {
  return h("div", { class: "skeleton", role: "status", "aria-label": label }, ...Array.from({ length: rows }, () => h("span", { class: "skeleton-row", "aria-hidden": "true" })));
}

export function titleWithCount(heading: HTMLElement, title: string, count: number) {
  const shown = `${count}|${title}`;
  if (heading.dataset.title === shown) return;
  heading.dataset.title = shown;
  heading.replaceChildren(title, count > 0 ? h("span", { class: "tally" }, h("span", { class: "px-number" }, ` (${count})`), pixelDigits(count)) : "");
}

export function sectionHead(title: string, options: { id?: string; count?: number; level?: "h2" | "h3"; actions?: readonly Child[] } = {}): { head: HTMLElement; heading: HTMLElement } {
  const heading = h(options.level ?? "h2", { id: options.id });
  titleWithCount(heading, title, options.count ?? 0);
  const actions = options.actions ?? [];
  return { head: h("div", { class: "section-head" }, heading, actions.length === 0 ? null : h("div", { class: "section-actions" }, ...actions)), heading };
}

export type ToastTone = "done" | "info" | "problem";

export type ToastAction = { readonly label: string; readonly run: () => void };

const TOAST_LIMIT = 3;
const TOAST_MS = 6000;

const toastIcon: Record<ToastTone, PixelIcon> = { done: "check", info: "info", problem: "alert" };

function raiseShelf(shelf: HTMLElement) {
  if (typeof shelf.showPopover !== "function") return;
  if (shelf.matches(":popover-open")) shelf.hidePopover();
  shelf.showPopover();
}

export function toast(text: string, options: { tone?: ToastTone; action?: ToastAction } = {}): HTMLElement | null {
  announce(text);
  const shelf = document.getElementById("toasts");
  if (shelf === null) return null;
  const tone = options.tone ?? "done";
  const item = h("div", { class: "toast", "data-tone": tone });
  const dismiss = () => {
    window.clearTimeout(Number(item.dataset.timer ?? 0));
    const focusWasInside = item.contains(document.activeElement);
    leaveWithGhost(item, pageMotion);
    item.remove();
    if (focusWasInside) document.getElementById("main")?.focus({ preventScroll: true });
  };
  const close = h("button", { type: "button", class: "toast-close", "aria-label": "Dismiss" }, pixelIcon("close"));
  close.addEventListener("click", dismiss);
  const action = options.action ? h("button", { type: "button", class: "toast-action" }, options.action.label) : null;
  action?.addEventListener("click", () => {
    options.action?.run();
    dismiss();
  });
  item.append(pixelIcon(toastIcon[tone]), h("p", { class: "toast-text" }, text), action ?? "", close);
  shelf.append(item);
  raiseShelf(shelf);
  const shown = [...shelf.children];
  for (const old of shown.slice(0, Math.max(0, shown.length - TOAST_LIMIT))) old.remove();
  if (tone === "done" && action === null) {
    const arm = () => {
      item.dataset.timer = String(
        window.setTimeout(() => {
          if (item.matches?.(":hover, :focus-within")) arm();
          else dismiss();
        }, TOAST_MS),
      );
    };
    arm();
  }
  return item;
}

export function moreActions(label: string, items: readonly HTMLElement[]): HTMLElement {
  const summary = h("summary", { class: "more-toggle" }, pixelIcon("more"), h("span", {}, label));
  const menu = h("details", { class: "more-actions" }, summary, h("div", { class: "more-list" }, ...items));
  menu.addEventListener("keydown", (event) => {
    if ((event as KeyboardEvent).key !== "Escape" || menu.getAttribute("open") === null) return;
    menu.removeAttribute("open");
    summary.focus();
  });
  for (const item of items) item.addEventListener("click", () => menu.removeAttribute("open"));
  return menu;
}

export function switchNode(id: string, label: HTMLElement, input: HTMLInputElement): HTMLElement {
  input.setAttribute("id", id);
  input.type = "checkbox";
  input.setAttribute("role", "switch");
  return h("div", { class: "filter filter-switch" }, h("label", { class: "check", for: id }, input, label));
}

export function switchSetting(input: HTMLInputElement, label: string): HTMLElement {
  input.type = "checkbox";
  input.setAttribute("role", "switch");
  return h("div", { class: "switch-setting" }, h("div", { class: "switch-text" }, h("label", { for: input.id }, label)), input);
}

export function settingsSection(id: string, title: string, ...body: (HTMLElement | null)[]): HTMLElement {
  return h("section", { class: "settings-section", "aria-labelledby": id }, h("h2", { id, tabindex: -1 }, title), h("div", { class: "panel settings-body" }, ...body));
}
