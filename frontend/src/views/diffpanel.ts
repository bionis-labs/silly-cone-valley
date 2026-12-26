import type { Review, Task } from "../api.ts";
import { codeTokens, familyOf, fileStyleOf, isImagePath, markdownLineOf, markdownTokens, type CodeToken, type FileStyle } from "../codesyntax.ts";
import { h, keepFocus, pathText, swapChildren } from "../dom.ts";
import { redlineOf, type DiffMode, type DiffText, type RedlineBlock, type RedlineFile, type RedlineRow } from "../redlinemodel.ts";
import { gitHeaderPath, pathOf } from "../diffparse.ts";
import { quoteOf, type LineAnchor } from "../linecommentsmodel.ts";
import type { Piece } from "../worddiff.ts";
import { fileList } from "./shared.ts";
import { sectionHead } from "./ui.ts";

const hidden = (text: string) => h("span", { class: "visually-hidden" }, text);

export type DiffLineNode = { node: HTMLElement; anchors: LineAnchor[]; spoken: string };
export type DiffComments = { frame: HTMLElement; attach: (body: HTMLElement, lines: DiffLineNode[], commit: string) => HTMLElement[] };

const linesOfBody = new WeakMap<HTMLElement, DiffLineNode[]>();

type Body = (Node | string)[];
type ImageOf = (path: string) => string | null;

function imageNode(path: string, imageOf: ImageOf | undefined, deleted: boolean): HTMLElement | null {
  const url = imageOf === undefined || deleted || !isImagePath(path) ? null : imageOf(path);
  if (url === null) return null;
  const image = h("img", { class: "diff-image", src: url, alt: `The picture ${path}`, loading: "lazy" });
  image.addEventListener("error", () => image.replaceWith(h("p", { class: "row-meta" }, "The picture could not be loaded.")));
  return h("div", { class: "diff-image-frame" }, image);
}

function pieceNode(piece: Piece, body: Body): Body {
  if (piece.mark === "same") return body;
  if (piece.mark === "add") return [h("ins", {}, hidden(" added: "), ...body, hidden(" end added "))];
  return [h("del", {}, hidden(" removed: "), ...body, hidden(" end removed "))];
}

const colour = (token: CodeToken, text: string): Node | string => (token.kind === "text" ? text : h("span", { class: `cx-${token.kind}` }, text));

type Cursor = { tokens: CodeToken[]; index: number; used: number };

function consume(cursor: Cursor, length: number): Body {
  const body: Body = [];
  let left = length;
  while (left > 0 && cursor.index < cursor.tokens.length) {
    const token = cursor.tokens[cursor.index];
    const take = Math.min(left, token.text.length - cursor.used);
    body.push(colour(token, token.text.slice(cursor.used, cursor.used + take)));
    left -= take;
    cursor.used += take;
    if (cursor.used === token.text.length) {
      cursor.index++;
      cursor.used = 0;
    }
  }
  return body;
}

function paint(pieces: Piece[], tokenize: ((text: string) => CodeToken[]) | null): Body {
  if (tokenize === null) return pieces.flatMap((piece) => pieceNode(piece, [piece.text]));
  const side = (keep: Piece["mark"]) => ({ tokens: tokenize(pieces.filter((piece) => piece.mark === "same" || piece.mark === keep).map((piece) => piece.text).join("")), index: 0, used: 0 });
  const old = side("del");
  const fresh = side("add");
  return pieces.flatMap((piece) => {
    if (piece.mark === "del") return pieceNode(piece, consume(old, piece.text.length));
    consume(old, piece.mark === "same" ? piece.text.length : 0);
    return pieceNode(piece, consume(fresh, piece.text.length));
  });
}

const blankSpoken: Record<string, string> = { added: " blank line added ", removed: " blank line removed ", changed: " blank line " };

type Front = { state: "start" | "open" | "done" };

function inFrontmatter(front: Front, text: string): boolean {
  if (front.state === "done") return false;
  if (front.state === "start") {
    front.state = text === "---" ? "open" : "done";
    return front.state === "open";
  }
  if (text === "---") front.state = "done";
  return true;
}

type Listed = { file: RedlineFile; lines: DiffLineNode[] };

function spokenRow(row: RedlineRow, file: RedlineFile): string {
  const [first, second] = row.places;
  if (row.change === "changed" && second !== undefined) return `changed in ${file.path}. Old: “${second.text}” New: “${first!.text}”`;
  return `${row.change === "none" ? "unchanged" : row.change} in ${first!.side === "old" ? file.oldPath : file.path}: ${first!.text}`;
}

function rowNode(row: RedlineRow, style: FileStyle, family: string | null, front: Front, { file, lines }: Listed): HTMLElement {
  const blank = row.pieces.length === 0;
  const text = row.pieces.map((piece) => piece.text).join("");
  const frontmatter = style === "markdown" && inFrontmatter(front, text);
  const tokenize = style === "code" ? (line: string) => codeTokens(line, family) : frontmatter ? (line: string) => codeTokens(line, "data") : style === "markdown" ? markdownTokens : null;
  const shape = style === "code" || frontmatter ? " rl-code" : style === "markdown" && markdownLineOf(text) !== "" ? ` rl-${markdownLineOf(text)}` : "";
  const node = h("p", { class: `${blank ? "rl rl-blank" : "rl"}${shape}`, "data-change": row.change });
  if (blank && row.change !== "none") node.append(hidden(blankSpoken[row.change]));
  node.append(...paint(row.pieces, tokenize));
  if (row.note) node.append(h("span", { class: "rl-note" }, row.note));
  if (row.places.length > 0) lines.push({ node, anchors: row.places.map(({ side, line, text }) => ({ path: side === "old" ? file.oldPath : file.path, side, line, quote: quoteOf(text) })), spoken: spokenRow(row, file) });
  return node;
}

function blockNode(block: RedlineBlock, style: FileStyle, family: string | null, front: Front, listed: Listed): HTMLElement {
  if (block.kind === "gap") return h("p", { class: "rl-gap" }, `${block.hidden} unchanged ${block.hidden === 1 ? "line" : "lines"} not shown`);
  const node = h("div", { class: "rl-rows" });
  for (const row of block.rows) node.append(rowNode(row, style, family, front, listed));
  return node;
}

function statusNote(file: RedlineFile): string {
  if (file.status === "added") return "New file";
  if (file.status === "deleted") return "Deleted file";
  return file.blocks.length === 0 ? "No lines changed" : "";
}

function fileNode(file: RedlineFile, imageOf: ImageOf | undefined, lines: DiffLineNode[]): HTMLElement {
  const style = fileStyleOf(file.path);
  const note = style === "binary" ? "Binary file, its bytes are not shown here." : statusNote(file);
  const node = h("div", { class: "redline-file" }, h("h3", { class: "mono" }, ...pathText(file.path || "Changed text")));
  if (note) node.append(h("p", { class: "row-meta" }, note));
  if (style === "binary") {
    const picture = imageNode(file.path, imageOf, file.status === "deleted");
    if (picture !== null) node.append(picture);
    return node;
  }
  const family = familyOf(file.path);
  const front: Front = { state: "start" };
  for (const block of file.blocks) node.append(blockNode(block, style, family, front, { file, lines }));
  return node;
}

function redlineView(files: RedlineFile[], imageOf: ImageOf | undefined): HTMLElement {
  const node = h("div", { class: "redline" });
  const listed: DiffLineNode[] = [];
  for (const file of files) node.append(fileNode(file, imageOf, listed));
  linesOfBody.set(node, listed);
  return node;
}

export const longDiffLines = 160;

const hunkStart = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/;

const CHUNKED_LINES = 1000;
const CHUNK_LINES = 200;

function plainDiff(text: string, imageOf: ImageOf | undefined): HTMLElement {
  const lines = text.split("\n");
  const pre = h("pre", { class: "command diff", tabindex: 0, "aria-label": "The full diff" });
  if (lines.length > longDiffLines) pre.dataset.long = "true";
  let family: string | null = null;
  let style: FileStyle = "code";
  let before = 0;
  let after = 0;
  let hidingBinary = false;
  let inHunk = false;
  let path = "";
  let oldPath = "";
  let deleted = false;
  const listed: DiffLineNode[] = [];
  let holder: HTMLElement = pre;
  lines.forEach((line, at) => {
    if (lines.length > CHUNKED_LINES && at % CHUNK_LINES === 0) {
      holder = h("span", { class: "df-chunk" });
      pre.append(holder);
    }
    const end = at < lines.length - 1 ? "\n" : "";
    const file = line.startsWith("diff --git ");
    if (file) {
      path = gitHeaderPath(line.slice("diff --git ".length).replace(/\r$/, ""));
      oldPath = path;
      deleted = false;
      family = familyOf(path);
      style = fileStyleOf(path);
      hidingBinary = false;
      inHunk = false;
    }
    if (!inHunk && line.startsWith("--- ") && line !== "--- /dev/null") oldPath = pathOf(line.slice(4));
    if (!inHunk && line.startsWith("+++ ") && line !== "+++ /dev/null") path = pathOf(line.slice(4));
    const hunk = line.match(hunkStart);
    if (hunk !== null) {
      before = Number(hunk[1]);
      after = Number(hunk[2]);
      inHunk = true;
    }
    if (line.startsWith("deleted file mode")) deleted = true;
    let kind = "ctx";
    if (hunk !== null) kind = "hunk";
    else if (file || !inHunk || line.startsWith("\\")) kind = "meta";
    else if (line.startsWith("+")) kind = "add";
    else if (line.startsWith("-")) kind = "del";
    if (style === "binary" && kind !== "meta" && kind !== "hunk") {
      if (!hidingBinary) {
        holder.append(h("span", { class: "df df-meta" }, `Binary file, its bytes are not shown here.${end}`));
        const picture = imageNode(path, imageOf, deleted);
        if (picture !== null) holder.append(picture);
      }
      hidingBinary = true;
      return;
    }
    if (style === "binary" && kind === "hunk") return;
    const attrs: Record<string, string> = { class: `df df-${kind}` };
    if (kind === "add") attrs["data-new"] = String(after++);
    else if (kind === "del") attrs["data-old"] = String(before++);
    else if (kind === "ctx" && line !== "") {
      attrs["data-old"] = String(before++);
      attrs["data-new"] = String(after++);
    }
    const body = kind === "meta" || kind === "hunk" || style === "markdown" ? [line] : [line.slice(0, 1), ...codeTokens(line.slice(1), family).map((token) => colour(token, token.text))];
    const node = h("span", attrs, ...body, end);
    const side = attrs["data-new"] !== undefined ? "new" : attrs["data-old"] !== undefined ? "old" : null;
    if (side !== null) {
      const file = side === "old" ? oldPath : path;
      const change = kind === "add" ? "added" : kind === "del" ? "removed" : "unchanged";
      listed.push({ node, anchors: [{ path: file, side, line: Number(attrs[`data-${side}`]), quote: quoteOf(line.slice(1)) }], spoken: `${change} in ${file}: ${line.slice(1)}` });
    }
    holder.append(node);
  });
  linesOfBody.set(pre, listed);
  return pre;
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

function bodyOf(review: DiffText, showing: DiffMode, entry: Built, imageOf: ImageOf | undefined): HTMLElement {
  let node = entry.elements.get(showing);
  if (node === undefined) {
    node = showing === "redline" ? redlineView(entry.files ?? [], imageOf) : plainDiff(review.text, imageOf);
    entry.elements.set(showing, node);
  }
  return node;
}

type DiffContentInput = {
  diff: DiffText;
  mode: DiffMode;
  choose: (mode: DiffMode) => void;
  cutNote: string;
  imageOf?: ImageOf;
};

export function diffContent({ diff, mode, choose, cutNote, imageOf }: DiffContentInput): (HTMLElement | null)[] {
  const entry = cacheOf(diff);
  const files = diff.text !== "" && mode === "redline" ? filesOf(diff, entry) : entry.files;
  const tooLong = files === null;
  const unreadable = files !== undefined && files !== null && files.length === 0;
  const showing: DiffMode = mode === "redline" && files !== undefined && files !== null && files.length > 0 ? "redline" : "plain";
  return [
    diff.text !== "" && !tooLong && !unreadable ? switcher(showing, choose) : null,
    tooLong ? h("p", { class: "hint" }, "This change is too long to show as a redline.") : null,
    unreadable ? h("p", { class: "hint" }, "This diff could not be read as a document, so it is shown as a plain diff.") : null,
    diff.text ? bodyOf(diff, showing, entry, imageOf) : null,
    diff.truncated ? h("p", { class: "hint" }, cutNote) : null,
  ];
}

type DiffPanelInput = {
  review: Review | null;
  problem: string;
  kind: Task["kind"];
  mode: DiffMode;
  choose: (mode: DiffMode) => void;
  imageOf?: ImageOf;
  comments?: DiffComments;
};

export function diffPanel({ review, problem, kind, mode, choose, imageOf, comments }: DiffPanelInput): HTMLElement | null {
  const title = kind === "research" ? "Read the report" : "What changed";
  if (problem) return h("section", { class: "panel" }, sectionHead(title).head, h("p", { class: "field-error" }, problem));
  if (!review) return null;
  const content = diffContent({ diff: review, mode, choose, imageOf, cutNote: `The diff is cut here because it is long. Review the rest in the ${review.files.length > 0 && review.files.every((f) => f.in_place) ? "folder" : "branch"}.` });
  const parts = [sectionHead(title).head, review.files.length === 0 ? h("p", { class: "hint" }, "No file differs from the base commit.") : fileList(review.files), ...content].filter((part): part is HTMLElement => part !== null);
  if (comments === undefined) return h("section", { class: "panel", "aria-label": title }, ...parts);
  const body = content.find((part): part is HTMLElement => part !== null && linesOfBody.has(part));
  const foot = body === undefined ? [] : comments.attach(body, linesOfBody.get(body)!, review.commit);
  comments.frame.setAttribute("aria-label", title);
  keepFocus(comments.frame, () => swapChildren(comments.frame, [...parts, ...foot]));
  return comments.frame;
}
