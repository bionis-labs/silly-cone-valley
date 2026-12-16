import { fetchSharedText } from "../api.ts";
import { h } from "../dom.ts";
import { markdownBody } from "../markdown.ts";
import { linesOf, moreLabel, separatorOf, sizeText, tableRows, urlWith, viewOf, viewWord, type ShareFile } from "../sharemodel.ts";
import { formDialog } from "./formdialog.ts";
import { webLinks } from "./weblink.ts";

export function openFullSize(file: ShareFile, opener: HTMLElement) {
  const picture = h("img", { class: "share-full", src: file.url, alt: file.name });
  const frame = formDialog(`share-full-${file.n}`, file.name, true, picture, h("p", { class: "hint" }, `${viewWord(file)}, ${sizeText(file.size)}`));
  document.body.append(frame.dialog);
  frame.dialog.addEventListener("close", () => window.setTimeout(() => frame.dialog.remove(), 0));
  frame.open(opener, () => frame.dialog.querySelector<HTMLElement>("h2")?.focus());
}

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


export type FilePanel = { show(file: ShareFile, focusLabel?: string): Promise<void>; reset(): void };

function lead(file: ShareFile): HTMLElement {
  const view = viewOf(file);
  const caption = h("p", { class: "hint" }, `${file.name}, ${viewWord(file)}, ${sizeText(file.size)}`);
  if (view === "image" || view === "svg") {
    const zoom = h("button", { type: "button", class: "share-zoom", "aria-label": `Open ${file.name} full size` }, h("img", { class: "share-image", src: file.url, alt: file.name }));
    zoom.addEventListener("click", () => openFullSize(file, zoom));
    return h("div", {}, zoom, caption);
  }
  if (view === "file") {
    return h("div", { class: "share-file" }, h("p", { class: "card-title" }, file.name), caption, h("a", { class: "link-button", href: urlWith(file.url, "download=1"), download: file.name }, "Download"));
  }
  return caption;
}

export function createFilePanel(panel: HTMLElement): FilePanel {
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
      body.append(switcher);
    }
    panel.replaceChildren(lead(file), body);
    if (view === "html" && source === "preview") {
      body.append(h("iframe", { class: "share-frame", sandbox: "allow-scripts allow-forms allow-popups allow-modals", src: urlWith(file.url, "frame=1"), title: `Preview of ${file.name}`, referrerpolicy: "no-referrer" }));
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
        if (mine === loadId) panel.replaceChildren(lead(file), failure(file));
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
    reset() {
      source = "preview";
      loadId += 1;
      texts.clear();
    },
  };
}
