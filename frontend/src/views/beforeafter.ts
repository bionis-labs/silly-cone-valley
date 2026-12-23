import { saveShareFile } from "../api.ts";
import { bdi, h, swapChildren } from "../dom.ts";
import { newestPairs, pairsForCard, pairsOf, urlWith, type Share, type ShareFile, type SharePair, type Side, type TaskPair } from "../sharemodel.ts";
import type { Store } from "../store.ts";
import { openLightbox, type SaveFile } from "./lightbox.ts";

export type PairOptions = { save?: SaveFile | null; around?: (size: () => void, figure: HTMLElement) => void };

const SHAPE_SLACK = 0.02;
const START = 50;
const words: Record<Side, string> = { before: "Before", after: "After" };
let made = 0;

export function beforeAfter(pair: SharePair, { save = null, around = (size) => size() }: PairOptions = {}): HTMLElement {
  made += 1;
  const id = `ba-${made}`;
  const sides: Side[] = ["before", "after"];
  const picture = (side: Side) => h("img", { loading: "lazy", src: pair[side].url, alt: `${words[side]}: ${pair.label}` });
  const pictures = { before: picture("before"), after: picture("after") };
  const line = h("span", { class: "ba-line", "aria-hidden": "true" });
  const range = h("input", { type: "range", class: "ba-range", id: `${id}-range`, min: 0, max: 100, step: 1, "aria-label": `${pair.label}, before and after` });
  const frame = h("div", { class: "ba-frame" }, ...sides.map((side) => h("div", { class: "ba-side", "data-side": side }, pictures[side], h("div", { class: "ba-part" }, h("span", { class: "ba-word" }, words[side])))), line, range);
  const opener = (side: Side, at: number): HTMLButtonElement => {
    const button = h("button", { type: "button", class: "quiet", id: `${id}-${side}`, "aria-label": `Open the ${side} picture full size: ${pair.label}` }, `Open the ${side} picture`);
    button.addEventListener("click", () => openLightbox([pair.before, pair.after], at, button, save));
    return button;
  };
  const buttons = { before: opener("before", 0), after: opener("after", 1) };
  const caption = h("figcaption", { class: "ba-caption" }, h("span", { class: "ba-label" }, bdi(pair.label)), h("div", { class: "ba-actions" }, buttons.before, buttons.after));
  const figure = h("figure", { class: "ba" }, frame, caption);

  const wipe = () => {
    frame.style.setProperty("--wipe", `${range.value}%`);
    range.setAttribute("aria-valuetext", `${range.value}% before`);
  };
  range.value = String(START);
  range.addEventListener("input", wipe);
  let held = range.value;
  range.addEventListener("pointerdown", () => (held = range.value));
  range.addEventListener("pointercancel", () => {
    range.value = held;
    wipe();
  });
  wipe();

  const read = new Set<Side>();
  const size = () => {
    const { before, after } = pictures;
    const ratio = before.naturalWidth / before.naturalHeight;
    const apart = Math.abs(ratio / (after.naturalWidth / after.naturalHeight) - 1) > SHAPE_SLACK;
    if (apart) {
      line.remove();
      range.remove();
    }
    for (const img of [before, after]) {
      img.parentElement!.style.setProperty("--natural", `${img.naturalWidth}px`);
      img.parentElement!.style.setProperty("--ratio", String(img.naturalWidth / img.naturalHeight));
    }
    figure.style.setProperty("--natural", `${Math.min(before.naturalWidth, after.naturalWidth)}px`);
    figure.style.setProperty("--ratio", String(ratio));
    figure.setAttribute("data-shape", apart ? "apart" : "one");
  };

  const failed = (side: Side, file: ShareFile) => {
    buttons[side].remove();
    frame.remove();
    figure.insertBefore(
      h("p", { class: "field-error", role: "alert" }, `The ${side} picture could not be read. `, h("a", { href: urlWith(file.url, "download=1"), download: file.name, "aria-label": `Download the ${side} picture: ${pair.label}` }, "Download")),
      caption,
    );
  };

  for (const side of sides) {
    pictures[side].addEventListener("load", () => {
      read.add(side);
      if (read.size === sides.length && frame.parentElement !== null) around(size, figure);
    });
    pictures[side].addEventListener("error", () => around(() => failed(side, pair[side]), figure));
  }
  return figure;
}

export type Sliders = {
  set(share: Share, without?: readonly string[]): HTMLElement;
  line(share: Share, who: string, attributes: Record<string, string>, head: () => HTMLElement[]): HTMLElement;
};

export function keepSliders(optionsOf: (share: Share) => PairOptions): Sliders {
  const sets = new Map<string, HTMLElement>();
  const nodes = new Map<string, HTMLElement>();
  const lines = new Map<string, { node: HTMLElement; who: string }>();
  const set = (share: Share, without: readonly string[] = []): HTMLElement => {
    const kept = sets.get(share.id) ?? h("div", { class: "ba-set" });
    sets.set(share.id, kept);
    const wanted = pairsOf(share).filter((pair) => !without.includes(pair.before.url));
    swapChildren(
      kept,
      wanted.map((pair) => {
        const node = nodes.get(pair.before.url) ?? beforeAfter(pair, optionsOf(share));
        nodes.set(pair.before.url, node);
        return node;
      }),
    );
    return kept;
  };
  return {
    set,
    line(share, who, attributes, head) {
      const known = lines.get(share.id);
      if (known?.who === who) return known.node;
      const node = known?.node ?? h("li", attributes);
      swapChildren(node, [...head(), ...(pairsOf(share).length > 0 ? [set(share)] : [])]);
      lines.set(share.id, { node, who });
      return node;
    },
  };
}

export function holdBelow(block: HTMLElement, change: () => void, opening = false) {
  if (opening && window.scrollY === 0) return change();
  const stood = !block.hidden;
  const row = block.nextElementSibling;
  const before = row?.getBoundingClientRect();
  change();
  if (!row || !before || (!stood && block.hidden) || before.bottom <= 0 || before.top >= window.innerHeight) return;
  const moved = row.getBoundingClientRect().top - before.top;
  if (moved !== 0) window.scrollBy(0, moved);
}

export type CardTask = { id: string; link?: { title: string; href: string } };

export type CardPairs = { node: HTMLElement; show(tasks: readonly CardTask[]): void; stop(): void };

export function createCardPairs(store: Store, phone: boolean, beside: (onCard: readonly string[], arrived: boolean) => void = () => {}): CardPairs {
  const items = new Map<string, HTMLElement>();
  const list = h("ul", { class: "ba-card-list" });
  const more = h("button", { type: "button", class: "quiet ba-more", id: "ba-more" });
  const node = h("section", { class: "ba-card", "aria-label": "Before and after", hidden: true }, h(phone ? "h2" : "h3", {}, "Before and after"), list);
  let tasks: readonly CardTask[] = [];
  let opened = false;
  let painted = store.shares;
  let listed = store.sharesListed;

  const itemOf = ({ taskId, shareId, pair }: TaskPair, arrived: boolean, asked: boolean) => {
    const known = items.get(pair.before.url);
    if (known !== undefined) return known;
    const task = tasks.find((candidate) => candidate.id === taskId)!;
    const link = task.link === undefined ? null : h("a", { class: "row-title ba-task", id: `ba-task-${task.id}`, href: task.link.href }, task.link.title);
    const slider = beforeAfter(pair, { save: phone ? null : (file) => saveShareFile(shareId, file.n), around: asked ? undefined : (change) => holdBelow(node, change, !arrived) });
    const item = h("li", {}, link, slider);
    items.set(pair.before.url, item);
    return item;
  };

  const paint = (arrived = false, asked = false) => {
    painted = store.shares;
    const ids = tasks.map((task) => task.id);
    const found = newestPairs(store.shares, ids);
    const card = pairsForCard(store.shares, ids);
    const shown = opened ? found : card.shown;
    const moreFocused = document.activeElement === more;
    swapChildren(list, shown.map((pair) => itemOf(pair, arrived, asked)));
    if (opened || card.more === 0) {
      more.remove();
      const last = list.children[shown.length - 1];
      if (moreFocused && !asked) (last?.querySelector<HTMLElement>("a") ?? last?.querySelector<HTMLElement>("input"))?.focus();
    } else {
      more.textContent = `Show ${card.more} more`;
      if (more.parentElement !== node) node.append(more);
    }
    node.hidden = shown.length === 0;
    for (const key of items.keys()) if (!found.some(({ pair }) => pair.before.url === key)) items.delete(key);
    beside(shown.map(({ pair }) => pair.before.url), arrived);
  };

  more.addEventListener("click", () => {
    opened = true;
    const before = list.children.length;
    paint(false, true);
    list.children[before]?.querySelector<HTMLElement>("a")?.focus();
  });

  return {
    node,
    show(next) {
      tasks = next;
      paint();
    },
    stop: store.subscribe(() => {
      if (store.shares === painted) return;
      const arrived = listed;
      listed = store.sharesListed;
      holdBelow(node, () => paint(arrived), !arrived);
    }),
  };
}
