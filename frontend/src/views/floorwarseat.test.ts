import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Room } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, room, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement, type FakeEvent } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

function open(rooms: Room[] = []) {
  fake.activeElement = null;
  const t = testStage(fake, { narrow: false, width: 1000, height: 760 });
  const store = new Store();
  store.setPersonas(roster);
  const load = (list: Room[]) => store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: list } });
  load(rooms);
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    host,
    set(list: Room[]) {
      load(list);
      t.flush();
    },
  };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const region = (host: TestElement) => byClass(host, "section", "floor-region")[0];
const tags = (host: TestElement) => byClass(host, "div", "floor-stage")[0].find("button").filter((node) => node.className === "floor-tag");
const tagOf = (host: TestElement, id: string) => tags(host).find((node) => node.id === `tag-${id}`)!;
const groups = (host: TestElement) => byClass(host, "div", "floor-tags")[0].find("div").filter((node) => node.className === "floor-group");
const details = (host: TestElement) => host.find("section").find((node) => node.className.split(" ").includes("floor-details"))!;
const press = (h: Harness, key: string): FakeEvent => region(h.host).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
const names = (host: TestElement) => groups(host).map((group) => group.getAttribute("aria-label"));
const tabStops = (host: TestElement) => tags(host).filter((node) => node.getAttribute("tabindex") === "0").map((node) => node.id);

test("with a live room the tags of its three people form the Fishbowl's group, each persona has one tag, and the group names count the people where they sit", () => {
  const h = open([room("r1")]);

  assert.equal(tags(h.host).length, 15);
  assert.equal(new Set(tags(h.host).map((node) => node.id)).size, 15);
  assert.deepEqual(names(h.host), ["Stealth garage, 10 personas", "Bansuri, 1 persona", "Fife, 1 persona", "Fishbowl, 3 personas"]);
  assert.match(tagOf(h.host, "dinesh").getAttribute("aria-label") ?? "", /Fishbowl\.$/);
});

test("roving focus reaches every persona exactly once, in the room order, and keeps one tab stop", () => {
  const h = open([room("r1")]);
  const visited: string[] = [];
  tagOf(h.host, "richard").focus();
  press(h, "Home");
  assert.equal(fake.activeElement?.id, "tag-richard", "the first tag is the first of the bullpen now that Erlich has left the Pitch deck");
  for (let i = 0; i < 14; i++) {
    visited.push(fake.activeElement!.id);
    const before = fake.activeElement;
    press(h, "PageDown");
    if (fake.activeElement === before) break;
  }
  assert.equal(tabStops(h.host).length, 1);
  press(h, "End");
  assert.equal(fake.activeElement?.id, "tag-gilfoyle", "the last tag is the last of the Fishbowl's group");
  press(h, "PageUp");
  assert.equal(fake.activeElement?.id, "tag-laflamme", "a room up is Fife");
  press(h, "PageDown");
  assert.equal(fake.activeElement?.id, "tag-erlich", "a room down is the Fishbowl's first");
  assert.deepEqual(visited, ["tag-richard", "tag-laurie", "tag-laflamme", "tag-erlich"], "Page Down steps room by room: bullpen, Bansuri, Fife, Fishbowl");
});

test("an arrow key moves between the three seated by where they sit, across the table", () => {
  const h = open([room("r1")]);
  tagOf(h.host, "dinesh").focus();
  press(h, "ArrowRight");
  assert.equal(fake.activeElement?.id, "tag-erlich");
  press(h, "ArrowRight");
  assert.equal(fake.activeElement?.id, "tag-gilfoyle");
  press(h, "ArrowLeft");
  assert.equal(fake.activeElement?.id, "tag-erlich");
});

test("the selection and the Details follow the persona into the Fishbowl and back to the desk", () => {
  const h = open();
  tagOf(h.host, "dinesh").focus();
  tagOf(h.host, "dinesh").fire("click");
  assert.match(details(h.host).textContent, /builder, Stealth garage/);
  h.set([room("r1")]);
  assert.equal(tagOf(h.host, "dinesh").getAttribute("aria-pressed"), "true");
  assert.match(details(h.host).textContent, /builder, Fishbowl/);
  assert.match(details(h.host).textContent, /War room: Topic r1/);
  h.set([room("r1", { state: "decided" })]);
  assert.equal(tagOf(h.host, "dinesh").getAttribute("aria-pressed"), "true");
  assert.match(details(h.host).textContent, /builder, Stealth garage/);
});

test("the focus on a seated persona's tag stays through the room opening and ending", () => {
  const h = open();
  tagOf(h.host, "gilfoyle").focus();
  h.set([room("r1")]);
  assert.equal(fake.activeElement?.id, "tag-gilfoyle");
  h.set([]);
  assert.equal(fake.activeElement?.id, "tag-gilfoyle");
  assert.deepEqual(tabStops(h.host), ["tag-gilfoyle"]);
});

test("the List says where each of the three sits and keeps the Bikeshed's line", () => {
  const h = open([room("r1", { topic: "Who owns the limiter" })]);
  const rows = h.host.find("tr").filter((row) => /Dinesh|Gilfoyle|Erlich/.test(row.textContent));
  const text = rows.map((row) => row.textContent).join("|");

  assert.equal(rows.length, 3);
  assert.match(text, /builder, Fishbowl/);
  assert.match(text, /Bikeshed: Who owns the limiter, with Gilfoyle/);
});
