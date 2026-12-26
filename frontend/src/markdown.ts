import { h, type Child } from "./dom.ts";
import { visibleProse } from "./format.ts";

export const MARKDOWN_LIMIT = 100_000;
export const PARAGRAPH_LIMIT = 20_000;
export const WORK_BUDGET = 1_000_000;
const BLOCK_COST = 100;
const INLINE_DEPTH = 4;
const QUOTE_DEPTH = 3;

export type TextRun = (text: string) => Child[];

export type LinkRun = (label: Child[], address: string) => HTMLElement | null;

export type ImageRun = (alt: string, address: string, fallback: () => HTMLElement) => HTMLElement | null;

export type MarkdownOptions = { text?: TextRun; link?: LinkRun; image?: ImageRun };

export const MARKDOWN_TAGS = ["div", "p", "h3", "h4", "h5", "strong", "em", "code", "pre", "ul", "ol", "li", "blockquote", "hr", "span", "a", "bdi", "button", "img", "table", "thead", "tbody", "tr", "th", "td"] as const;

const plain: TextRun = (text) => [text];

type Budget = { left: number };

const isSpace = (char: string | undefined): boolean => char === undefined || char === " " || char === "\t" || char === "\n" || /\s/.test(char);
const isWordChar = (char: string | undefined): boolean => char !== undefined && /[\p{L}\p{N}]/u.test(char);
const isPunctuation = (char: string | undefined): boolean => char !== undefined && char.length === 1 && /[!-/:-@[-`{-~]/.test(char);

function find(text: string, needle: string, from: number, budget: Budget): number {
  const at = text.indexOf(needle, from);
  budget.left -= (at === -1 ? text.length - from : at - from) + 1;
  return at;
}

type Runs = { text: TextRun; link?: LinkRun; image?: ImageRun };

function inline(text: string, runs: Runs, budget: Budget, depth: number): Child[] {
  const run = runs.text;
  if (depth > INLINE_DEPTH || text.length > PARAGRAPH_LIMIT) return run(text);
  const out: Child[] = [];
  let buffer = "";
  const flush = () => {
    if (buffer === "") return;
    out.push(...run(buffer));
    buffer = "";
  };
  const emit = (node: Child) => {
    flush();
    out.push(node);
  };
  let i = 0;
  while (i < text.length) {
    const char = text[i];
    const special = char === "`" || char === "*" || char === "_" || char === "[" || char === "!" || char === "\\";
    if (special) budget.left -= 1;
    if (!special || budget.left <= 0) {
      buffer += char;
      i += 1;
      continue;
    }
    if (char === "\\") {
      if (isPunctuation(text[i + 1])) {
        buffer += text[i + 1];
        i += 2;
      } else {
        buffer += char;
        i += 1;
      }
      continue;
    }
    if (char === "`") {
      let ticks = 1;
      while (text[i + ticks] === "`") ticks += 1;
      const fence = "`".repeat(ticks);
      const close = find(text, fence, i + ticks, budget);
      if (close === -1) {
        buffer += fence;
        i += ticks;
        continue;
      }
      emit(h("code", {}, text.slice(i + ticks, close).replace(/^ (.*) $/s, "$1")));
      i = close + ticks;
      continue;
    }
    if (char === "*" || char === "_") {
      const double = text[i + 1] === char;
      const mark = double ? char + char : char;
      const after = text[i + mark.length];
      const opens = !isSpace(after) && after !== char && (char === "*" || !isWordChar(text[i - 1]));
      if (opens) {
        let close = find(text, mark, i + mark.length, budget);
        while (close !== -1 && budget.left > 0 && (isSpace(text[close - 1]) || text[close + mark.length] === char || (char === "_" && isWordChar(text[close + mark.length])))) close = find(text, mark, close + 1, budget);
        if (close !== -1 && budget.left > 0) {
          emit(h(double ? "strong" : "em", {}, ...inline(text.slice(i + mark.length, close), runs, budget, depth + 1)));
          i = close + mark.length;
          continue;
        }
      }
      buffer += char;
      i += 1;
      continue;
    }
    const image = char === "!";
    if (!image || text[i + 1] === "[") {
      const open = i + (image ? 1 : 0);
      const labelEnd = find(text, "](", open + 1, budget);
      const closeParen = labelEnd === -1 ? -1 : find(text, ")", labelEnd + 2, budget);
      const label = labelEnd === -1 ? "" : text.slice(open + 1, labelEnd);
      const address = closeParen === -1 ? "" : text.slice(labelEnd + 2, closeParen).trim();
      if (closeParen !== -1 && !label.includes("[") && !label.includes("\n") && !address.includes("\n")) {
        const shown = inline(label, runs, budget, depth + 1);
        const linked = image || address === "" || label.trim() === "" ? null : (runs.link?.(shown, address) ?? null);
        const written = () => h("span", { class: "md-link" }, ...(image ? [h("em", {}, "image: ")] : []), ...(linked ? [linked] : shown), address === "" ? null : h("span", { class: "md-url" }, ` (${address})`));
        emit((image && address !== "" ? runs.image?.(label, address, written) : null) ?? written());
        i = closeParen + 1;
        continue;
      }
    }
    buffer += char;
    i += 1;
  }
  flush();
  return out;
}

const fence = /^ {0,3}(`{3,}|~{3,})(.*)$/s;
const item = /^( *)([-*+]|\d{1,9}[.)])[ \t]+(.*)$/s;
const quote = /^ {0,3}>[ ]?(.*)$/s;
const tableLine = /^ {0,3}\|/;

const MAX_TABLE_ROWS = 2000;
const MAX_TABLE_COLUMNS = 60;
const alignment = /^:?-+:?$/;

function cellsOf(line: string): string[] | null {
  let text = line.trim();
  if (!text.startsWith("|")) return null;
  text = text.slice(1);
  const cells: string[] = [];
  let cell = "";
  for (let i = 0; i < text.length; i += 1) {
    if (text[i] === "\\" && text[i + 1] === "|") {
      cell += "|";
      i += 1;
    } else if (text[i] === "|") {
      cells.push(cell.trim());
      cell = "";
      if (cells.length > MAX_TABLE_COLUMNS) return null;
    } else cell += text[i];
  }
  if (cell.trim() !== "") cells.push(cell.trim());
  return cells.length > MAX_TABLE_COLUMNS ? null : cells;
}

function tableBlock(rows: string[], runs: Runs, budget: Budget): HTMLElement | null {
  if (rows.length < 2 || rows.length - 2 > MAX_TABLE_ROWS) return null;
  const head = cellsOf(rows[0]);
  const rule = cellsOf(rows[1]);
  if (head === null || rule === null || head.length === 0 || head.length !== rule.length || !rule.every((cell) => alignment.test(cell))) return null;
  const aligns = rule.map((cell) => (cell.startsWith(":") && cell.endsWith(":") ? "center" : cell.endsWith(":") ? "end" : "start"));
  const body: string[][] = [];
  for (const row of rows.slice(2)) {
    const cells = cellsOf(row);
    if (cells === null) return null;
    body.push(Array.from({ length: head.length }, (_, at) => cells[at] ?? ""));
  }
  budget.left -= head.length * (body.length + 1);
  const cell = (tag: "th" | "td", text: string, at: number) => h(tag, { class: `md-cell-${aligns[at]}`, ...(tag === "th" ? { scope: "col" } : {}) }, ...inline(text, runs, budget, 0));
  return h(
    "div",
    { class: "md-table", tabindex: 0, role: "region", "aria-label": "Table" },
    h("table", {}, h("thead", {}, h("tr", {}, ...head.map((text, at) => cell("th", text, at)))), h("tbody", {}, ...body.map((cells) => h("tr", {}, ...cells.map((text, at) => cell("td", text, at)))))),
  );
}

const isBlank = (char: string | undefined): boolean => char === " " || char === "\t";

function headingOf(line: string): { level: number; text: string } | null {
  let at = 0;
  while (at < 4 && line[at] === " ") at += 1;
  if (at > 3) return null;
  let hashes = 0;
  while (hashes < 7 && line[at + hashes] === "#") hashes += 1;
  if (hashes < 1 || hashes > 6) return null;
  const rest = line.slice(at + hashes);
  if (rest !== "" && !isBlank(rest[0])) return null;
  let text = rest.trim();
  let end = text.length;
  while (end > 0 && text[end - 1] === "#") end -= 1;
  if (end < text.length && (end === 0 || isBlank(text[end - 1]))) text = text.slice(0, end).trimEnd();
  return { level: hashes, text };
}

function isRule(line: string): boolean {
  let at = 0;
  while (at < 4 && line[at] === " ") at += 1;
  if (at > 3) return false;
  const mark = line[at];
  if (mark !== "-" && mark !== "*" && mark !== "_") return false;
  let count = 0;
  for (let i = at; i < line.length; i += 1) {
    if (line[i] === mark) count += 1;
    else if (!isBlank(line[i])) return false;
  }
  return count >= 3;
}

function fenceOf(line: string): { marker: string; info: string } | null {
  const found = fence.exec(line);
  if (found === null) return null;
  const info = found[2].trim();
  if (found[1][0] === "`" && info.includes("`")) return null;
  return { marker: found[1], info };
}

const startsBlock = (line: string): boolean => headingOf(line) !== null || isRule(line) || fenceOf(line) !== null || item.test(line) || quote.test(line) || tableLine.test(line);

type Entry = { number: number; lines: string[] };

const preBlock = (className: string, label: string, ...children: Child[]) => h("pre", { class: className, tabindex: 0, role: "region", "aria-label": label }, ...children);

function blocks(lines: string[], runs: Runs, budget: Budget, depth: number): HTMLElement[] {
  const out: HTMLElement[] = [];
  let i = 0;
  while (i < lines.length && budget.left > 0) {
    const line = lines[i];
    if (line.trim() === "") {
      i += 1;
      continue;
    }
    budget.left -= BLOCK_COST;
    const opening = fenceOf(line);
    if (opening) {
      const { marker, info } = opening;
      const body: string[] = [];
      i += 1;
      while (i < lines.length && !(lines[i].trim().startsWith(marker) && lines[i].trim().replaceAll(marker[0], "") === "")) body.push(lines[i++]);
      i += 1;
      if (info !== "") out.push(h("p", { class: "md-label" }, info));
      out.push(preBlock("md-code", "Code block", h("code", {}, body.join("\n"))));
      continue;
    }
    const head = headingOf(line);
    if (head) {
      out.push(h(head.level === 1 ? "h3" : head.level === 2 ? "h4" : "h5", { class: "md-heading" }, ...inline(head.text, runs, budget, 0)));
      i += 1;
      continue;
    }
    if (isRule(line)) {
      out.push(h("hr", {}));
      i += 1;
      continue;
    }
    if (tableLine.test(line)) {
      const rows: string[] = [];
      while (i < lines.length && tableLine.test(lines[i])) rows.push(lines[i++]);
      out.push(tableBlock(rows, runs, budget) ?? preBlock("md-table", "Table", rows.join("\n")));
      continue;
    }
    if (quote.test(line)) {
      const inner: string[] = [];
      while (i < lines.length && quote.test(lines[i])) inner.push(quote.exec(lines[i++])?.[1] ?? "");
      out.push(h("blockquote", {}, ...(depth >= QUOTE_DEPTH ? [h("p", {}, ...inline(inner.join("\n"), runs, budget, 0))] : blocks(inner, runs, budget, depth + 1))));
      continue;
    }
    const first = item.exec(line);
    if (first) {
      const ordered = /\d/.test(first[2]);
      const entries: Entry[] = [];
      while (i < lines.length) {
        const next = item.exec(lines[i]);
        if (next) {
          if (/\d/.test(next[2]) !== ordered) break;
          entries.push({ number: ordered ? Number.parseInt(next[2], 10) : 0, lines: [next[3]] });
          i += 1;
        } else if (lines[i].trim() === "") {
          let ahead = i + 1;
          while (ahead < lines.length && lines[ahead].trim() === "") ahead += 1;
          if (ahead >= lines.length || !item.test(lines[ahead])) break;
          i = ahead;
        } else if (/^ {2,}\S/.test(lines[i])) {
          entries[entries.length - 1].lines.push(lines[i++].trim());
        } else break;
      }
      const start = entries[0].number;
      out.push(
        h(
          ordered ? "ol" : "ul",
          ordered ? { start } : {},
          ...entries.map((entry) => h("li", ordered ? { value: entry.number } : {}, ...inline(entry.lines.join("\n"), runs, budget, 0))),
        ),
      );
      continue;
    }
    const paragraph = [line];
    i += 1;
    while (i < lines.length && lines[i].trim() !== "" && !startsBlock(lines[i])) paragraph.push(lines[i++]);
    out.push(h("p", {}, ...inline(paragraph.join("\n"), runs, budget, 0)));
  }
  if (i < lines.length) out.push(preBlock("md-plain", "Text", lines.slice(i).join("\n")));
  return out;
}

export function markdownNodes(source: string, options: MarkdownOptions = {}): HTMLElement[] {
  const text = visibleProse(source.replaceAll("\r\n", "\n").replaceAll("\r", "\n"));
  if (text.trim() === "") return [];
  if (text.length > MARKDOWN_LIMIT) return [preBlock("md-plain", "Text", text)];
  return blocks(text.split("\n"), { text: options.text ?? plain, link: options.link, image: options.image }, { left: WORK_BUDGET }, 0);
}

export const markdownBody = (source: string, className: string, options: MarkdownOptions = {}): HTMLElement => h("div", { class: className }, ...markdownNodes(source, options));
