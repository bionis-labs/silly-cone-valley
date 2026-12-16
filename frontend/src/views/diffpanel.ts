import type { Review, Task } from "../api.ts";
import { h } from "../dom.ts";
import { redlineOf, type DiffMode, type DiffText, type RedlineBlock, type RedlineFile, type RedlineRow } from "../redlinemodel.ts";
import type { Piece } from "../worddiff.ts";
import { fileList } from "./shared.ts";
import { sectionHead } from "./ui.ts";

const hidden = (text: string) => h("span", { class: "visually-hidden" }, text);

function pieceNode(piece: Piece): Node | string {
  if (piece.mark === "same") return piece.text;
  if (piece.mark === "add") return h("ins", {}, hidden(" added: "), piece.text, hidden(" end added "));
  return h("del", {}, hidden(" removed: "), piece.text, hidden(" end removed "));
}

const blankSpoken: Record<string, string> = { added: " blank line added ", removed: " blank line removed ", changed: " blank line " };

function rowNode(row: RedlineRow): HTMLElement {
  const blank = row.pieces.length === 0;
  const node = h("p", { class: blank ? "rl rl-blank" : "rl", "data-change": row.change });
  if (blank && row.change !== "none") node.append(hidden(blankSpoken[row.change]));
  for (const piece of row.pieces) node.append(pieceNode(piece));
  if (row.note) node.append(h("span", { class: "rl-note" }, row.note));
  return node;
}

function blockNode(block: RedlineBlock): HTMLElement {
  if (block.kind === "gap") return h("p", { class: "rl-gap" }, `${block.hidden} unchanged ${block.hidden === 1 ? "line" : "lines"} not shown`);
  const node = h("div", { class: "rl-rows" });
  for (const row of block.rows) node.append(rowNode(row));
  return node;
}

function statusNote(file: RedlineFile): string {
  if (file.status === "added") return "New file";
  if (file.status === "deleted") return "Deleted file";
  return file.blocks.length === 0 ? "No lines changed" : "";
}

function fileNode(file: RedlineFile): HTMLElement {
  const note = statusNote(file);
  const node = h("div", { class: "redline-file" }, h("h3", { class: "mono" }, file.path || "Changed text"));
  if (note) node.append(h("p", { class: "row-meta" }, note));
  for (const block of file.blocks) node.append(blockNode(block));
  return node;
}

function redlineView(files: RedlineFile[]): HTMLElement {
  const node = h("div", { class: "redline" });
  for (const file of files) node.append(fileNode(file));
  return node;
}

function switcher(mode: DiffMode, choose: (mode: DiffMode) => void): HTMLElement {
  const button = (value: DiffMode, label: string) =>
    h("button", { type: "button", id: `diff-mode-${value}`, "aria-pressed": String(mode === value), onclick: () => choose(value) }, label);
  return h("div", { class: "diff-switch", role: "group", "aria-label": "Show the change as" }, button("redline", "Redline"), button("plain", "Plain diff"));
}

type Built = { files?: RedlineFile[] | null; elements: Map<DiffMode, HTMLElement> };
const built = new WeakMap<DiffText, Built>();

function cacheOf(review: DiffText): Built {
  let entry = built.get(review);
  if (entry === undefined) {
    entry = { elements: new Map() };
    built.set(review, entry);
  }
  return entry;
}

function filesOf(review: DiffText, entry: Built): RedlineFile[] | null {
  if (entry.files === undefined) entry.files = redlineOf(review.text, review.truncated);
  return entry.files;
}

function bodyOf(review: DiffText, showing: DiffMode, entry: Built): HTMLElement {
  let node = entry.elements.get(showing);
  if (node === undefined) {
    node = showing === "redline" ? redlineView(entry.files ?? []) : h("pre", { class: "command diff", tabindex: 0, "aria-label": "The full diff" }, review.text);
    entry.elements.set(showing, node);
  }
  return node;
}

type DiffContentInput = {
  diff: DiffText;
  mode: DiffMode;
  choose: (mode: DiffMode) => void;
  cutNote: string;
};

export function diffContent({ diff, mode, choose, cutNote }: DiffContentInput): (HTMLElement | null)[] {
  const entry = cacheOf(diff);
  const files = diff.text !== "" && mode === "redline" ? filesOf(diff, entry) : entry.files;
  const tooLong = files === null;
  const unreadable = files !== undefined && files !== null && files.length === 0;
  const showing: DiffMode = mode === "redline" && files !== undefined && files !== null && files.length > 0 ? "redline" : "plain";
  const whole = showing === "redline" && (files ?? []).some((file) => file.coarse);
  return [
    diff.text !== "" && !tooLong && !unreadable ? switcher(showing, choose) : null,
    tooLong ? h("p", { class: "hint" }, "This change is too long to show as a redline.") : null,
    unreadable ? h("p", { class: "hint" }, "This diff could not be read as a document, so it is shown as a plain diff.") : null,
    showing === "redline" ? h("p", { class: "hint" }, "Added words are underlined and removed words are struck through. A bar in the margin marks each changed line.") : null,
    whole ? h("p", { class: "hint" }, "Some lines are too long, or too many, to compare word by word. Those show the old line struck through and the new line underlined.") : null,
    diff.text ? bodyOf(diff, showing, entry) : null,
    diff.truncated ? h("p", { class: "hint" }, cutNote) : null,
  ];
}

type DiffPanelInput = {
  review: Review | null;
  problem: string;
  kind: Task["kind"];
  mode: DiffMode;
  choose: (mode: DiffMode) => void;
};

export function diffPanel({ review, problem, kind, mode, choose }: DiffPanelInput): HTMLElement | null {
  const title = kind === "research" ? "Read the report" : "What changed";
  if (problem) return h("section", { class: "panel" }, sectionHead(title).head, h("p", { class: "field-error" }, problem));
  if (!review) return null;
  return h(
    "section",
    { class: "panel", "aria-label": title },
    sectionHead(title).head,
    kind === "research" ? h("p", { class: "hint" }, "This is report.md, the file the researcher handed in. Once the task is published, the record in Records shows its sources.") : null,
    review.files.length === 0 ? h("p", { class: "hint" }, "No file differs from the base commit.") : fileList(review.files),
    ...diffContent({ diff: review, mode, choose, cutNote: `The diff is cut here because it is long. Review the rest in the ${review.files.length > 0 && review.files.every((f) => f.in_place) ? "folder" : "branch"}.` }),
  );
}
