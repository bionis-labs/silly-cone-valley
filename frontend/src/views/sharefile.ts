import { h } from "../dom.ts";
import { readable, sizeText, urlWith, viewOf, viewWord, type ShareFile } from "../sharemodel.ts";
import { failure, frameOf, textOf } from "./filebody.ts";
import { openLightbox, type SaveFile } from "./lightbox.ts";
import { pixelIcon } from "./ui.ts";

export type Gallery = { files: readonly ShareFile[]; save: SaveFile | null };
export type FilePanel = { show(file: ShareFile, focusLabel?: string): Promise<void>; leave(): void; reset(): void };

const alone = (file: ShareFile): Gallery => ({ files: [file], save: null });

export function createFilePanel(panel: HTMLElement, galleryOf: (file: ShareFile) => Gallery = alone): FilePanel {
  let source: "preview" | "source" = "preview";
  let loadId = 0;
  const texts = new Map<string, string>();

  function enlarge(file: ShareFile, opener: HTMLElement) {
    const { files, save } = galleryOf(file);
    openLightbox(files, Math.max(0, files.findIndex((other) => other.n === file.n)), opener, save);
  }

  function expand(file: ShareFile): HTMLElement {
    const button = h("button", { type: "button", class: "quiet share-expand", "aria-label": `Open ${file.name} full screen`, title: "Open full screen" }, pixelIcon("openOut"));
    button.addEventListener("click", () => enlarge(file, button));
    return button;
  }

  function lead(file: ShareFile): HTMLElement {
    const view = viewOf(file);
    const caption = h("p", { class: "hint" }, `${file.name}, ${viewWord(file)}, ${sizeText(file.size)}`);
    if (view === "image" || view === "svg") {
      const zoom = h("button", { type: "button", class: "share-zoom", "aria-label": `Open ${file.name} full size` }, h("img", { class: "share-image", src: file.url, alt: file.name }));
      zoom.addEventListener("click", () => enlarge(file, zoom));
      return h("div", {}, zoom, caption);
    }
    if (view === "file") {
      return h("div", { class: "share-file" }, h("p", { class: "card-title" }, file.name), caption, h("a", { class: "link-button", href: urlWith(file.url, "download=1"), download: file.name }, "Download"));
    }
    return view === "html" ? caption : h("div", { class: "share-tools" }, caption, expand(file));
  }

  function switcher(file: ShareFile): HTMLElement {
    const choices = h("div", { class: "share-switch", role: "group", "aria-label": "How to show this page" });
    for (const [mode, label] of [["preview", "Preview"], ["source", "Show source"]] as const) {
      const choice = h("button", { type: "button", class: "quiet", "aria-pressed": String(source === mode) }, label);
      choice.addEventListener("click", () => {
        source = mode;
        void show(file, label);
      });
      choices.append(choice);
    }
    return h("div", { class: "share-tools" }, choices, source === "preview" ? expand(file) : null);
  }

  async function fill(file: ShareFile, mine: number) {
    const view = viewOf(file);
    const body = h("div", { class: "share-body" }, view === "html" ? (readable(file) ? switcher(file) : h("div", { class: "share-tools" }, expand(file))) : null);
    panel.replaceChildren(lead(file), body);
    if (view === "image" || view === "svg" || view === "file") return;
    const frame = view === "html" && source === "source" && readable(file) ? null : frameOf(file, "share-frame");
    if (frame !== null) return body.append(frame);
    const wait = h("p", { class: "hint", role: "status" }, "Loading…");
    if (!texts.has(file.url)) body.append(wait);
    try {
      const text = await textOf(file, texts);
      if (mine !== loadId) return;
      wait.remove();
      body.append(text);
    } catch {
      if (mine === loadId) panel.replaceChildren(lead(file), failure(file));
    }
  }

  async function show(file: ShareFile, focusLabel = "") {
    loadId += 1;
    await fill(file, loadId);
    if (focusLabel !== "") [...panel.querySelectorAll<HTMLElement>(".share-switch button")].find((button) => button.textContent === focusLabel)?.focus({ preventScroll: true });
  }

  return {
    show,
    leave() {
      loadId += 1;
    },
    reset() {
      source = "preview";
      loadId += 1;
      texts.clear();
    },
  };
}
