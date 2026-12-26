import { fetchSharedText } from "../api.ts";
import { h } from "../dom.ts";
import { markdownBody } from "../markdown.ts";
import { linesOf, moreLabel, separatorOf, tableRows, urlWith, viewOf, type ShareFile } from "../sharemodel.ts";
import { webLinks } from "./weblink.ts";

export const failure = (file: ShareFile) => h("p", { class: "field-error", role: "alert" }, "This file could not be read. ", h("a", { href: urlWith(file.url, "download=1"), download: file.name }, "Download it instead"), ".");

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

export function frameOf(file: ShareFile, name: string): HTMLElement | null {
  const view = viewOf(file);
  if (view === "html") return h("iframe", { class: name, sandbox: "allow-scripts allow-forms allow-popups allow-modals", src: urlWith(file.url, "frame=1"), title: `Preview of ${file.name}`, referrerpolicy: "no-referrer" });
  if (view === "pdf") return h("iframe", { class: name, src: file.url, title: `${file.name}, PDF`, referrerpolicy: "no-referrer" });
  return null;
}

export async function textOf(file: ShareFile, texts = new Map<string, string>()): Promise<HTMLElement> {
  const loaded = texts.get(file.url) ?? (await fetchSharedText(file.url));
  texts.set(file.url, loaded);
  const view = viewOf(file);
  return view === "markdown" ? markdownBody(loaded, "md share-md", { link: webLinks }) : textBlock(file, loaded, view === "table");
}
