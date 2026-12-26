import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
const rule = (selector: string): string => css.match(new RegExp(`(?:^|\\n)${selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")} \\{([^}]*)\\}`))?.[1] ?? "";

test("a long path never runs past its card: every page wraps by default, and a path beside chips, in a file list or in a check may break anywhere", () => {
  assert.match(rule("body"), /overflow-wrap: break-word/);
  const inRows = rule(".chips > :not(.chip), .files .mono, .check-name");
  assert.match(inRows, /min-width: 0/);
  assert.match(inRows, /overflow-wrap: anywhere/);
});
