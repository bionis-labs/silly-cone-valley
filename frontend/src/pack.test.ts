import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { deskSpots, hostDeskOf, lookOfPersona, showPack, spareDesksOf, type Rect, type RoomId } from "./pack.ts";
import { everySeat } from "./testing/floorkit.ts";
import type { Look } from "./voxel.js";

const goldenRows = readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8")
  .trim()
  .split("\n")
  .map((line) => line.split("\t"));
const golden = goldenRows.map(([id]) => id);
const goldenHost = goldenRows.find(([, , role]) => role === "host")![0];

const near = (a: number, b: number) => Math.abs(a - b) < 1e-9;
const inside = (rect: Rect, [x, y]: [number, number]) => x >= rect.x && x <= rect.x + rect.w && y >= rect.y && y <= rect.y + rect.h;
const rectOf = (id: RoomId) => showPack.rooms.find((room) => room.id === id)!.rect;

test("the pack seats exactly the personas of the engine's default team: the host at the host seat and everyone else at a seat of their own", () => {
  assert.deepEqual([goldenHost, ...showPack.desks.flatMap((desk) => (desk.own === undefined ? [] : [desk.own]))].sort(), [...golden].sort());
  assert.equal(golden.length, 17);
});

const deskLines = readFileSync(new URL("../../domain/testdata/desks.txt", import.meta.url), "utf8").trim().split("\n");
const markerOf = (desk: { id: string; own?: string }) => `${desk.id} ${desk.id === showPack.hostDesk ? "host" : (desk.own ?? "spare")}`;

test("the pack has as many desks as the engine's cap on personas: the host desk, every seat and the spare desks", () => {
  assert.equal(deskSpots(showPack).length, deskLines.length);
  assert.equal(deskLines.length, 19);
});

test("a desk's id is its room's slug, and inside the Stealth garage the slug with its row and column", () => {
  const rows = [3.6, 8.6, 13.6];
  const columns = [12.4, 15.4, 18.4, 21.4, 24.4];
  for (const desk of showPack.desks) {
    if (desk.room !== "stealth-garage") {
      assert.equal(desk.id, desk.room, desk.id);
      continue;
    }
    assert.equal(desk.id, `stealth-garage-${rows.indexOf(desk.at[1]) + 1}-${columns.indexOf(desk.at[0]) + 1}`, `${desk.id} at ${desk.at}`);
  }
  assert.deepEqual(showPack.desks.map((desk) => desk.id), ["pitch-deck", ...Array.from({ length: 11 }, (_, i) => `stealth-garage-${Math.floor(i / 4) + 1}-${(i % 4) + 1}`), "goethe", "bansuri", "fife", "stealth-garage-3-4", "stealth-garage-1-5", "stealth-garage-2-5", "stealth-garage-3-5"]);
});

test("the pack's desks are the engine's desk list exactly: same ids, same order, same host desk and same owners", () => {
  assert.deepEqual(showPack.desks.map(markerOf), deskLines);
  assert.equal(new Set(showPack.desks.map((desk) => desk.id)).size, showPack.desks.length);
  for (const id of showPack.desks.map((desk) => desk.id)) assert.match(id, /^[a-z0-9]+(-[a-z0-9]+)*$/);
  assert.equal(hostDeskOf(showPack).id, "pitch-deck");
  assert.deepEqual(spareDesksOf(showPack).map((desk) => desk.id), ["stealth-garage-3-4", "stealth-garage-3-5"]);
});

test("every seat lies inside its room, and two seats never share a place", () => {
  for (const desk of showPack.desks) {
    assert.ok(inside(rectOf(desk.room), desk.at), `${desk.id} lies outside ${desk.room}`);
  }
  const places = [...deskSpots(showPack), showPack.you].map(([x, y]) => `${x},${y}`);
  assert.equal(new Set(places).size, places.length);
  for (const desk of spareDesksOf(showPack)) assert.ok(inside(rectOf("stealth-garage"), desk.at));
  assert.ok(inside(rectOf("office"), showPack.you));
});

const slugOf = (label: string) => label.replace(/^Your /, "").replace(/ machine$/, "").toLowerCase().replace(/[^a-z0-9]+/g, "-");

test("every room id is the slug of its label, without a leading Your or a trailing machine, and the ids are unique", () => {
  assert.deepEqual(showPack.rooms.map((room) => room.id), showPack.rooms.map((room) => slugOf(room.label)));
  assert.equal(new Set(showPack.rooms.map((room) => room.id)).size, showPack.rooms.length);
});

test("the room names are the pack's, in the office's order, and the side rooms hold one person each", () => {
  assert.deepEqual(
    showPack.rooms.map((room) => room.label),
    ["Your office", "Pitch deck", "Stealth garage", "Goethe", "Bansuri", "Fife", "Conjoined triangles", "Fishbowl", "Nap pod", "Soft-serve machine"],
  );
  const sides: RoomId[] = ["pitch-deck", "goethe", "bansuri", "fife"];
  const every = showPack.desks.filter((desk) => desk.id === showPack.hostDesk || desk.own !== undefined);
  for (const room of sides) assert.equal(every.filter((seat) => seat.room === room).length, 1, room);
  for (const room of ["office", "conjoined-triangles", "fishbowl", "nap-pod", "soft-serve"] as RoomId[]) assert.equal(every.filter((seat) => seat.room === room).length, 0, room);
  assert.equal(every.filter((seat) => seat.room === "stealth-garage").length, 13);
});

test("every state has its own glyph", () => {
  const paths = Object.values(showPack.glyphs);
  assert.equal(paths.length, 8);
  assert.equal(new Set(paths).size, 8);
  for (const path of paths) assert.match(path, /^M/);
});

const packIdOfPage: Record<string, RoomId> = { front: "pitch-deck", you: "office", garage: "stealth-garage", review: "goethe", records: "bansuri", meter: "fife", lounge: "conjoined-triangles", meeting: "fishbowl", pod: "nap-pod", serve: "soft-serve" };
const asPackId = (pageId: string) => packIdOfPage[pageId];

test("every persona of the engine's default team has a look, and the pack has no look for anyone else", () => {
  assert.deepEqual(Object.keys(showPack.looks).sort(), [...golden].sort());
  for (const id of golden) assert.ok(Array.isArray(showPack.looks[id].acc), id);
});

test("a persona's own look comes first, then the pack's look for its id, then the plain look", () => {
  const own: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: ["headset"] };

  assert.equal(lookOfPersona(showPack, { id: "celeste", look: own }), own);
  assert.equal(lookOfPersona(showPack, { id: "gilfoyle" }), showPack.looks.gilfoyle);
  assert.equal(lookOfPersona(showPack, { id: "gilfoyle", look: own }), own, "an own look beats the pack's");
  assert.equal(lookOfPersona(showPack, { id: "celeste" }), showPack.fallbackLook);
  assert.equal(lookOfPersona(showPack, { id: "celeste", look: undefined }), showPack.fallbackLook);
});

test("an id built to hurt gets the plain look and never reaches into the object's own properties", () => {
  for (const id of ["__proto__", "constructor", "toString", "hasOwnProperty", ""]) assert.equal(lookOfPersona(showPack, { id }), showPack.fallbackLook, id);
});
