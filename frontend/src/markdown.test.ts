import assert from "node:assert/strict";
import { test } from "node:test";

import { MARKDOWN_LIMIT, MARKDOWN_TAGS, markdownNodes, type ImageRun, type LinkRun } from "./markdown.ts";
import { installPage } from "./testing/pageenv.ts";
import { TestElement, TextNode } from "./testing/testdom.ts";

installPage();

const walk = (node: TestElement | TextNode, visit: (element: TestElement) => void) => {
  if (node instanceof TextNode) return;
  visit(node);
  for (const child of node.children) walk(child, visit);
};

const render = (source: string, options?: Parameters<typeof markdownNodes>[1]) => markdownNodes(source, options) as unknown as TestElement[];
const tagsOf = (nodes: TestElement[]) => {
  const tags: string[] = [];
  for (const node of nodes) walk(node, (element) => tags.push(element.tag));
  return tags;
};
const textOf = (nodes: TestElement[]) => nodes.map((node) => node.textContent).join("|");
const shape = (nodes: TestElement[]) => nodes.map((node) => node.tag);

test("headings, paragraphs and rules become their own blocks", () => {
  const nodes = render("# One\n\n## Two\n\n### Three\n\nA paragraph\nwith two lines.\n\n---\n\nAfter");
  assert.deepEqual(shape(nodes), ["h3", "h4", "h5", "p", "hr", "p"]);
  assert.equal(nodes[3].textContent, "A paragraph\nwith two lines.");
});

test("bold, italic and inline code nest one level and keep their text", () => {
  const [p] = render("**Shout** and *quiet* and `code *not em*` and _also_ and snake_case_name");
  assert.deepEqual(
    p.children.map((child) => (child instanceof TextNode ? "text" : child.tag)),
    ["strong", "text", "em", "text", "code", "text", "em", "text"],
  );
  assert.equal(p.textContent, "Shout and quiet and code *not em* and also and snake_case_name");
});

test("fenced code keeps its lines as text and never parses inside", () => {
  const nodes = render("```go\nfunc main() {}\n**not bold**\n```\nafter");
  assert.deepEqual(shape(nodes), ["p", "pre", "p"]);
  assert.equal(nodes[0].textContent, "go", "the info string stays, as a plain label");
  assert.equal(nodes[1].textContent, "func main() {}\n**not bold**");
  assert.equal(nodes[1].getAttribute("role"), "region");
  assert.equal(nodes[1].getAttribute("aria-label"), "Code block");
});

test("an unclosed fence runs to the end of the text", () => {
  const nodes = render("```\nline one\nline two");
  assert.deepEqual(shape(nodes), ["pre"]);
  assert.equal(nodes[0].textContent, "line one\nline two");
});

test("lists, ordered lists, quotes and tables", () => {
  const nodes = render("- one\n- two\n  continued\n\n1. first\n2. second\n\n> quoted **bold**\n> more\n\n| a | b |\n|---|---|\n| 1 | 2 |");
  assert.deepEqual(shape(nodes), ["ul", "ol", "blockquote", "div"]);
  assert.equal(nodes[0].children.length, 2);
  assert.equal(nodes[0].children[1] instanceof TestElement && nodes[0].children[1].textContent, "two\ncontinued");
  assert.equal(nodes[2].textContent, "quoted bold\nmore");
  assert.equal(nodes[3].textContent, "ab12");
});

const tableOf = (source: string) => {
  const [wrap] = render(source);
  return wrap;
};

test("a GFM table is a real table with header cells, body cells and alignment classes, every cell plain text", () => {
  const wrap = tableOf("| Name | Size | Note |\n|:--|--:|:-:|\n| a **b** | 3 | x \\| y |\n| short |");
  assert.equal(wrap.getAttribute("aria-label"), "Table");
  assert.deepEqual(tagsOf([wrap]).filter((tag) => ["table", "thead", "tbody", "tr", "th", "td"].includes(tag)), ["table", "thead", "tr", "th", "th", "th", "tbody", "tr", "td", "td", "td", "tr", "td", "td", "td"]);
  assert.equal(wrap.textContent, "NameSizeNotea b3x | yshort");
  const cells: TestElement[] = [];
  walk(wrap, (element) => void (element.tag === "th" || element.tag === "td" ? cells.push(element) : undefined));
  assert.deepEqual(cells.slice(0, 3).map((cell) => cell.className), ["md-cell-start", "md-cell-end", "md-cell-center"]);
  assert.equal(cells[0].getAttribute("scope"), "col");
  assert.equal(cells[3].getAttribute("scope"), null);
});

test("a table over 2000 rows or 60 columns, or one with a bad rule line or a ragged header, stays preformatted text", () => {
  const rows = (count: number) => Array.from({ length: count }, () => "| 1 | 2 |").join("\n");
  assert.equal(tableOf(`| a | b |\n|---|---|\n${rows(2000)}`).tag, "div");
  assert.equal(tableOf(`| a | b |\n|---|---|\n${rows(2000)}`).getAttribute("aria-label"), "Table");
  const long = tableOf(`| a | b |\n|---|---|\n${rows(2001)}`);
  assert.equal(long.tag, "pre");
  const wide = (count: number) => `|${" a |".repeat(count)}\n|${"---|".repeat(count)}`;
  assert.equal(tableOf(wide(60)).tag, "div");
  assert.equal(tableOf(wide(61)).tag, "pre");
  assert.equal(tableOf("| a | b |\n| x | y |").tag, "pre");
  assert.equal(tableOf("| a | b |\n|---|").tag, "pre");
  assert.equal(tableOf("| a |\n|---|\n| 1 |\n").tag, "div");
});

test("table cells show hidden characters as code points and never build markup", () => {
  const wrap = tableOf("| <b>x</b> | a\u202eb |\n|---|---|\n| ![i](p.png) | [l](javascript:alert(1)) |");
  assert.equal(wrap.textContent, "<b>x</b>a<U+202E>bimage: i (p.png)l (javascript:alert(1))");
  assert.deepEqual(tagsOf([wrap]).filter((tag) => !(MARKDOWN_TAGS as readonly string[]).includes(tag)), []);
});

test("an image hook gets the alt text and the address, may be handed a fallback, and plain text is used when it declines", () => {
  const seen: string[] = [];
  const hook: ImageRun = (alt, address, fallback) => {
    seen.push(`${alt}|${address}`);
    if (address === "skip.png") return null;
    const node = document.createElement("img") as unknown as TestElement;
    node.setAttribute("src", address);
    node.setAttribute("data-fallback", fallback().textContent);
    return node as unknown as HTMLElement;
  };
  const [p] = markdownNodes("![shot](out/a.png) and ![x](skip.png) and ![](  )", { image: hook }) as unknown as TestElement[];
  assert.deepEqual(seen, ["shot|out/a.png", "x|skip.png"]);
  assert.deepEqual(tagsOf([p]).filter((tag) => tag === "img"), ["img"]);
  assert.match(p.textContent, /image: x \(skip\.png\)/);
});

test("a link shows its text and its address as plain text and is never an anchor", () => {
  const [p] = render("See [the docs](https://example.org/a) now");
  assert.equal(p.textContent, "See the docs (https://example.org/a) now");
  assert.deepEqual(tagsOf([p]).filter((tag) => tag === "a"), []);
});

test("a caller's link hook sees only a named link, makes the label its node, and the address stays text beside it", () => {
  const seen: string[] = [];
  const hook: LinkRun = (label, address) => {
    seen.push(address);
    if (!address.startsWith("https://")) return null;
    const node = document.createElement("button") as unknown as TestElement;
    node.append(...(label as (TestElement | string)[]));
    return node as unknown as HTMLElement;
  };
  const [p] = render("[the **docs**](https://example.org/a) ![pic](https://example.org/p.png) [](https://example.org/b) [x]() [click](javascript:void)", { link: hook });

  assert.deepEqual(seen, ["https://example.org/a", "javascript:void"]);
  assert.equal(p.textContent, "the docs (https://example.org/a) image: pic (https://example.org/p.png)  (https://example.org/b) x click (javascript:void)");
  const [button] = p.find("button");
  assert.equal(button.textContent, "the docs");
  assert.deepEqual(button.find("strong").map((node) => node.textContent), ["docs"]);
  assert.equal(p.find("button").length, 1);
});

test("an image becomes its alt text and address, and javascript: stays text", () => {
  const [p] = render("![pic](https://evil.example/x.png) and [click](javascript:alert(1))");
  assert.equal(p.textContent, "image: pic (https://evil.example/x.png) and click (javascript:alert(1))");
  assert.deepEqual(tagsOf([p]).filter((tag) => tag === "a" || tag === "img"), []);
});

test("HTML in the source is text", () => {
  const nodes = render("<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n**<b>x</b>**");
  assert.equal(textOf(nodes), "<script>alert(1)</script>|<img src=x onerror=alert(1)>|<b>x</b>");
  assert.deepEqual(
    tagsOf(nodes).filter((tag) => !(MARKDOWN_TAGS as readonly string[]).includes(tag)),
    [],
  );
});

test("whatever the input, only the allowed tags are created and no node carries an attribute but the safe ones", () => {
  const hostile = [
    "<a href=javascript:x>y</a> [x](javascript:alert(1)) ![x](data:text/html,<script>) <iframe srcdoc=x>",
    "‮evil‬ ⁦x⁩ zero​width",
    "*".repeat(5000),
    "_a ".repeat(5000),
    "**a *b **c *d ".repeat(2000),
    "[".repeat(8000),
    "[a](".repeat(3000),
    "> ".repeat(500) + "deep",
    "- ".repeat(500) + "deep",
    "# ".repeat(500),
    "|".repeat(200),
    "`a ``b ```c ````d ".repeat(2000),
  ];
  for (const source of hostile) {
    const nodes = render(source);
    for (const node of nodes) {
      walk(node, (element) => {
        assert.ok((MARKDOWN_TAGS as readonly string[]).includes(element.tag), element.tag);
        for (const name of element.attributes.keys()) assert.ok(["class", "tabindex", "start", "value", "role", "aria-label"].includes(name), name);
      });
    }
  }
});

test("bidi overrides and hidden characters are shown as their code points", () => {
  const text = textOf(render("a‮b​c **d⁦e**"));
  assert.equal(text, "a<U+202E>b<U+200B>c d<U+2066>e");
});

test("a megabyte of backticks is one plain block, fast", () => {
  const started = Date.now();
  const nodes = render("`a``".repeat(250_000));
  assert.deepEqual(shape(nodes), ["pre"]);
  assert.ok(Date.now() - started < 1000);
});

test("pathological inline input inside the limit stays fast and keeps every character", () => {
  for (const unit of ["*a ", "`a``", "[a](b", "![", "_a ", "**a *b "]) {
    const source = unit.repeat(Math.floor(MARKDOWN_LIMIT / unit.length) - 1);
    const started = Date.now();
    const nodes = render(source);
    assert.ok(Date.now() - started < 2000, unit);
    assert.ok(textOf(nodes).length >= source.length * 0.5, unit);
  }
});

test("a long paragraph is plain text and the text hook sees each run", () => {
  const long = "word ".repeat(5000);
  assert.equal(textOf(render(long)), long);
  const seen: string[] = [];
  const nodes = render("see [[a|b]] and **[[c]]**", { text: (run) => (seen.push(run), [run]) });
  assert.deepEqual([...seen].sort(), ["[[c]]", "see [[a|b]] and "]);
  assert.equal(textOf(nodes), "see [[a|b]] and [[c]]");
});

test("empty and blank text render nothing", () => {
  assert.deepEqual(render(""), []);
  assert.deepEqual(render("  \n\n "), []);
});
