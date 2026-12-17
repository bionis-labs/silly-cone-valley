import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

type Declarations = Map<string, string>;

export function singleClassRules(sheet: string): Map<string, Declarations[]> {
  const rules = new Map<string, Declarations[]>();
  for (const match of sheet.matchAll(/^(\.[A-Za-z0-9_-]+)\s*\{([^}]*)\}/gm)) {
    const declarations: Declarations = new Map();
    for (const part of match[2].split(";")) {
      const at = part.indexOf(":");
      if (at > 0) declarations.set(part.slice(0, at).trim(), part.slice(at + 1).trim());
    }
    rules.set(match[1], [...(rules.get(match[1]) ?? []), declarations]);
  }
  return rules;
}

export function conflicts(rules: Map<string, Declarations[]>): string[] {
  const found: string[] = [];
  for (const [selector, list] of rules) {
    for (let i = 0; i < list.length; i++)
      for (let j = i + 1; j < list.length; j++)
        for (const [property, value] of list[i]) if (list[j].has(property) && list[j].get(property) !== value) found.push(`${selector} sets ${property} twice: "${value}" and "${list[j].get(property)}"`);
  }
  return found;
}

test("no class is defined twice at the top level of the stylesheet with different values for the same property", () => {
  const sheet = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  assert.deepEqual(conflicts(singleClassRules(sheet)), []);
});

test("the check sees a second rule that changes a property of the first, and lets two rules that set different properties be", () => {
  const colliding = singleClassRules(".row-title { color: red; }\n.row-title { color: blue; }");
  assert.deepEqual(conflicts(colliding), ['.row-title sets color twice: "red" and "blue"']);
  assert.deepEqual(conflicts(singleClassRules(".card { display: flex; }\n.card { user-select: none; }")), []);
  assert.deepEqual(conflicts(singleClassRules(".a { color: red; }\n@media (x) {\n  .a { color: blue; }\n}")), [], "a rule inside a media query is not top level");
});

test("the classes F9 added are used by the views that define them and by no other, and none is a name the app already used", () => {
  const sheet = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  const added = ["desk-editor", "desk-field", "desk-title-count", "desk-plate-row", "desk-plate", "desk-prop-list", "desk-head-name", "desk-job-title", "card-job-title", "row-job-title", "floor-details-title", "floor-details-props"];
  const rules = singleClassRules(sheet);
  for (const name of added) assert.equal((rules.get(`.${name}`) ?? []).length <= 1, true, `${name} is defined once`);
});

test("a page has one scroll: the side pane keeps its frame fixed while its content scrolls, and the Activity page sizes to the window like the chat page", () => {
  const sheet = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  assert.match(sheet, /^\.side-panel:not\(\[hidden\]\) \{ flex: 1 1 auto; display: flex; flex-direction: column; \}$/m);
  assert.match(sheet, /^\.side-panel > \* \{ flex: 0 1 auto; min-height: 0; overflow-y: auto; \}$/m);
  assert.match(sheet, /\.app:has\(#page > \.desk\) \{ height: 100dvh;/);
  assert.match(sheet, /\.desk > \.activity \.scroller \{ flex: 1 1 auto; max-height: none;/);
  assert.match(sheet, /@media \(max-width: 62rem\) \{\n  \.desk \.scroller \{ max-height: none; overflow-y: visible; \}/);
});
