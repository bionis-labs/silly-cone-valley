import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona } from "./api.ts";
import { detailsOf } from "./floornav.ts";
import { floorOf, floorSignature } from "./floormodel.ts";
import { sceneOf, seatedOf } from "./floorscene.ts";
import { lookOfPersona, showPack } from "./pack.ts";
import { inputOf, spareSeats, team } from "./testing/floorkit.ts";
import type { Look } from "./voxel.js";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
const ada: Persona = { id: "ada", name: "Ada", role: "pm", custom: true };
const everyone = [...roster, celeste, ada];

test("an eighteenth persona the pack does not list sits at the first spare desk, has the plain look and breaks nothing", () => {
  const view = floorOf(inputOf({ roster: [...roster, celeste] }));
  const desk = view.desks.find((candidate) => candidate.personaId === "celeste")!;

  assert.equal(view.desks.length, 18);
  assert.equal(desk.room, "stealth-garage");
  assert.deepEqual(desk.at, spareSeats[0].at);
  assert.equal(desk.state.kind, "idle");
  assert.equal(lookOfPersona(showPack, celeste), showPack.fallbackLook);
  assert.equal(desk.look, showPack.fallbackLook);
  const scene = sceneOf(showPack, view);
  assert.equal(seatedOf(view).length, 18);
  assert.equal(scene.objects.filter((object) => object.kind === "figure" && object.personaId).length, 18);
  assert.deepEqual(scene.spare, [spareSeats[1].at], "the other spare desk is still empty");
  assert.equal(scene.objects.some((object) => object.kind === "figure" && object.personaId === "celeste"), true);
});

test("a twentieth persona, which the engine refuses, still leaves the page working with no desk for them", () => {
  const view = floorOf(inputOf({ roster: [...everyone, { id: "extra", name: "Extra", role: "qa" }] }));
  const extra = view.desks.find((candidate) => candidate.personaId === "extra")!;

  assert.equal(view.desks.length, 20);
  assert.equal(extra.at, null);
  assert.equal(extra.room, null);
  assert.equal(sceneOf(showPack, view).objects.filter((object) => object.kind === "figure" && object.personaId).length, 19);
});

test("after a swap the floor still shows one host and all nineteen", () => {
  const swapped = everyone.map((persona) => (persona.id === "erlich" ? { ...persona, role: "pm" } : persona.id === "celeste" ? { ...persona, role: "host" } : persona));
  const view = floorOf(inputOf({ roster: swapped }));

  assert.equal(view.desks.filter((desk) => desk.role === "host").length, 1);
  assert.equal(view.desks.find((desk) => desk.role === "host")!.personaId, "celeste");
  assert.equal(view.desks.length, 19);
});

test("a custom persona's own look is the figure's look on the Map and in the Details, and every pack figure keeps the pack's look", () => {
  const own: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", outfit: "ziphoodie", acc: ["headset"] };
  const view = floorOf(inputOf({ roster: [...roster, { ...celeste, look: own }] }));
  const desk = view.desks.find((candidate) => candidate.personaId === "celeste")!;
  const figures = sceneOf(showPack, view).objects.filter((object) => object.kind === "figure" && object.personaId !== null);

  assert.equal(desk.look, own);
  assert.equal(detailsOf(desk, showPack).look, own);
  const looks = new Map(figures.map((figure) => [figure.personaId, figure.kind === "figure" ? figure.look : null]));
  assert.equal(looks.get("celeste"), own);
  for (const persona of roster) assert.equal(looks.get(persona.id), showPack.looks[persona.id], persona.id);
});

test("the look is part of the floor's signature, so a new look redraws the floor and the same look does not", () => {
  const own: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: [] };
  const signature = (look?: Look) => floorSignature(floorOf(inputOf({ roster: [...roster, { ...celeste, look }] })));

  assert.equal(signature(own), signature({ ...own }));
  assert.notEqual(signature(own), signature({ ...own, hair: "#000000" }));
  assert.notEqual(signature(own), signature());
});
