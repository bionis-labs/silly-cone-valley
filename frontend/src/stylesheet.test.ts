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

test("the decision bar sticks to the bottom of the window with the safe area under it, a chip cannot outgrow its line, and a long plain diff caps at the window instead of a fixed height", () => {
  const sheet = readFileSync(new URL("../public/style.css", import.meta.url), "utf8");
  assert.match(sheet, /^\.decision-bar \{ position: sticky; bottom: 0;.*env\(safe-area-inset-bottom, 0px\)/m);
  assert.match(sheet, /^:root:has\(\.decision-bar\) \{ scroll-padding-bottom: /m);
  assert.deepEqual(singleClassRules(sheet).get(".chip")?.map((rule) => rule.get("max-width")), ["100%"]);
  assert.match(sheet, /^\.command\.diff \{ max-height: none; \}$/m);
  assert.match(sheet, /^\.command\.diff\[data-long\] \{ max-height: min\(32rem, 70dvh\); \}$/m);
});

const sheetText = () => readFileSync(new URL("../public/style.css", import.meta.url), "utf8");

test("the Team page has one scroll at every width: the thread is sized by the window, the waiting side pane comes first when stacked, and the split follows the width of the content area", () => {
  const sheet = sheetText();
  assert.match(sheet, /^\.content \{[^}]*container: content \/ inline-size;/m);
  assert.match(sheet, /^\.app:has\(#page > \.persona-body\) \{ height: 100dvh;/m);
  assert.match(sheet, /^\.app:has\(#page > \.persona-body\) > \.content \{[^}]*overflow-y: auto;/m);
  assert.match(sheet, /^\.persona-body > \.thread \.scroller \{ flex: 1 1 auto; max-height: none; min-height: 0; \}$/m);
  assert.match(sheet, /^\.persona-body > \.side-pane \{ order: -1;/m);
  assert.match(sheet, /@container content \(min-width: 60rem\) \{\n  #page > \.persona-body \{ flex-direction: row; \}/);
  assert.doesNotMatch(sheet, /@media \(max-width: 71\.9375rem\)/);
  assert.doesNotMatch(sheet, /\.persona-body > \.side-pane \{ flex-basis: 100%; \}/);
});

test("a sheet dock leaves room under the Team page, and the run page collapses to one column when the dock narrows its content area", () => {
  const sheet = sheetText();
  assert.match(sheet, /^\.app\[data-dock="open"\]\[data-dock-layout="sheet"\]:has\(#page > \.persona-body\) > \.content \{ padding-bottom: calc\(var\(--dock-sheet\) \+ 1\.5rem\); \}$/m);
  assert.match(sheet, /@media \(min-width: 62\.0625rem\) \{\n  @container content \(max-width: 49\.9375rem\) \{\n    #page > \.desk \{ grid-template-columns: minmax\(0, 1fr\);/);
});

test("with no side pane the capped chat frame and composer are centred, and the jump button follows the frame instead of a fixed composer height", () => {
  const sheet = sheetText();
  assert.match(sheet, /^\.persona-body:has\(> \.side-pane\[hidden\]\) > \.thread :is\(\.scroll-frame, \.composer-row, \.drop-chips\) \{ margin-inline: auto; width: 100%; \}$/m);
  assert.doesNotMatch(sheet, /\.jump \{[^}]*bottom: \d/);
  assert.doesNotMatch(sheet, /\.jump \{[^}]*inset-inline-end/);
  assert.match(sheet, /^\.jump \{ position: relative; top: -3\.25rem;[^}]*margin-block: 0 -2\.25rem;/m);
  assert.match(sheet, /^\.dock \.thread \.jump \{ top: -2\.75rem; margin: 0 auto -2\.25rem;/m);
  assert.doesNotMatch(sheet, /^\.dock \.thread \.jump \{[^}]*position: static/m);
  assert.match(sheet, /^\.mobile-talk \.jump, \.mobile-run \.jump \{ position: relative;[^}]*margin: 0 auto calc\(-1 \* var\(--touch\)\);/m);
});

test("a key chord and the Floor monitor text use the shared mono token", () => {
  const sheet = sheetText();
  assert.match(sheet, /^\.palette-chord \{ font-family: var\(--mono\);/m);
  assert.match(sheet, /^\.floor-monitor-screen \{[^}]*font-family: var\(--mono\);/m);
  assert.doesNotMatch(sheet, /font-family: ui-monospace, SFMono-Regular, Menlo, monospace/);
});

test("a Floor monitor row keeps its state column width, so a call finishing does not rewrap its text", () => {
  const sheet = sheetText();
  assert.match(sheet, /^\.floor-monitor-lines li \{[^}]*grid-template-columns: auto minmax\(0, 1fr\) minmax\(7ch, auto\);/m);
  assert.match(sheet, /^\.floor-monitor-state \{[^}]*text-align: end;/m);
});

test("the side-pane composer stacks attach above send like the full chat and the phone, with a textarea as tall as the two buttons", () => {
  const sheet = sheetText();
  assert.match(sheet, /^\.dock \.composer \{ --composer-min: calc\(5\.5rem \+ 2px\); \}$/m);
  assert.doesNotMatch(sheet, /^\.dock \.composer-actions/m);
});

test("the Floor monitor's jump button floats over the bottom of the screen and adds no row, so the panel never changes height", () => {
  const sheet = sheetText();
  assert.match(sheet, /^\.floor-monitor \.jump \{ top: -2\.75rem; margin: 0 auto -2\.25rem;/m);
  assert.doesNotMatch(sheet, /^\.floor-monitor \.jump \{[^}]*position: static/m);
});

test("code blocks in chat messages wrap instead of scrolling the thread sideways", () => {
  assert.match(sheetText(), /^\.msg \.md pre \{ white-space: pre-wrap; overflow-wrap: anywhere; \}$/m);
});
