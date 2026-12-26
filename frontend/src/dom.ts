import { markArrivals } from "./arrivals.ts";
import { focusKeys } from "./focuskey.ts";
import type { PixelIcon } from "./pixelart.ts";
import { pixelIcon } from "./pixelsvg.ts";

export type Child = Node | string | null | undefined | false;
type Props = Record<string, string | boolean | number | EventListener | undefined>;

export const sendsOnEnter = (event: KeyboardEvent): boolean => event.key === "Enter" && !event.shiftKey && !event.altKey && !event.isComposing;

export function h<K extends keyof HTMLElementTagNameMap>(tag: K, props: Props = {}, ...children: Child[]): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  for (const [name, value] of Object.entries(props)) {
    if (value === undefined || value === false) continue;
    if (name === "class") node.className = String(value);
    else if (name.startsWith("on") && typeof value === "function") node.addEventListener(name.slice(2), value);
    else if (value === true) node.setAttribute(name, "");
    else node.setAttribute(name, String(value));
  }
  node.append(...children.filter((child): child is Node | string => child !== null && child !== undefined && child !== false));
  return node;
}

export function bdi(text: string): HTMLElement {
  return h("bdi", {}, text);
}

export const pathText = (path: string): (Node | string)[] => path.split(/(?<=\/)/).flatMap((part, index) => (index === 0 ? [part] : [h("wbr"), part]));

export const partNode = (part: { kind: "app" | "model"; text: string }): Node | string => (part.kind === "model" ? bdi(part.text) : part.text);

export function chip(text: string, tone: string): HTMLElement {
  return h("span", { class: "chip", "data-tone": tone }, text);
}

export function clippedChip(text: string, tone: string): HTMLElement {
  return h("span", { class: "chip chip-clip", "data-tone": tone, title: text }, h("span", { class: "chip-text" }, text));
}

export function iconButton(icon: PixelIcon, label: string, className = ""): HTMLButtonElement {
  return h("button", { type: "button", class: `icon ${className}`.trim(), "aria-label": label }, pixelIcon(icon));
}

export function iconChip(icon: PixelIcon, text: string, tone: string): HTMLElement {
  return h("span", { class: "chip", "data-tone": tone }, pixelIcon(icon), text);
}

const SVG_NS = "http://www.w3.org/2000/svg";

export function glyph(path: string): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("class", "glyph");
  svg.setAttribute("viewBox", "0 0 16 16");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  const shape = document.createElementNS(SVG_NS, "path");
  shape.setAttribute("d", path);
  svg.append(shape);
  return svg;
}

export function fillSelect(select: HTMLSelectElement, options: { value: string; label: string }[]) {
  const key = JSON.stringify(options);
  if (key === select.dataset.shown) return;
  select.dataset.shown = key;
  const chosen = select.value;
  select.replaceChildren(...options.map(({ value, label }) => h("option", { value }, label)));
  if (chosen) select.value = chosen;
}

export const isShown = (element: HTMLElement): boolean => element.isConnected && (element.checkVisibility?.() ?? element.closest("[hidden]") === null);

export function announce(text: string) {
  const region = document.getElementById("announce");
  if (!region) return;
  region.textContent = "";
  window.setTimeout(() => {
    region.textContent = text;
  }, 50);
}

const focusable = "a[href], button, input, textarea, select, [role=\"group\"][tabindex=\"-1\"]";

function targetsOf(root: HTMLElement): { el: HTMLElement; key: string }[] {
  const els = [...root.querySelectorAll<HTMLElement>(focusable)];
  const keys = focusKeys(els.map((el) => ({ id: el.id, href: el.getAttribute("href"), text: el.textContent ?? "" })));
  return els.map((el, i) => ({ el, key: keys[i] }));
}

function holdScroll(from: Element): () => void {
  const held: [Element, number][] = [];
  for (let node: Element | null = from; node !== null; node = node.parentElement) if (node.scrollTop > 0) held.push([node, node.scrollTop]);
  const page = document.scrollingElement;
  if (page && page.scrollTop > 0 && !held.some(([node]) => node === page)) held.push([page, page.scrollTop]);
  return () => {
    for (const [node, top] of held) if (node.scrollTop !== top) node.scrollTop = top;
  };
}

export function swapChildren(parent: Element, next: readonly Element[]) {
  const wanted = new Set(next);
  for (const child of [...parent.children]) if (!wanted.has(child)) child.remove();
  next.forEach((node, at) => {
    if (parent.children[at] !== node) parent.insertBefore(node, parent.children[at] ?? null);
  });
}

export function keepFocus(root: HTMLElement, update: () => void) {
  const active = document.activeElement;
  const key = active && active !== root && root.contains(active) ? (targetsOf(root).find(({ el }) => el === active)?.key ?? "") : "";
  const restoreScroll = holdScroll(root);
  update();
  restoreScroll();
  markArrivals(root, performance.now());
  if (key === "") return;
  targetsOf(root).find((target) => target.key === key)?.el.focus({ preventScroll: true });
}

export function persistentAlert(host: HTMLElement): (text: string) => void {
  const node = h("p", { class: "field-error", role: "alert", hidden: true });
  host.append(node);
  return (text) => {
    if (node.textContent === text) return;
    node.textContent = text;
    node.hidden = text === "";
  };
}

export function settleFocus(heading: HTMLElement | null | undefined, page: HTMLElement) {
  const active = document.activeElement;
  if (active !== null && active !== page && page.contains(active)) return;
  heading?.focus({ preventScroll: true });
}

export const focusedElement = (): HTMLElement | null => document.activeElement as HTMLElement | null;
