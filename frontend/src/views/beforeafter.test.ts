import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { pairsOf, parseShare } from "../sharemodel.ts";
import { installPage } from "../testing/pageenv.ts";
import { drag, loadPictures, only, pairFiles, rangesIn } from "../testing/pairs.ts";
import { TestElement } from "../testing/testdom.ts";
import { beforeAfter } from "./beforeafter.ts";

const page = installPage();
const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");

const share = () => parseShare({ id: "s1", title: "Settings", files: pairFiles(1, 1, "Settings, dark") })!;

function mount(options: Parameters<typeof beforeAfter>[1] = {}) {
  page.reset({});
  const host = new TestElement("div", page.fake);
  host.append(beforeAfter(pairsOf(share())[0]!, options) as unknown as TestElement);
  const figure = () => host.find("figure")[0]!;
  const frame = () => only(host.find("div"), (node) => node.className === "ba-frame");
  return { host, figure, frame };
}

test("the slider shows two pictures named by side and a range over them at 50", () => {
  const { host, frame } = mount();
  assert.deepEqual(host.find("img").map((img) => [img.getAttribute("alt"), img.getAttribute("src"), img.getAttribute("loading")]), [["Before: Settings, dark", "/shared/s1/1/before-1.png", "lazy"], ["After: Settings, dark", "/shared/s1/2/after-1.png", "lazy"]]);
  const [range] = rangesIn(host);
  assert.equal(range!.getAttribute("aria-label"), "Settings, dark, before and after");
  assert.deepEqual([range!.getAttribute("min"), range!.getAttribute("max"), range!.value], ["0", "100", "50"]);
  assert.equal(range!.getAttribute("aria-valuetext"), "50% before");
  assert.equal(frame().style["--wipe"], "50%");
  assert.ok(host.find("figcaption")[0]!.textContent.includes("Settings, dark"));
  const sides = host.find("div").filter((node) => node.className === "ba-side");
  assert.deepEqual(sides.map((node) => [node.getAttribute("data-side"), only(node.find("span"), (span) => span.className === "ba-word").textContent]), [["before", "Before"], ["after", "After"]]);
});

test("dragging the handle wipes to that point and says how much is the before picture", () => {
  const { host, frame } = mount();
  const [range] = rangesIn(host);
  drag(range!, 20);
  assert.equal(frame().style["--wipe"], "20%");
  assert.equal(range!.getAttribute("aria-valuetext"), "20% before");
});

test("two pictures of one shape and different pixels share a box no larger than the smaller one", () => {
  const { host, figure } = mount();
  assert.equal(figure().getAttribute("data-shape"), null);
  loadPictures(host, [800, 500], [1600, 1010]);
  assert.equal(figure().getAttribute("data-shape"), "one");
  assert.equal(figure().style["--natural"], "800px");
  assert.equal(figure().style["--ratio"], "1.6");
  assert.equal(rangesIn(host).length, 1);
});

test("the box is not sized until both pictures are read", () => {
  const { host, figure } = mount();
  const before = only(host.find("img"), (img) => img.getAttribute("alt")!.startsWith("Before"));
  Object.assign(before, { naturalWidth: 800, naturalHeight: 500 });
  before.fire("load");
  assert.equal(figure().getAttribute("data-shape"), null);
});

test("sizing the box goes through the view that has to keep its place", () => {
  const seen: (string | null)[] = [];
  const { host, figure } = mount({
    around: (size) => {
      seen.push(figure().getAttribute("data-shape"));
      size();
      seen.push(figure().getAttribute("data-shape"));
    },
  });
  loadPictures(host);
  assert.deepEqual(seen, [null, "one"]);
});

test("two pictures of different proportions have no handle and stand apart", () => {
  const { host, figure } = mount();
  loadPictures(host, [800, 500], [800, 520]);
  assert.equal(figure().getAttribute("data-shape"), "apart");
  assert.equal(rangesIn(host).length, 0);
  assert.equal(host.find("img").length, 2);
});

test("a picture that cannot be read says so and offers its download, and the other can still be opened", () => {
  const { host } = mount();
  only(host.find("img"), (img) => img.getAttribute("alt")!.startsWith("After")).fire("error");
  assert.ok(host.textContent.includes("The after picture could not be read."));
  const link = only(host.find("a"), (node) => node.textContent === "Download");
  assert.equal(link.getAttribute("href"), "/shared/s1/2/after-1.png?download=1");
  assert.equal(link.getAttribute("download"), "after-1.png");
  assert.equal(link.getAttribute("aria-label"), "Download the after picture: Settings, dark");
  assert.equal(rangesIn(host).length, 0);
  assert.equal(host.find("img").length, 0);
  assert.deepEqual(host.find("button").map((button) => button.textContent), ["Open the before picture"]);
});

test("each picture opens full size, with the other one a step away", () => {
  const { host } = mount();
  const buttons = host.find("button");
  assert.deepEqual(buttons.map((button) => button.textContent), ["Open the before picture", "Open the after picture"]);
  assert.deepEqual(buttons.map((button) => button.getAttribute("aria-label")), ["Open the before picture full size: Settings, dark", "Open the after picture full size: Settings, dark"]);
  for (const [at, src, step] of [[0, "/shared/s1/1/before-1.png", "(1 of 2)"], [1, "/shared/s1/2/after-1.png", "(2 of 2)"]] as const) {
    buttons[at]!.fire("click");
    const dialog = page.body.find("dialog").at(-1)!;
    assert.equal(only(dialog.find("img"), () => true).getAttribute("src"), src);
    assert.ok(dialog.textContent.includes(step));
  }
});

const ruleOf = (selector: string): string => {
  const at = css.indexOf(`\n${selector} {`);
  assert.ok(at >= 0, `no rule for ${selector}`);
  return css.slice(at, css.indexOf("}", at));
};

test("a finger dragging up or down still scrolls the page", () => {
  assert.match(ruleOf(".ba-range"), /touch-action: pan-y/);
});

test("a side's word goes when its part is too narrow to hold it", () => {
  assert.match(ruleOf(".ba-part"), /container-type: inline-size/);
  assert.match(css, /@container \(max-width: [\d.]+rem\) \{ \.ba-word \{ display: none; \} \}/);
});

test("keyboard focus shows on the handle, and forced colours keep the line and that cue", () => {
  assert.match(ruleOf(".ba-frame:has(.ba-range:focus-visible) .ba-line::before"), /background: var\(--focus\)/);
  assert.match(css, /@media \(forced-colors: active\) \{\s*\.ba-line::before \{[^}]*CanvasText/);
  assert.match(css, /\n  \.ba-frame:has\(\.ba-range:focus-visible\) \.ba-line::before \{ background: Highlight; \}/);
});

test("a picture that cannot be read also changes the box through the view that keeps its place", () => {
  let held = 0;
  const { host } = mount({
    around: (change) => {
      const frames = host.find("div").filter((node) => node.className === "ba-frame").length;
      change();
      held += frames - host.find("div").filter((node) => node.className === "ba-frame").length;
    },
  });
  only(host.find("img"), () => true).fire("error");
  assert.equal(held, 1);
});

test("a touch the page takes to scroll puts the handle back where it was", () => {
  const { host, frame } = mount();
  const [range] = rangesIn(host);
  drag(range!, 80);
  range!.fire("pointerdown");
  drag(range!, 30);
  range!.fire("pointercancel");
  assert.equal(range!.value, "80");
  assert.equal(frame().style["--wipe"], "80%");
  assert.equal(range!.getAttribute("aria-valuetext"), "80% before");
});

test("two unreadable pictures say which is which", () => {
  const { host } = mount();
  for (const img of host.find("img")) img.fire("error");
  assert.deepEqual(host.find("p").map((node) => node.textContent), ["The before picture could not be read. Download", "The after picture could not be read. Download"]);
});

test("each side is cut from its own edge", () => {
  assert.match(ruleOf('.ba[data-shape="one"] .ba-side[data-side="before"] img'), /clip-path: inset\(0 calc\(100% - var\(--wipe\)\) 0 0\)/);
  assert.match(ruleOf('.ba[data-shape="one"] .ba-side[data-side="after"] img'), /clip-path: inset\(0 0 0 var\(--wipe\)\)/);
});

test("the knob stops at both ends of the picture while the line goes on to the edge", () => {
  assert.match(ruleOf(".ba-line"), /inset: 0;.*overflow: hidden/);
  assert.match(ruleOf(".ba-line::before"), /left: clamp\(1px, var\(--wipe\), 100% - 1px\)/);
  assert.match(ruleOf(".ba-line::after"), /left: clamp\(var\(--knob\) \/ 2, var\(--wipe\), 100% - var\(--knob\) \/ 2\)/);
});

test("the side words stand on a solid ground with a light edge", () => {
  assert.match(ruleOf(".ba-word"), /border: 1px solid rgb\(255 255 255 \/ [\d.]+\);.*background: #06040e;/);
});

test("the open buttons' words start at the picture's edge, on touch targets as large as before", () => {
  assert.match(ruleOf(".ba-actions"), /margin-inline-start: calc\(-0\.375rem - 1px\)/);
});

test("on a push card four pictures stay low enough to keep the buttons near", () => {
  assert.match(ruleOf('.ba-card li .ba[data-shape="one"] .ba-frame'), /width: min\(100%, var\(--natural\), 34dvh \* var\(--ratio\)\)/);
  assert.match(ruleOf(".ba-card .ba .ba-side"), /34dvh \* var\(--ratio\)/);
  const weight = (selector: string) => (selector.match(/\.[a-z-]+|\[[^\]]+\]/g) ?? []).length * 100 + (selector.match(/(^| )[a-z]+/g) ?? []).length;
  const card = '.ba-card li .ba[data-shape="one"] .ba-frame';
  const phone = 'html[data-mobile] .ba[data-shape="one"] .ba-frame';
  assert.ok(weight(card) >= weight(phone) && css.indexOf(`\n${card} {`) > css.indexOf(`\n${phone} {`), "the card's height cap beats the phone's width rule");
  assert.match(ruleOf("html[data-mobile] .ba-task"), /min-height: 2\.75rem/);
  assert.match(ruleOf(".ba-card-list"), /minmax\(min\(100%, max\(20rem, 40%\)\), 1fr\)/);
});

test("on a push card the caption is no wider than its picture, and Show more starts at the picture's edge", () => {
  assert.match(ruleOf('.ba-card .ba[data-shape="one"]'), /max-width: max\(22rem, min\(var\(--natural\), 34dvh \* var\(--ratio\)\)\)/);
  assert.match(ruleOf('.ba-card .ba[data-shape="apart"]'), /max-width: none/);
  assert.match(ruleOf(".ba-more"), /padding-inline: 0\.375rem; margin-inline-start: calc\(-0\.375rem - 1px\)/);
});

test("pictures standing apart are in the page in the order they are seen", () => {
  assert.doesNotMatch(css, /\.ba\[data-shape="apart"\][^{]*\{[^}]*(\border:|grid-column:|grid-row:)/);
});

test("in a low window the viewer keeps the pictures their height and scrolls", () => {
  assert.match(ruleOf(".share-panel:has(> .ba)"), /flex: 1 0 auto/);
  assert.match(ruleOf(".share-pane:has(> .share-panel > .ba)"), /overflow-y: auto/);
  assert.doesNotMatch(ruleOf(".share-panel > .ba"), /min-height: 0|overflow/);
});
