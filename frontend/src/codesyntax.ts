export type CodeKind = "kw" | "str" | "com" | "num" | "mark" | "code" | "bold" | "text";
export type CodeToken = { kind: CodeKind; text: string };
export type FileStyle = "binary" | "markdown" | "prose" | "code";
type Family = { line: string | null; block: boolean; keywords: ReadonlySet<string> };

const words = (list: string) => new Set(list.split(" "));
const none = words("");

const families: Record<string, Family> = {
  js: { line: "//", block: true, keywords: words("const let var function return if else for while do switch case break continue default import export from as class extends interface type enum implements new this throw try catch finally async await yield typeof instanceof in of void delete static public private protected readonly abstract declare namespace true false null undefined") },
  go: { line: "//", block: true, keywords: words("package import func return if else for range switch case break continue default go defer select chan map struct interface type const var fallthrough goto true false nil iota") },
  rs: { line: "//", block: true, keywords: words("fn let mut pub use mod struct enum impl trait for while loop if else match return break continue const static as in ref move async await dyn where type unsafe crate self Self true false") },
  c: { line: "//", block: true, keywords: words("int char long short float double void unsigned signed struct union enum typedef static const extern return if else for while do switch case break continue default sizeof class public private protected new delete namespace template using include define true false null nullptr final abstract interface package import throws this super") },
  py: { line: "#", block: false, keywords: words("def class return if elif else for while in not and or is import from as with try except finally raise pass break continue lambda yield global nonlocal async await None True False self") },
  sh: { line: "#", block: false, keywords: words("if then else elif fi for while until do done case esac in function return exit export local readonly set unset source true false") },
  data: { line: "#", block: false, keywords: words("true false null yes no") },
  json: { line: null, block: false, keywords: words("true false null") },
  css: { line: null, block: true, keywords: none },
  html: { line: null, block: false, keywords: none },
};

const byExtension: Record<string, string> = {
  ts: "js", tsx: "js", js: "js", jsx: "js", mjs: "js", cjs: "js", mts: "js", cts: "js",
  go: "go", rs: "rs", c: "c", h: "c", cc: "c", cpp: "c", hpp: "c", java: "c", kt: "c", swift: "c", cs: "c",
  py: "py", rb: "py", sh: "sh", bash: "sh", zsh: "sh", yml: "data", yaml: "data", toml: "data", ini: "data", env: "data",
  json: "json", jsonc: "json", css: "css", scss: "css", html: "html", htm: "html", xml: "html", svg: "html",
};

const binary = new Set("png jpg jpeg gif webp avif ico bmp tiff pdf zip gz tgz bz2 xz 7z rar jar wasm woff woff2 ttf otf eot mp3 mp4 mov webm ogg wav flac sqlite db bin exe dylib so class pyc".split(" "));
const images = new Set("png jpg jpeg gif webp bmp ico".split(" "));
const markdown = new Set(["md", "markdown", "mdx"]);
const prose = new Set(["txt", "rst", "adoc", "tex", "org"]);

const extensionOf = (path: string) => {
  const name = path.slice(path.lastIndexOf("/") + 1);
  const dot = name.lastIndexOf(".");
  return dot <= 0 ? "" : name.slice(dot + 1).toLowerCase();
};

export function fileStyleOf(path: string): FileStyle {
  const extension = extensionOf(path);
  if (binary.has(extension)) return "binary";
  if (markdown.has(extension)) return "markdown";
  return prose.has(extension) ? "prose" : "code";
}

export const isImagePath = (path: string): boolean => images.has(extensionOf(path));

export const familyOf = (path: string): string | null => byExtension[extensionOf(path)] ?? null;

const blank = /^\s+/;
const quoted = /^(?:"(?:\\.|[^"\\])*"?|'(?:\\.|[^'\\])*'?|`(?:\\.|[^`\\])*`?)/;
const number = /^(?:0[xX][0-9a-fA-F_]+|\d[\d_]*(?:\.\d+)?(?:[eE][+-]?\d+)?[a-zA-Z%]*)/;
const identifier = /^[A-Za-z_$@][\w$-]*/;
const blockComment = /^\/\*(?:[^*]|\*(?!\/))*(?:\*\/)?/;

export function codeTokens(line: string, family: string | null): CodeToken[] {
  const spec = family === null ? undefined : families[family];
  if (spec === undefined) return [{ kind: "text", text: line }];
  const tokens: CodeToken[] = [];
  let rest = line;
  const take = (kind: CodeKind, text: string) => {
    tokens.push({ kind, text });
    rest = rest.slice(text.length);
  };
  if (spec.block && /^\s*\*(?!\w)/.test(line)) return [{ kind: "com", text: line }];
  while (rest !== "") {
    const space = rest.match(blank)?.[0];
    if (space !== undefined) take("text", space);
    else if (spec.line !== null && rest.startsWith(spec.line)) take("com", rest);
    else if (spec.block && rest.startsWith("/*")) take("com", rest.match(blockComment)![0]);
    else if (family !== "html" && quoted.test(rest)) take("str", rest.match(quoted)![0]);
    else if (number.test(rest) && !/^[A-Za-z_$]/.test(rest)) take("num", rest.match(number)![0]);
    else {
      const name = rest.match(identifier)?.[0];
      if (name === undefined) take("text", rest[0]);
      else take(spec.keywords.has(name) || (family === "css" && name.startsWith("@")) ? "kw" : "text", name);
    }
  }
  return tokens;
}

const heading = /^#{1,6}\s/;
const listing = /^\s*(?:[-*+]|\d+\.)\s/;
const quoting = /^\s*>/;
const tabling = /^\s*\|/;
const lead = /^(?:\s*(?:#{1,6}\s|[-*+]\s|\d+\.\s|>\s?))/;
const inlineCode = /^`[^`]*`?/;
const inlineBold = /^\*\*[^*]+\*\*/;
const plainRun = /^[^`*|]+|^[`*|]/;

export type MarkdownLine = "heading" | "list" | "quote" | "table" | "";

export const markdownLineOf = (line: string): MarkdownLine => (heading.test(line) ? "heading" : tabling.test(line) ? "table" : quoting.test(line) ? "quote" : listing.test(line) ? "list" : "");

export function markdownTokens(line: string): CodeToken[] {
  const tokens: CodeToken[] = [];
  let rest = line;
  const take = (kind: CodeKind, text: string) => {
    tokens.push({ kind, text });
    rest = rest.slice(text.length);
  };
  const prefix = rest.match(lead)?.[0];
  if (prefix !== undefined) take("mark", prefix);
  while (rest !== "") {
    const code = rest.match(inlineCode)?.[0];
    const bold = rest.match(inlineBold)?.[0];
    if (code !== undefined) {
      take("mark", "`");
      const inner = code.slice(1, code.endsWith("`") && code.length > 1 ? -1 : undefined);
      if (inner !== "") take("code", inner);
      if (code.length > 1 && code.endsWith("`")) take("mark", "`");
    } else if (bold !== undefined) take("bold", bold);
    else if (rest.startsWith("|")) take("mark", "|");
    else take("text", rest.match(plainRun)![0]);
  }
  return tokens;
}
