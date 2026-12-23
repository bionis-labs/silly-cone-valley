import { h, type Child } from "../dom.ts";
import { pixelDigits } from "../pixelsvg.ts";

export type HeadNumber = { readonly label: string; readonly value: number | null };

export type PageHeadOptions = {
  readonly title: string | null;
  readonly kind?: "page" | "record" | "name";
  readonly crumb?: readonly Child[];
  readonly purpose?: string | null;
  readonly numbers?: readonly (HeadNumber | string)[];
  readonly actions?: readonly Child[];
  readonly under?: readonly Child[];
};

export type PageHead = {
  readonly nodes: readonly HTMLElement[];
  readonly node: HTMLElement;
  readonly title: HTMLElement;
  readonly purpose: HTMLElement;
  readonly actions: HTMLElement;
  showNumbers(numbers: readonly HeadNumber[]): void;
};

const numberNode = ({ label, value }: HeadNumber, ticked = false): HTMLElement =>
  h(
    "div",
    { class: "page-number" },
    h("dt", {}, label),
    value === null
      ? h("dd", {}, h("span", { class: "px-number" }, "Not known yet"), h("span", { class: "page-number-wait", "aria-hidden": "true" }))
      : h("dd", { "data-tick": ticked }, h("span", { class: "px-number" }, String(value)), pixelDigits(value)),
  );

export const crumbLine = (...parts: readonly Child[]): HTMLElement => h("p", { class: "crumb" }, ...parts);

export function pageHead({ title, kind = "page", crumb, purpose, numbers = [], actions = [], under = [] }: PageHeadOptions): PageHead {
  const heading = h("h1", { tabindex: -1 }, title ?? "Loading…");
  const purposeLine = h("p", { class: "page-purpose", hidden: purpose === undefined }, purpose ?? "\u00a0");
  const list = h("dl", { class: "page-numbers", hidden: true });
  const actionRow = h("div", { class: "page-actions" }, ...actions);
  const node = h("header", { class: "page-head", "data-kind": kind }, h("div", { class: "page-head-text" }, heading, purposeLine, ...under), list, actionRow);
  let shown: readonly HeadNumber[] = [];

  function showNumbers(next: readonly HeadNumber[]) {
    if (JSON.stringify(next) === JSON.stringify(shown)) return;
    const before = new Map(shown.map(({ label, value }) => [label, value]));
    shown = next;
    list.replaceChildren(...next.map((number) => numberNode(number, (before.get(number.label) ?? number.value) !== number.value)));
    list.hidden = next.length === 0;
  }

  showNumbers(numbers.map((number) => (typeof number === "string" ? { label: number, value: null } : number)));
  return { nodes: crumb === undefined ? [node] : [crumbLine(...crumb), node], node, title: heading, purpose: purposeLine, actions: actionRow, showNumbers };
}

export type ScreenHead = { readonly node: HTMLElement; readonly title: HTMLElement };

export function screenHead({ title, back, action }: { title: string; back?: { to: string; href: string }; action?: HTMLElement }): ScreenHead {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, title);
  return {
    node: h("div", { class: "screen-head" }, back && h("a", { class: "mobile-back", href: back.href }, `Back to ${back.to}`), h("div", { class: "screen-line" }, heading, action)),
    title: heading,
  };
}
