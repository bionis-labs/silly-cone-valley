import { fetchSharedText } from "../api.ts";
import { h } from "../dom.ts";
import { markdownBody } from "../markdown.ts";
import { linesOf, moreLabel, separatorOf, sizeText, tableRows, urlWith, viewOf, viewWord, type ShareFile } from "../sharemodel.ts";
import { openLightbox, pageFrame, type SaveFile } from "./lightbox.ts";
import { pixelIcon } from "./ui.ts";
import { webLinks } from "./weblink.ts";

const failure = (file: ShareFile) => h("p", { class: "field-error", role: "alert" }, "This file could not be read. ", h("a", { href: urlWith(file.url, "download=1"), download: file.name }, "Download it instead"), ".");

function textBlock(file: ShareFile, source: string, table: boolean): HTMLElement {
  let all = false;
  const body = h("div", { class: "share-text" });
  const more = h("button", { type: "button", class: "quiet share-more" });
  let view: HTMLElement = body;
  const paint = () => {
    const excerpt = linesOf(source, all);
    view = table
      ? (() => {
          const { head, body: rows } = tableRows(excerpt.lines, separatorOf(file.name));
          return h(
            "div",
            { class: "md-table", tabindex: 0, role: "region", "aria-label": `${file.name}, table` },
            h("table", {}, h("thead", {}, h("tr", {}, ...head.map((cell) => h("th", { scope: "col" }, cell)))), h("tbody", {}, ...rows.map((row) => h("tr", {}, ...row.map((cell) => h("td", {}, cell)))))),
          );
        })()
      : h("pre", { class: "share-pre", tabindex: 0, role: "region", "aria-label": file.name }, excerpt.lines.join("\n"));
    const hidden = excerpt.total > excerpt.lines.length;
    more.hidden = all || !hidden;
    more.textContent = moreLabel(excerpt.total);
    body.replaceChildren(view, ...(excerpt.cut && all ? [h("p", { class: "hint" }, "The rest of this file is not shown. ", h("a", { href: urlWith(file.url, "download=1"), download: file.name }, "Download it"), " to read it all.")] : []));
  };
  more.addEventListener("click", () => {
    all = true;
    paint();
    more.hidden = true;
    view.focus({ preventScroll: true });
  });
  paint();
  return h("div", {}, body, more);
}


export type Gallery = { pictures: readonly ShareFile[]; save: SaveFile | null };
export type FilePanel = { show(file: ShareFile, focusLabel?: string): Promise<void>; leave(): void; reset(): void };

const alone = (file: ShareFile): Gallery => ({ pictures: [file], save: null });

function lead(file: ShareFile, galleryOf: (file: ShareFile) => Gallery): HTMLElement {
  const view = viewOf(file);
  const caption = h("p", { class: "hint" }, `${file.name}, ${viewWord(file)}, ${sizeText(file.size)}`);
  if (view === "image" || view === "svg") {
    const zoom = h("button", { type: "button", class: "share-zoom", "aria-label": `Open ${file.name} full size` }, h("img", { class: "share-image", src: file.url, alt: file.name }));
    zoom.addEventListener("click", () => {
      const { pictures, save } = galleryOf(file);
      openLightbox(pictures, Math.max(0, pictures.findIndex((picture) => picture.n === file.n)), zoom, save);
    });
    return h("div", {}, zoom, caption);
  }
  if (view === "file") {
    return h("div", { class: "share-file" }, h("p", { class: "card-title" }, file.name), caption, h("a", { class: "link-button", href: urlWith(file.url, "download=1"), download: file.name }, "Download"));
  }
  return caption;
}

export function createFilePanel(panel: HTMLElement, galleryOf: (file: ShareFile) => Gallery = alone): FilePanel {
  let source: "preview" | "source" = "preview";
  let loadId = 0;
  const texts = new Map<string, string>();

  async function fill(file: ShareFile, mine: number) {
    const view = viewOf(file);
    const body = h("div", { class: "share-body" });
    if (view === "html") {
      const switcher = h("div", { class: "share-switch", role: "group", "aria-label": "How to show this page" });
      for (const [mode, label] of [["preview", "Preview"], ["source", "Show source"]] as const) {
        const choice = h("button", { type: "button", class: "quiet", "aria-pressed": String(source === mode) }, label);
        choice.addEventListener("click", () => {
          source = mode;
          void show(file, choice.textContent ?? "");
        });
        switcher.append(choice);
      }
      const tools = h("div", { class: "share-tools" }, switcher);
      if (source === "preview") {
        const expand = h("button", { type: "button", class: "quiet share-expand", "aria-label": `Open ${file.name} full screen`, title: "Open full screen" }, pixelIcon("openOut"));
        expand.addEventListener("click", () => openLightbox([file], 0, expand, galleryOf(file).save));
        tools.append(expand);
      }
      body.append(tools);
    }
    panel.replaceChildren(lead(file, galleryOf), body);
    if (view === "html" && source === "preview") {
      body.append(pageFrame(file, "share-frame", `Preview of ${file.name}`));
      return;
    }
    if (view === "pdf") {
      body.append(h("iframe", { class: "share-frame share-pdf", src: file.url, title: `${file.name}, PDF`, referrerpolicy: "no-referrer" }));
      return;
    }
    if (view === "image" || view === "svg" || view === "file") return;
    let loaded = texts.get(file.url);
    if (loaded === undefined) {
      const wait = h("p", { class: "hint", role: "status" }, "Loading…");
      body.append(wait);
      try {
        loaded = await fetchSharedText(file.url);
        texts.set(file.url, loaded);
      } catch {
        if (mine === loadId) panel.replaceChildren(lead(file, galleryOf), failure(file));
        return;
      }
      if (mine !== loadId) return;
      wait.remove();
    }
    body.append(view === "markdown" ? markdownBody(loaded, "md share-md", { link: webLinks }) : textBlock(file, loaded, view === "table"));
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
