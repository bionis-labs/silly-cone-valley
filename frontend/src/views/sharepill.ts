import { bdi, h } from "../dom.ts";
import { pillLabel, pillMeta, thumbnailOf, type Share } from "../sharemodel.ts";
import { pixelIcon } from "./ui.ts";

export function sharePill(share: Share, who: string, open: (share: Share) => void): HTMLButtonElement {
  const picture = thumbnailOf(share);
  const mark = picture ? h("img", { class: "share-thumb", src: picture.url, alt: "", loading: "lazy" }) : h("span", { class: "share-icon", "aria-hidden": "true" }, pixelIcon("records"));
  const pill = h("button", { type: "button", class: "share-pill", "aria-label": pillLabel(share, who) }, mark, h("span", { class: "share-pill-text" }, h("span", { class: "share-pill-title" }, bdi(share.title)), h("span", { class: "share-pill-meta" }, pillMeta(share))));
  pill.addEventListener("click", () => open(share));
  return pill;
}

export function openerOf(root: HTMLElement, shareId: string): HTMLElement | null {
  const line = [...root.querySelectorAll<HTMLElement>("[data-share]")].find((node) => node.getAttribute("data-share") === shareId);
  return line === undefined ? null : (line.querySelector<HTMLElement>("button") ?? line);
}
