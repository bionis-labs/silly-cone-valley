import { messageOf } from "../api.ts";
import { h } from "../dom.ts";
import { sizeText, urlWith, viewOf, viewWord, type ShareFile } from "../sharemodel.ts";
import { pixelIcon, toast } from "./ui.ts";

export type SaveFile = (file: ShareFile) => Promise<string>;

export const pageFrame = (file: ShareFile, name: string, title: string) =>
  h("iframe", { class: name, sandbox: "allow-scripts allow-forms allow-popups allow-modals", src: urlWith(file.url, "frame=1"), title, referrerpolicy: "no-referrer" });

export function openLightbox(pictures: readonly ShareFile[], at: number, opener: HTMLElement, save: SaveFile | null) {
  let index = Math.min(Math.max(at, 0), pictures.length - 1);
  const title = h("h2", { class: "lightbox-title", id: "lightbox-title", tabindex: -1 });
  const meta = h("p", { class: "lightbox-meta hint" });
  const picture = h("img", { class: "lightbox-image", alt: "" });
  const first = pictures[index];
  const web = viewOf(first) === "html" ? pageFrame(first, "lightbox-page", first.name) : null;
  const shut = h("button", { type: "button", class: "lightbox-close", "aria-label": web === null ? "Close the picture" : "Close the page" }, pixelIcon("close"));
  const keep = h("button", { type: "button", class: "lightbox-save" }, "Download");
  const link = h("a", { class: "link-button lightbox-save", download: "" }, "Download");
  const previous = h("button", { type: "button", class: "lightbox-step", "data-way": "previous", "aria-label": "Previous picture", "aria-keyshortcuts": "ArrowLeft" }, pixelIcon("play"));
  const next = h("button", { type: "button", class: "lightbox-step", "data-way": "next", "aria-label": "Next picture", "aria-keyshortcuts": "ArrowRight" }, pixelIcon("play"));
  const many = pictures.length > 1;
  const stage = h("div", { class: "lightbox-stage" }, many ? previous : null, web ?? picture, many ? next : null);
  const dialog = h("dialog", { class: "lightbox", "aria-labelledby": title.id }, h("div", { class: "lightbox-bar" }, h("div", { class: "lightbox-head" }, title, meta), save === null ? link : keep, shut), stage) as HTMLDialogElement;
  let saving = false;

  function paint() {
    const file = pictures[index];
    title.textContent = many ? `${file.name} (${index + 1} of ${pictures.length})` : file.name;
    meta.textContent = file.size > 0 ? `${viewWord(file)}, ${sizeText(file.size)}` : viewWord(file);
    if (web === null) picture.setAttribute("src", file.url);
    picture.setAttribute("alt", file.name);
    link.setAttribute("href", urlWith(file.url, "download=1"));
    link.setAttribute("download", file.name);
  }

  function go(by: number) {
    if (!many) return;
    index = (index + by + pictures.length) % pictures.length;
    paint();
  }

  async function download() {
    if (save === null || saving) return;
    saving = true;
    keep.setAttribute("aria-disabled", "true");
    const file = pictures[index];
    try {
      toast(`Saved ${await save(file)} to your Downloads folder.`);
    } catch (error) {
      toast(`Could not save ${file.name}. ${messageOf(error)}`, { tone: "problem" });
    }
    saving = false;
    keep.removeAttribute("aria-disabled");
  }

  previous.addEventListener("click", () => go(-1));
  next.addEventListener("click", () => go(1));
  keep.addEventListener("click", () => void download());
  shut.addEventListener("click", () => dialog.close());
  dialog.addEventListener("keydown", (event) => {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    go(event.key === "ArrowLeft" ? -1 : 1);
  });
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog || event.target === stage) dialog.close();
  });
  dialog.addEventListener("close", () => {
    window.setTimeout(() => {
      dialog.remove();
      if (opener.isConnected) opener.focus({ preventScroll: true });
    }, 0);
  });
  paint();
  document.body.append(dialog);
  dialog.showModal();
  title.focus({ preventScroll: true });
}
