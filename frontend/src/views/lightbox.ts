import { messageOf } from "../api.ts";
import { h } from "../dom.ts";
import { sizeText, urlWith, viewOf, viewWord, type ShareFile } from "../sharemodel.ts";
import { failure, frameOf, textOf } from "./filebody.ts";
import { pixelIcon, toast } from "./ui.ts";

export type SaveFile = (file: ShareFile) => Promise<string>;

export function openLightbox(files: readonly ShareFile[], at: number, opener: HTMLElement, save: SaveFile | null) {
  let index = Math.min(Math.max(at, 0), files.length - 1);
  const title = h("h2", { class: "lightbox-title", id: "lightbox-title", tabindex: -1 });
  const meta = h("p", { class: "lightbox-meta hint" });
  const picture = h("img", { class: "lightbox-image", alt: "" });
  const shut = h("button", { type: "button", class: "lightbox-close", "aria-label": "Close the file" }, pixelIcon("close"));
  const keep = h("button", { type: "button", class: "lightbox-save" }, "Download");
  const link = h("a", { class: "link-button lightbox-save", download: "" }, "Download");
  const previous = h("button", { type: "button", class: "lightbox-step", "data-way": "previous", "aria-label": "Previous file", "aria-keyshortcuts": "ArrowLeft" }, pixelIcon("play"));
  const next = h("button", { type: "button", class: "lightbox-step", "data-way": "next", "aria-label": "Next file", "aria-keyshortcuts": "ArrowRight" }, pixelIcon("play"));
  const many = files.length > 1;
  let shown: HTMLElement = picture;
  const stage = h("div", { class: "lightbox-stage" }, many ? previous : null, picture, many ? next : null);
  const dialog = h("dialog", { class: "lightbox", "aria-labelledby": title.id }, h("div", { class: "lightbox-bar" }, h("div", { class: "lightbox-head" }, title, meta), save === null ? link : keep, shut), stage) as HTMLDialogElement;
  let saving = false;

  function contentOf(file: ShareFile): HTMLElement {
    const view = viewOf(file);
    if (view === "image" || view === "svg") {
      picture.setAttribute("src", file.url);
      picture.setAttribute("alt", file.name);
      return picture;
    }
    const frame = frameOf(file, "lightbox-page");
    if (frame !== null) return frame;
    const text = h("div", { class: "lightbox-text", ...(view === "markdown" ? { tabindex: 0, role: "region", "aria-label": file.name } : {}) }, h("p", { class: "hint", role: "status" }, "Loading…"));
    void textOf(file).then((body) => text.replaceChildren(body), () => text.replaceChildren(failure(file)));
    return text;
  }

  function paint() {
    const file = files[index];
    title.textContent = many ? `${file.name} (${index + 1} of ${files.length})` : file.name;
    meta.textContent = file.size > 0 ? `${viewWord(file)}, ${sizeText(file.size)}` : viewWord(file);
    const content = contentOf(file);
    if (content !== shown) shown.replaceWith(content);
    shown = content;
    link.setAttribute("href", urlWith(file.url, "download=1"));
    link.setAttribute("download", file.name);
  }

  function go(by: number) {
    if (!many) return;
    index = (index + by + files.length) % files.length;
    paint();
  }

  async function download() {
    if (save === null || saving) return;
    saving = true;
    keep.setAttribute("aria-disabled", "true");
    const file = files[index];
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
    if (shown.contains(event.target as Node) && shown.scrollWidth > shown.clientWidth) return;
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
