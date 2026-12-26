import { h } from "../dom.ts";

const LONG = 1200;
const LONG_LINES = 16;
const opened = new Set<string>();
let made = 0;

export function longText(className: string, text: string): HTMLElement {
  if (text.length <= LONG && text.split("\n").length <= LONG_LINES) return h("p", { class: className }, text);
  const words = h("p", { class: className, id: `long-text-${++made}` }, text);
  const toggle = h("button", { type: "button", class: "quiet", "aria-controls": words.id });
  const node = h("div", { class: "long-text" }, words, toggle);
  const show = () => {
    const open = opened.has(text);
    node.setAttribute("data-open", String(open));
    toggle.setAttribute("aria-expanded", String(open));
    toggle.textContent = open ? "Show less" : "Show all";
  };
  toggle.addEventListener("click", () => {
    if (!opened.delete(text)) opened.add(text);
    show();
    if (!opened.has(text)) node.scrollIntoView?.({ block: "nearest" });
  });
  show();
  return node;
}
