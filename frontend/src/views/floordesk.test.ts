import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import { decodeEvent } from "../events.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { withCanvases } from "../testing/canvas.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const dress = (id: string, extra: Partial<Persona>): Persona[] => roster.map((person) => (person.id === id ? { ...person, ...extra } : person));

function open(personas: Persona[]) {
  fake.activeElement = null;
  const t = testStage(fake, { narrow: false, width: 600, height: 500 });
  const store = new Store();
  store.setPersonas(personas);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, store, host, stop };
}

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const rowOf = (host: TestElement, id: string) => host.find("tr").find((row) => row.getAttribute("data-state") !== null && row.find("a")[0].getAttribute("href") === `#/team/${id}`)!;
const popupOf = (host: TestElement, kind: string) => host.find("section").find((node) => node.getAttribute("data-popup") === kind)!;
const tagOf = (host: TestElement, id: string) => byClass(host, "div", "floor-stage")[0].find("button").find((node) => node.id === `tag-${id}`)!;
const event = (type: string, data: Record<string, unknown>, seq: number) => {
  const decoded = decodeEvent({ seq, type, v: 1, at: "2026-12-04T12:00:00Z", data });
  assert.ok(decoded, type);
  return decoded;
};

test("the List shows a title under the name as text, and nothing when there is none", () => {
  const { host } = open(dress("dinesh", { title: "Chief of Vibes" }));

  const row = rowOf(host, "dinesh");
  const titles = row.find("span").filter((node) => node.className === "meta row-job-title");
  assert.equal(titles.length, 1);
  assert.equal(titles[0].textContent, "Chief of Vibes");
  assert.equal(rowOf(host, "gilfoyle").find("span").filter((node) => node.className === "meta row-job-title").length, 0);
});

test("the Map tag's name says the title right after the name and before the state", () => {
  const { host } = open(dress("dinesh", { title: "Chief of Vibes" }));

  const label = tagOf(host, "dinesh").getAttribute("aria-label")!;
  assert.match(label, /^\u2068Dinesh\u2069, \u2068Chief of Vibes\u2069, [a-z ]+/);
  assert.doesNotMatch(tagOf(host, "gilfoyle").getAttribute("aria-label")!, /Chief of Vibes/);
});

test("Details gives the title as text and the props as a list of words, and the close-up is drawn with them", () => {
  const restore = withCanvases(fake);
  const { host, t } = open(dress("dinesh", { title: "Chief of Vibes", props: ["books", "plant", "rocket"] }));
  tagOf(host, "dinesh").fire("click");
  t.flush();
  restore();

  const details = popupOf(host, "details");
  assert.equal(byClass(details, "p", "floor-details-title")[0].textContent, "Title: Chief of Vibes");
  const list = byClass(details, "ul", "floor-details-props")[0];
  const label = byClass(details, "p", "floor-details-props-label")[0];
  assert.equal(label.textContent, "Desk props", "a visible label");
  assert.equal(list.getAttribute("aria-labelledby"), label.id);
  assert.deepEqual(list.find("li").map((item) => item.textContent), ["Plant", "Books"], "in the engine's order, and a prop this page does not know is not listed");
});

test("Details has no title line and no props list for a desk with neither", () => {
  const restore = withCanvases(fake);
  const { host, t } = open(roster);
  tagOf(host, "gilfoyle").fire("click");
  t.flush();
  restore();

  const details = popupOf(host, "details");
  assert.equal(byClass(details, "p", "floor-details-title").length, 0);
  assert.equal(byClass(details, "ul", "floor-details-props").length, 0);
});

test("a title and props set while the page is open reach the List, the tag and Details, and clearing them takes them away", () => {
  const restore = withCanvases(fake);
  const { host, store, t } = open(roster);
  tagOf(host, "dinesh").fire("click");
  t.flush();

  store.ingest(event("persona.title_set", { persona_id: "dinesh", title: "Head of Snacks" }, 5));
  store.ingest(event("persona.props_set", { persona_id: "dinesh", props: ["mug", "lamp"] }, 6));
  t.flush();
  const shown = {
    row: rowOf(host, "dinesh").find("span").filter((node) => node.className === "meta row-job-title").map((node) => node.textContent),
    tag: tagOf(host, "dinesh").getAttribute("aria-label")!,
    title: byClass(host, "p", "floor-details-title").map((node) => node.textContent),
    props: byClass(host, "ul", "floor-details-props")[0]?.find("li").map((item) => item.textContent),
  };
  store.ingest(event("persona.title_set", { persona_id: "dinesh", title: null }, 7));
  store.ingest(event("persona.props_set", { persona_id: "dinesh", props: [] }, 8));
  t.flush();
  const cleared = {
    row: rowOf(host, "dinesh").find("span").filter((node) => node.className === "meta row-job-title").length,
    tag: tagOf(host, "dinesh").getAttribute("aria-label")!,
    title: byClass(host, "p", "floor-details-title").length,
    props: byClass(host, "ul", "floor-details-props").length,
  };
  restore();

  assert.deepEqual(shown.row, ["Head of Snacks"]);
  assert.match(shown.tag, /Head of Snacks/);
  assert.deepEqual(shown.title, ["Title: Head of Snacks"]);
  assert.deepEqual(shown.props, ["Mug", "Desk lamp"]);
  assert.equal(cleared.row, 0);
  assert.doesNotMatch(cleared.tag, /Head of Snacks/);
  assert.equal(cleared.title, 0);
  assert.equal(cleared.props, 0);
});

test("a hostile title is text on the List, in the tag name and in Details, and never an element", () => {
  const hostile = "<img src=x onerror=alert(1)>";
  const restore = withCanvases(fake);
  const { host, t } = open(dress("dinesh", { title: hostile }));
  tagOf(host, "dinesh").fire("click");
  t.flush();
  restore();

  assert.equal(host.find("img").filter((node) => node.getAttribute("src") === "x").length, 0);
  assert.ok(rowOf(host, "dinesh").textContent.includes(hostile));
  assert.ok(tagOf(host, "dinesh").getAttribute("aria-label")!.includes(hostile));
  assert.equal(byClass(host, "p", "floor-details-title")[0].textContent, `Title: ${hostile}`);
});

test("a stored title with a hidden character, or one in another script, is shown as text with the hidden character spelled out, and is clipped on the Map", () => {
  const restore = withCanvases(fake);
  const { host, t } = open(dress("dinesh", { title: "a\u200bb Ωmega" }));
  tagOf(host, "dinesh").fire("click");
  t.flush();
  restore();

  const shown = "a<U+200B>b Ωmega";
  assert.equal(rowOf(host, "dinesh").find("span").filter((node) => node.className === "meta row-job-title")[0].textContent, shown);
  assert.ok(tagOf(host, "dinesh").getAttribute("aria-label")!.includes(shown));
  assert.equal(byClass(host, "p", "floor-details-title")[0].textContent, `Title: ${shown}`);
});
