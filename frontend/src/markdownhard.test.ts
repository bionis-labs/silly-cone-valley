import assert from "node:assert/strict";
import { test } from "node:test";

import { MARKDOWN_LIMIT, PARAGRAPH_LIMIT, WORK_BUDGET, markdownNodes } from "./markdown.ts";
import { installPage } from "./testing/pageenv.ts";
import { TestElement } from "./testing/testdom.ts";

installPage();

const render = (source: string) => markdownNodes(source) as unknown as TestElement[];
const textOf = (nodes: TestElement[]) => nodes.map((node) => node.textContent).join("|");
const shape = (nodes: TestElement[]) => nodes.map((node) => node.tag);

const timed = (source: string): number => {
  let least = Infinity;
  for (let round = 0; round < 3 && least >= 20; round++) {
    const started = performance.now();
    render(source);
    least = Math.min(least, performance.now() - started);
  }
  return least;
};

test("a heading line padded with tens of thousands of spaces or tabs renders in linear time, alone, in a quote and in a list", () => {
  for (const pad of [" ", "\t"]) {
    const line = `# a${pad.repeat(90_000)}b`;
    for (const source of [line, `> ${line}`, `- ${line}`, `1. x\n${line}`, `para\n${line}`, `## a${pad.repeat(45_000)}#${pad.repeat(45_000)}`]) {
      const took = timed(source);
      assert.ok(took < 100, `${JSON.stringify(pad)} ${source.slice(0, 12)} took ${took.toFixed(0)} ms`);
    }
  }
});

test("rule-like, fence-like, list and quote lines padded with whitespace, and lists full of blank lines, render in linear time", () => {
  const sources = [
    `- - ${" ".repeat(90_000)}x`,
    `${"- ".repeat(45_000)}x`,
    `\`\`\`${" ".repeat(90_000)}x`,
    `${" ".repeat(90_000)}- a`,
    `1.${" ".repeat(90_000)}a`,
    `> ${" ".repeat(90_000)}x`,
    "- a\n\n".repeat(16_000),
    "-\ta\n \n".repeat(16_000),
    "\n".repeat(90_000) + "- a",
    `- a${"\n".repeat(90_000)}- b`,
  ];
  for (const source of sources) {
    const took = timed(source);
    assert.ok(took < 150, `${source.slice(0, 14)} took ${took.toFixed(0)} ms`);
  }
});

test("the worst inline paragraphs stay well under a quarter of a second because the work is charged by what is scanned", () => {
  const brackets = "[".repeat(9_999) + "]".repeat(9_999);
  const cases: Record<string, string> = {
    bracketsPerParagraph: Array.from({ length: 5 }, () => brackets).join("\n\n"),
    bracketPairs: Array.from({ length: 5 }, () => "[]".repeat(9_999)).join("\n\n"),
    bangBrackets: Array.from({ length: 5 }, () => "![".repeat(9_999)).join("\n\n"),
    openOnly: Array.from({ length: 5 }, () => "[a](".repeat(4_999)).join("\n\n"),
    starSpace: Array.from({ length: 5 }, () => "*a ".repeat(6_666)).join("\n\n"),
    tickPairs: Array.from({ length: 5 }, () => "` ".repeat(9_999)).join("\n\n"),
    nestedEmphasis: Array.from({ length: 5 }, () => "**a *b **c *d ".repeat(1_400)).join("\n\n"),
  };
  for (const [name, source] of Object.entries(cases)) {
    const took = timed(source);
    assert.ok(took < 250, `${name} took ${took.toFixed(0)} ms`);
  }
});

test("the work budget is a fixed number of scanned characters, and an exhausted one leaves the rest as plain text with nothing lost", () => {
  assert.ok(WORK_BUDGET <= 1_000_000);
  assert.ok(PARAGRAPH_LIMIT <= 20_000);
  const source = Array.from({ length: 20 }, () => "[".repeat(4_999) + "]".repeat(4_999)).join("\n\n").slice(0, MARKDOWN_LIMIT);
  const nodes = render(source);
  assert.equal(textOf(nodes).replaceAll("|", "").replaceAll("\n", "").length, source.replaceAll("\n", "").length);
});

test("a backslash escape shows the punctuation without the backslash, so a line the engine escaped reads as it was written", () => {
  const nodes = render("\\# Not a heading\n\n\\(maybe) and \\*plain\\* and a lone \\ and C:\\dir");
  assert.deepEqual(shape(nodes), ["p", "p"]);
  assert.equal(nodes[0].textContent, "# Not a heading");
  assert.equal(nodes[1].textContent, "(maybe) and *plain* and a lone \\ and C:\\dir");
});

test("an ordered list keeps the numbers it was written with", () => {
  const [list] = render("3. three\n7. seven\n8. eight");
  assert.equal(list.tag, "ol");
  assert.equal(list.getAttribute("start"), "3");
  assert.deepEqual(
    list.children.map((li) => (li as TestElement).getAttribute("value")),
    ["3", "7", "8"],
  );
  const [plainList] = render("- a\n- b");
  assert.equal(plainList.getAttribute("start"), null);
});

test("hostile table lines render in linear time: pipes, long cells, wide rows and many rows", () => {
  const sources = [
    `| a |\n|---|\n|${" x |".repeat(30_000)}`,
    `|${"|".repeat(90_000)}`,
    `| ${"a".repeat(90_000)} |\n|---|\n| b |`,
    `| a | b |\n|---|---|\n${"| ** | _ |\n".repeat(190)}`,
    `| ${"[".repeat(2000)} | ${"*".repeat(2000)} |\n|---|---|\n${"| ![a](b) | `x |\n".repeat(150)}`,
    `| a |\n|${"-".repeat(90_000)}|\n| 1 |`,
    `|${" a |".repeat(20)}\n|${"---|".repeat(20)}\n${`|${" 1 |".repeat(20)}\n`.repeat(200)}`,
    "| a | b |\n|---|---|\n| 1 | 2 |\n".repeat(30_000),
  ];
  for (const source of sources) {
    const took = timed(source);
    assert.ok(took < 150, `${source.slice(0, 14)} took ${took.toFixed(0)} ms`);
  }
});

test("a table and a plain fallback block are named regions a keyboard can reach", () => {
  const [table] = render("| a | b |\n|---|---|");
  assert.equal(table.getAttribute("role"), "region");
  assert.equal(table.getAttribute("aria-label"), "Table");
  assert.equal(table.getAttribute("tabindex"), "0");
  const [big] = render("x".repeat(MARKDOWN_LIMIT + 1));
  assert.equal(big.getAttribute("aria-label"), "Text");
});

test("a zero-width joiner, non-joiner and soft hyphen are kept as typed, and every other hidden character is shown", () => {
  const typed = "👨\u200d👩\u200d👧 and می\u200cخواهم and co\u00adoperate";
  assert.equal(textOf(render(typed)), typed);
  assert.equal(textOf(render("a\u2060b\u202ec\ufeffd\u{e0041}")), "a<U+2060>b<U+202E>c<U+FEFF>d<U+E0041>");
});

test("a heading keeps its text, loses a closing run of hashes and is an empty heading when it has no text", () => {
  assert.deepEqual(shape(render("# One ##\n\n###### Six\n\n####### seven\n\n#nospace\n\n#")), ["h3", "h5", "p", "p", "h3"]);
  assert.equal(render("# One ##")[0].textContent, "One");
  assert.equal(render("# C#")[0].textContent, "C#");
  assert.equal(render("## a # b ##")[0].textContent, "a # b");
});
