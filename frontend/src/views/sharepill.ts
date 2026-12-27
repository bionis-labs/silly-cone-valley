import { bdi, h } from "../dom.ts";
import { pillLabel, pillMeta, plainFilesOf, sizeText, thumbnailOf, urlWith, viewOf, viewWord, type Share, type ShareFile } from "../sharemodel.ts";
import { openLightbox } from "./lightbox.ts";
import { pixelIcon } from "./ui.ts";

export function sharePill(share: Share, who: string, open: (share: Share) => void): HTMLButtonElement {
  const picture = thumbnailOf(share);
  const mark = picture ? h("img", { class: "share-thumb", src: picture.url, alt: "", loading: "lazy" }) : h("span", { class: "share-icon", "aria-hidden": "true" }, pixelIcon("records"));
  const pill = h("button", { type: "button", class: "share-pill", "aria-label": pillLabel(share, who) }, mark, h("span", { class: "share-pill-text" }, h("span", { class: "share-pill-title" }, bdi(share.title)), h("span", { class: "share-pill-meta" }, pillMeta(share))));
  pill.addEventListener("click", () => open(share));
  return pill;
}

const isPicture = (file: ShareFile): boolean => viewOf(file) === "image" || viewOf(file) === "svg";
const phoneShows = (file: ShareFile): boolean => viewOf(file) !== "file" && viewOf(file) !== "pdf";

export function phoneFiles(share: Share): HTMLElement[] {
  const files = plainFilesOf(share);
  const shown = files.filter(phoneShows);
  const opens = (file: ShareFile, button: HTMLButtonElement): HTMLButtonElement => {
    button.addEventListener("click", () => openLightbox(shown, shown.indexOf(file), button, null));
    return button;
  };
  const face = (file: ShareFile): HTMLElement[] => [
    h("span", { class: "share-icon", "aria-hidden": "true" }, pixelIcon("records")),
    h("span", { class: "share-pill-text" }, h("span", { class: "share-pill-title" }, bdi(file.name)), h("span", { class: "share-pill-meta" }, `${viewWord(file)}, ${sizeText(file.size)}`)),
  ];
  const pictures = files.filter(isPicture).map((file) => opens(file, h("button", { type: "button", class: "share-picture", "aria-label": `Open ${file.name} full size` }, h("img", { src: file.url, alt: "", loading: "lazy" }))));
  const rows = files.filter((file) => !isPicture(file)).map((file) => (phoneShows(file) ? opens(file, h("button", { type: "button", class: "share-pill" }, ...face(file))) : h("a", { class: "link-button quiet share-pill", href: urlWith(file.url, "download=1"), download: file.name }, ...face(file))));
  return [
    ...(pictures.length === 0 ? [] : [h("div", { class: "share-pictures", "data-one": pictures.length === 1 }, ...pictures)]),
    ...(rows.length === 0 ? [] : [h("div", { class: "share-rows" }, ...rows)]),
  ];
}

export function openerOf(root: HTMLElement, shareId: string): HTMLElement | null {
  const line = [...root.querySelectorAll<HTMLElement>("[data-share]")].find((node) => node.getAttribute("data-share") === shareId);
  return line === undefined ? null : (line.querySelector<HTMLElement>("button") ?? line);
}
