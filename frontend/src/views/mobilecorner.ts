import { h } from "../dom.ts";
import type { PixelIcon } from "../pixelart.ts";
import { pixelIcon } from "../pixelsvg.ts";

export function cornerButton(icon: PixelIcon, label: string, id: string, quiet = false): HTMLButtonElement {
  return h("button", { type: "button", id, class: quiet ? "mobile-corner quiet" : "mobile-corner", "aria-label": label, title: label }, pixelIcon(icon));
}

export function cornerLink(icon: PixelIcon, label: string, href: string): HTMLAnchorElement {
  return h("a", { class: "link-button quiet mobile-corner", href, "aria-label": label, title: label }, pixelIcon(icon));
}
