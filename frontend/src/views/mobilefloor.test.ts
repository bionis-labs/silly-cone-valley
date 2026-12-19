import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { routeHref } from "../mobilemodel.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, run, task, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMobileFloor } from "./mobilefloor.ts";

const page = installPage();
const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");

const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\njared\tJared\tbuilder");
const longName = "Bartholomew ".repeat(7).trim().slice(0, 80);

function open(personas = roster, runs = [run("r1", "dinesh", { approvals: [approval("a1")] })], loaded = true) {
  page.reset({});
  const store = new Store();
  store.setPersonas(personas);
  if (loaded) store.load(deskOf(runs), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const screen = createMobileFloor(store);
  screen.render();
  const stop = store.subscribe(screen.render);
  const node = screen.node as unknown as TestElement;
  const rows = () => node.find("a").filter((link) => link.className === "person-row");
  return { store, node, rows, stop };
}

const rule = (selector: string): string => {
  const escaped = selector.replace(/[.[\]]/g, "\\$&");
  const match = new RegExp(`(?:^|\\n)${escaped} \\{([^}]*)\\}`).exec(css);
  assert.ok(match, `no rule for ${selector}`);
  return match[1]!;
};

test("the screen is one section with the heading People and one link row per person on the floor, in the List's order", () => {
  const { node, rows } = open();
  assert.equal(node.localName, "section");
  assert.equal(node.className, "mobile-screen mobile-floor");
  assert.equal(node.getAttribute("aria-labelledby"), "mobile-title");
  assert.equal(node.find("h1")[0]!.textContent, "Floor");
  assert.equal(node.find("h1")[0]!.getAttribute("tabindex"), "-1");
  assert.deepEqual(rows().map((row) => row.getAttribute("data-id")), ["dinesh", "erlich", "jared"]);
  assert.equal(node.find("ul").filter((list) => list.className === "person-list").length, 1);
  assert.equal(node.find("li").filter((item) => item.getAttribute("data-persona-id") === null).length, 3);
});

test("a row has the bust, the name, the state chip word with its glyph and the one line, and links to the person's talk screen", () => {
  const { rows } = open();
  const row = rows().find((link) => link.getAttribute("data-id") === "erlich")!;
  assert.equal(row.getAttribute("href"), routeHref("talk", "erlich"));
  assert.equal(row.find("span").filter((part) => part.className.split(" ")[0] === "bust").length, 1);
  assert.equal(row.find("img").length, 1);
  assert.equal(row.find("span").find((part) => part.className === "person-name")!.textContent, "Erlich");
  const chip = row.find("span").find((part) => part.className === "chip")!;
  assert.equal(chip.textContent, "Idle");
  assert.equal(chip.find("svg").length, 1);
  assert.ok(row.find("span").some((part) => part.className === "person-line"));
});

test("a row is read as the name, the state and the line, each its own phrase, not run together", () => {
  const { rows } = open();
  for (const row of rows()) {
    const part = (name: string) => row.find("span").find((piece) => piece.className.split(" ")[0] === name)!.textContent;
    const words = [part("person-name"), part("chip"), part("person-line")].filter((text) => text !== "");
    assert.equal(row.getAttribute("aria-label"), words.join(", "));
  }
  assert.ok(rows().length > 1);
});

test("a person who needs the owner has the signal chip with the words Needs you and a glyph, not only a colour", () => {
  const { rows } = open();
  const row = rows().find((link) => link.getAttribute("data-id") === "dinesh")!;
  assert.equal(row.getAttribute("data-state"), "needs_you");
  const chip = row.find("span").find((part) => part.className === "chip")!;
  assert.equal(chip.getAttribute("data-tone"), "signal");
  assert.equal(chip.textContent, "Needs you");
  assert.equal(chip.find("svg").length, 1);
  const calm = rows().find((link) => link.getAttribute("data-id") === "jared")!;
  assert.notEqual(calm.getAttribute("data-state"), "needs_you");
});

test("a person sent home is not listed, and is dropped from the list when it happens", () => {
  const { store, node, rows } = open();
  assert.equal(rows().length, 3);
  store.dismissed("jared");
  assert.deepEqual(rows().map((row) => row.getAttribute("data-id")), ["dinesh", "erlich"]);
  assert.deepEqual(node.find("li").filter((item) => item.getAttribute("data-persona-id") !== null).map((item) => item.getAttribute("data-persona-id")), ["jared"]);
});

test("the list follows the store: a person who is hired later gets a row", () => {
  const { store, rows } = open();
  store.hired({ id: "laurie", name: "Laurie", role: "researcher" });
  assert.ok(rows().some((row) => row.getAttribute("data-id") === "laurie"));
});

test("a rebuild keeps the focus on the row that had it", () => {
  const { store, rows } = open();
  rows().find((row) => row.getAttribute("data-id") === "erlich")!.focus();
  store.hired({ id: "laurie", name: "Laurie", role: "researcher" });
  assert.equal(page.fake.activeElement, rows().find((row) => row.getAttribute("data-id") === "erlich"));
});

test("before the desk has loaded the screen says so and lists nobody, and an empty floor says that", () => {
  const loading = open(roster, [], false);
  assert.equal(loading.rows().length, 0);
  assert.equal(loading.node.find("div").some((part) => part.getAttribute("role") === "status"), true);
  const empty = open([]);
  assert.equal(empty.rows().length, 0);
  assert.equal(empty.node.find("div").some((part) => part.className.includes("empty-state")), true);
  assert.equal(empty.node.find("ul")[0]!.hidden, true);
  assert.equal(loading.node.find("ul")[0]!.hidden, true);
});

test("an 80 character name keeps its words and the row can shrink: the CSS cuts the name and the line and the row, the list and the screen have min-width 0", () => {
  assert.equal(longName.length, 80);
  const { rows } = open(team(`erlich\tErlich\thost\nlong\t${longName}\tbuilder`));
  const row = rows().find((link) => link.getAttribute("data-id") === "long")!;
  assert.equal(row.find("span").find((part) => part.className === "person-name")!.textContent, longName);
  assert.match(rule(".person-row"), /min-width: 0/);
  assert.match(rule(".mobile-floor"), /min-width: 0/);
  assert.match(rule(".person-list"), /min-width: 0/);
  assert.match(rule(".person-list > li"), /min-width: 0/);
  const name = rule(".person-name");
  assert.match(name, /overflow: hidden/);
  assert.match(name, /text-overflow: ellipsis/);
  assert.match(name, /white-space: nowrap/);
  assert.match(rule(".person-line"), /overflow: hidden/);
});

test("a row is a touch target, has no inline style and the page imports no hand sprites", () => {
  const { node, rows } = open();
  assert.match(rule(".person-row"), /min-height: var\(--touch\)/);
  for (const part of node.find("*")) assert.equal(part.getAttribute("style"), null);
  assert.equal(rows().length, 3);
  const source = readFileSync(new URL("./mobilefloor.ts", import.meta.url), "utf8");
  assert.doesNotMatch(source, /hands|palette|hologram|dock|floorpopover|drag/i);
});

const T0 = Date.parse("2026-12-14T12:00:00Z");

function openDone() {
  page.reset({});
  const store = new Store();
  let clock = T0;
  store.now = () => clock;
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([task("t1", { persona_id: "dinesh", state: "merged", goal_id: "g1" })]), usage: {} as never, goals: [] });
  store.doneMarks = [{ taskId: "t1", at: T0 - 59_990, cause: "verified" }];
  const screen = createMobileFloor(store);
  screen.render();
  const word = () => (screen.node as unknown as TestElement).find("a").find((link) => link.getAttribute("data-id") === "dinesh")!.find("span").find((part) => part.className === "chip")!.textContent;
  return { screen, word, advance: (ms: number) => (clock += ms) };
}

test("a Done word ages out by itself when its time is up, with no store event", async () => {
  const { screen, word, advance } = openDone();
  assert.equal(word(), "Done");
  advance(100);
  await page.settle();
  assert.equal(word(), "Idle");
  screen.stop();
});

test("stop cancels the wake, so a stopped screen is not painted again", async () => {
  const { screen, word, advance } = openDone();
  assert.equal(word(), "Done");
  screen.stop();
  advance(100);
  await page.settle();
  assert.equal(word(), "Done");
});
