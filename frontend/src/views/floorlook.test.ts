import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import { bustUrl } from "../bust.ts";
import { decodeEvent } from "../events.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { withCanvases } from "../testing/canvas.ts";
import { type Recorded } from "../testing/recording.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import type { Look } from "../voxel.js";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const own: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", outfit: "ziphoodie", acc: ["headset", "freckles"] };
const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true, look: own };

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

const rowOf = (host: TestElement, id: string) => host.find("tr").find((row) => row.getAttribute("data-state") !== null && row.find("a")[0].getAttribute("href") === `#/team/${id}`)!;
const plateOf = (row: TestElement) => row.find("span").find((node) => node.className.startsWith("bust"))!;
const srcOf = (row: TestElement) => plateOf(row).find("img")[0].getAttribute("src");
const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const tag = (host: TestElement, id: string) => byClass(host, "div", "floor-stage")[0].find("button").find((node) => node.id === `tag-${id}`)!;
const paintedBy = (call: string) => (made: Recorded[], colour: string) => made.some((canvas) => canvas.calls.some((entry) => entry.name === call && entry.fill === colour));
const paintedWith = paintedBy("fill");
const mapPainted = paintedBy("fillRect");
const lookEvent = (look: Look | null, seq: number, personaId = "celeste") => {
  const decoded = decodeEvent({ seq, type: "persona.look_set", v: 1, at: "2026-12-02T12:00:00Z", data: { persona_id: personaId, look } });
  assert.ok(decoded);
  return decoded;
};

test("the List draws a custom persona's own look in its row and every pack persona with the pack's look", () => {
  const restore = withCanvases(fake);
  const { host } = open([...roster, celeste]);
  const expected = { celeste: bustUrl(own, "sm"), gilfoyle: bustUrl(showPack.looks.gilfoyle, "sm"), laurie: bustUrl(showPack.looks.laurie, "sm") };
  restore();

  assert.equal(srcOf(rowOf(host, "celeste")), expected.celeste);
  assert.equal(srcOf(rowOf(host, "gilfoyle")), expected.gilfoyle);
  assert.equal(srcOf(rowOf(host, "laurie")), expected.laurie);
  assert.notEqual(expected.celeste, bustUrl(showPack.fallbackLook, "sm"), "not the plain look");
});

test("a custom persona with no look of her own is drawn with the plain look on the List", () => {
  const restore = withCanvases(fake);
  const { host } = open([...roster, { ...celeste, look: undefined }]);
  const plain = bustUrl(showPack.fallbackLook, "sm");
  restore();

  assert.equal(srcOf(rowOf(host, "celeste")), plain);
});

test("the Map's figures are drawn in the custom persona's look with Details closed", () => {
  const restore = withCanvases(fake);
  const { t } = open([...roster, celeste]);
  restore();

  assert.equal(mapPainted(t.made, own.skin), true, "the Map paints her skin");
  assert.equal(mapPainted(t.made, own.hair), true, "and her hair");
  assert.equal(mapPainted(t.made, showPack.looks.gilfoyle.hair), true, "and a pack figure keeps the pack's look");
});

test("a look set while the Map is showing and Details is closed redraws the Map in the new skin", () => {
  const restore = withCanvases(fake);
  const { store, t } = open([...roster, { ...celeste, look: undefined }]);
  const fresh: Look = { ...own, skin: "#123456" };
  const drawsBefore = t.draws.length;
  assert.equal(mapPainted(t.made, fresh.skin), false);

  store.ingest(lookEvent(fresh, 5));
  t.flush();
  const drawsAfter = t.draws.length;
  restore();

  assert.ok(drawsAfter > drawsBefore, "the Map was drawn again");
  assert.equal(mapPainted(t.made, fresh.skin), true, "in the new skin");
});

test("the selected desk's Details and close-up carry the custom persona's look", () => {
  const restore = withCanvases(fake);
  const { host, t } = open([...roster, celeste]);
  tag(host, "celeste").fire("click");
  t.flush();
  const portrait = byClass(host, "span", "floor-details-portrait")[0].find("img")[0].getAttribute("src");
  const expected = bustUrl(own, "xl");
  restore();

  assert.equal(portrait, expected);
  assert.equal(paintedWith(t.made, own.skin), true, "the close-up is drawn in her skin");
  assert.equal(paintedWith(t.made, own.hair), true, "and her hair");
});

test("a look set while the page is open redraws the List row and the Details, and clearing it brings back the plain look", () => {
  const restore = withCanvases(fake);
  const { host, store, t } = open([...roster, { ...celeste, look: undefined }]);
  tag(host, "celeste").fire("click");
  t.flush();
  const before = srcOf(rowOf(host, "celeste"));
  assert.equal(paintedWith(t.made, own.skin), false);

  store.ingest(lookEvent(own, 5));
  t.flush();
  const styled = srcOf(rowOf(host, "celeste"));
  const styledPortrait = byClass(host, "span", "floor-details-portrait")[0].find("img")[0].getAttribute("src");
  const styledPainted = paintedWith(t.made, own.skin);
  store.ingest(lookEvent(null, 6));
  t.flush();
  const cleared = srcOf(rowOf(host, "celeste"));
  const expected = { own: bustUrl(own, "sm"), ownXl: bustUrl(own, "xl"), plain: bustUrl(showPack.fallbackLook, "sm") };
  restore();

  assert.equal(before, expected.plain);
  assert.equal(styled, expected.own);
  assert.equal(styledPortrait, expected.ownXl);
  assert.equal(styledPainted, true);
  assert.equal(cleared, expected.plain);
});

const dressed = (id: string): Persona => ({ ...roster.find((person) => person.id === id)!, look: { ...own, skin: "#0a3b5c", hair: "#c0392b", shirt: "#27ae60" } });
const withDressed = (id: string) => roster.map((person) => (person.id === id ? dressed(id) : person));

test("the List draws a dressed person of the show, and the host, with the override and everyone else with the pack's look", () => {
  const restore = withCanvases(fake);
  const { host } = open(withDressed("gilfoyle").map((person) => (person.id === "erlich" ? dressed("erlich") : person)));
  const expected = { gilfoyle: bustUrl(dressed("gilfoyle").look!, "sm"), erlich: bustUrl(dressed("erlich").look!, "sm"), laurie: bustUrl(showPack.looks.laurie, "sm"), packGilfoyle: bustUrl(showPack.looks.gilfoyle, "sm") };
  restore();

  assert.equal(srcOf(rowOf(host, "gilfoyle")), expected.gilfoyle);
  assert.equal(srcOf(rowOf(host, "erlich")), expected.erlich);
  assert.equal(srcOf(rowOf(host, "laurie")), expected.laurie);
  assert.notEqual(expected.gilfoyle, expected.packGilfoyle);
});

test("the Map draws a dressed person of the show in the override and the others in the pack's looks", () => {
  const restore = withCanvases(fake);
  const { t } = open(withDressed("gilfoyle"));
  restore();

  assert.equal(mapPainted(t.made, "#0a3b5c"), true, "the Map paints the override's skin");
  assert.equal(mapPainted(t.made, "#c0392b"), true, "and its hair");
  assert.equal(mapPainted(t.made, showPack.looks.laurie.hair), true, "and Laurie keeps the pack's look");
});

test("the Details and close-up of a dressed person of the show carry the override", () => {
  const restore = withCanvases(fake);
  const { host, t } = open(withDressed("gilfoyle"));
  tag(host, "gilfoyle").fire("click");
  t.flush();
  const portrait = byClass(host, "span", "floor-details-portrait")[0].find("img")[0].getAttribute("src");
  const expected = bustUrl(dressed("gilfoyle").look!, "xl");
  restore();

  assert.equal(portrait, expected);
  assert.equal(paintedWith(t.made, "#0a3b5c"), true, "the close-up is drawn in the override's skin");
});

test("a look set on a person of the show while the page is open redraws the List row, the Map and the Details, and clearing it brings back the show's look and not the plain one", () => {
  const restore = withCanvases(fake);
  const { host, store, t } = open(roster);
  tag(host, "gilfoyle").fire("click");
  t.flush();
  const before = srcOf(rowOf(host, "gilfoyle"));
  assert.equal(mapPainted(t.made, "#0a3b5c"), false);

  store.ingest(lookEvent(dressed("gilfoyle").look!, 5, "gilfoyle"));
  t.flush();
  const styled = srcOf(rowOf(host, "gilfoyle"));
  const styledPortrait = byClass(host, "span", "floor-details-portrait")[0].find("img")[0].getAttribute("src");
  const onMap = mapPainted(t.made, "#0a3b5c");
  store.ingest(lookEvent(null, 6, "gilfoyle"));
  t.flush();
  const cleared = srcOf(rowOf(host, "gilfoyle"));
  const clearedPortrait = byClass(host, "span", "floor-details-portrait")[0].find("img")[0].getAttribute("src");
  const expected = { own: bustUrl(dressed("gilfoyle").look!, "sm"), ownXl: bustUrl(dressed("gilfoyle").look!, "xl"), show: bustUrl(showPack.looks.gilfoyle, "sm"), showXl: bustUrl(showPack.looks.gilfoyle, "xl") };
  restore();

  assert.equal(before, expected.show);
  assert.equal(styled, expected.own);
  assert.equal(styledPortrait, expected.ownXl);
  assert.equal(onMap, true);
  assert.equal(cleared, expected.show);
  assert.equal(clearedPortrait, expected.showXl);
  assert.notEqual(cleared, bustUrl(showPack.fallbackLook, "sm"), "not the plain look");
});
