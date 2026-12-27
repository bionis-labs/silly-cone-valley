import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

import { h } from "../dom.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { pageHead, screenHead } from "./pagehead.ts";

installPage();

const asTest = (node: Element): TestElement => node as unknown as TestElement;

test("a page head has one focusable h1, a purpose, numbers as a description list and actions", () => {
  const { node, nodes } = pageHead({ title: "Inbox", purpose: "What needs you.", numbers: [{ label: "Waiting", value: 2 }], actions: [h("button", { type: "button" }, "Refresh")] });
  const head = asTest(node);
  assert.equal(head.tag, "header");
  assert.deepEqual(nodes, [node], "no crumb was asked for");
  assert.deepEqual(head.find("h1").map((heading) => [heading.textContent, heading.getAttribute("tabindex")]), [["Inbox", "-1"]]);
  assert.equal(head.find("p")[0].textContent, "What needs you.");
  assert.deepEqual(head.find("dt").map((term) => term.textContent), ["Waiting"]);
  assert.equal(head.find("dd")[0].textContent, "2");
  assert.equal(head.find("button")[0].textContent, "Refresh");
});

test("what a page head loads later has its place from the first paint", () => {
  const head = pageHead({ title: null, kind: "record", crumb: [h("a", { href: "#/goals" }, "Goals")], purpose: null, numbers: ["Running", "Pushed"], under: [h("div", { class: "chips" })] });
  const node = asTest(head.node);
  assert.deepEqual(head.nodes.map((part) => part.className), ["crumb", "page-head"]);
  assert.equal(head.title.textContent, "Loading…");
  assert.equal(head.purpose.hidden, false);
  assert.equal(head.purpose.textContent, "\u00a0");
  assert.equal(node.find("dl")[0].hidden, false);
  assert.deepEqual(node.find("dt").map((term) => term.textContent), ["Running", "Pushed"]);
  assert.deepEqual(node.find("dd").map((value) => value.textContent), ["Not known yet", "Not known yet"]);
  head.showNumbers([{ label: "Running", value: 1 }, { label: "Pushed", value: 0 }]);
  assert.deepEqual(node.find("dd").map((value) => value.textContent), ["1", "0"]);
});

test("a page head with no purpose hides the line, and takes one later", () => {
  const head = pageHead({ title: "Bare" });
  assert.equal(head.purpose.hidden, true);
  assert.equal(asTest(head.node).find("dl")[0].hidden, true);
});

test("only a number that changed ticks, never the first one a page shows", () => {
  const head = pageHead({ title: "Inbox", numbers: ["Waiting"] });
  const ticks = () => asTest(head.node).find("dd").map((value) => value.getAttribute("data-tick"));
  head.showNumbers([{ label: "Waiting", value: 4 }]);
  assert.deepEqual(ticks(), [null]);
  head.showNumbers([{ label: "Waiting", value: 5 }, { label: "Done", value: 2 }]);
  assert.deepEqual(ticks(), ["", null]);
  head.showNumbers([]);
  assert.equal(asTest(head.node).find("dl")[0].hidden, true);
});

test("a phone screen head is one line: the title and its action", () => {
  const { node, title } = screenHead({ title: "Skills", action: h("button", { type: "button" }, "Add") });
  assert.deepEqual((asTest(node).children as TestElement[]).map((child) => child.textContent), ["Skills", "Add"]);
  assert.equal(title.getAttribute("id"), "mobile-title");
});

test("no phone screen spends a line on a link back, the phone's own back does that", () => {
  const folder = new URL("./", import.meta.url);
  const screens = readdirSync(folder).filter((name) => name.startsWith("mobile") && name.endsWith(".ts") && !name.endsWith(".test.ts"));
  assert.ok(screens.length > 20);
  assert.deepEqual(screens.filter((name) => /mobile-back|back: \{/.test(readFileSync(new URL(name, folder), "utf8"))), []);
});

const ownTitle = new Set(["pagehead.ts", "floor.ts", "welcome.ts", "remoteconnections.ts"]);

test("every page and phone screen takes its header from here", () => {
  const folder = new URL("./", import.meta.url);
  const files = readdirSync(folder).filter((name) => name.endsWith(".ts") && !name.endsWith(".test.ts") && !ownTitle.has(name));
  const homemade = files.filter((name) => /h\(\s*"h1"|"(page-head|page-actions|page-numbers|screen-line|crumb)[ "]/.test(readFileSync(new URL(name, folder), "utf8")));
  assert.deepEqual(homemade, []);
});

test("the header's styles belong to the header, not to one page", () => {
  const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");
  const special = [...css.matchAll(/^([^{}\n]*\.(?:page-head|page-actions|screen-line)[^{]*)\{/gm)].map((match) => match[1]!.trim()).filter((selector) => /\.page-head[^ ]*:has\(\.|#/.test(selector));
  assert.deepEqual(special, []);
});
