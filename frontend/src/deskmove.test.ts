import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona } from "./api.ts";
import { deskPlace, hostSits, hostsDesk, menuLabel, menuOf, moveOf, newcomer, seatedMover, sitsThere, targetsOf } from "./deskmove.ts";
import { floorOf } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { inputOf, team } from "./testing/floorkit.ts";

const roster: Persona[] = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\njared\tJared\tarchitect\ngilfoyle\tGilfoyle\treviewer");
const view = floorOf(inputOf({ roster }));
const desk = (id: string) => showPack.desks.find((candidate) => candidate.id === id)!;
const dinesh = seatedMover("dinesh", "Dinesh", "builder");
const targetOf = (mover: ReturnType<typeof seatedMover>, id: string) => targetsOf(showPack, view, mover).find((target) => target.desk.id === id)!;

test("a desk is named by its room, and a Stealth garage desk by its row and column", () => {
  assert.equal(deskPlace(showPack, desk("goethe")), "Goethe");
  assert.equal(deskPlace(showPack, desk("pitch-deck")), "Pitch deck");
  assert.equal(deskPlace(showPack, desk("stealth-garage-2-3")), "Stealth garage, desk 2-3");
});

test("for a builder, an empty desk is free, a held desk swaps, their own is here and the host desk is blocked with the engine's sentence", () => {
  assert.equal(targetOf(dinesh, "stealth-garage-3-4").verdict, "free");
  assert.equal(targetOf(dinesh, "stealth-garage-1-1").verdict, "here");
  const jared = targetOf(dinesh, "stealth-garage-1-2");
  assert.deepEqual([jared.verdict, jared.holder?.name, jared.text], ["swap", "Jared", "Swap Dinesh with Jared at Stealth garage, desk 1-2."]);
  const host = targetOf(dinesh, "pitch-deck");
  assert.deepEqual([host.verdict, host.text], ["blocked", hostsDesk]);
  assert.equal(targetsOf(showPack, view, dinesh).length, showPack.desks.length);
});

test("the desk of someone who is not hired is a free desk too, because the engine accepts it", () => {
  assert.equal(targetOf(dinesh, "stealth-garage-2-4").verdict, "free");
  assert.equal(targetOf(dinesh, "stealth-garage-2-4").holder, null);
});

test("the host cannot be moved: every desk but the host desk is blocked with the host sentence", () => {
  const host = seatedMover("erlich", "Erlich", "host");
  for (const target of targetsOf(showPack, view, host)) assert.equal(target.verdict, target.desk.id === "pitch-deck" ? "here" : "blocked");
  assert.equal(targetOf(host, "goethe").text, hostSits);
});

test("a person who is not hired yet can only take a free desk, and a held one says who sits there", () => {
  const richard = newcomer("richard", "Richard", "architect");
  assert.equal(targetOf(richard, "stealth-garage-3-4").verdict, "free");
  const held = targetOf(richard, "stealth-garage-1-1");
  assert.deepEqual([held.verdict, held.text], ["blocked", sitsThere("Dinesh")]);
  assert.equal(targetOf(richard, "stealth-garage-3-4").text, "Hire Richard at Stealth garage, desk 3-4.");
  assert.equal(targetOf(richard, "pitch-deck").text, hostsDesk);
  assert.equal(targetOf(newcomer("erlich", "Erlich", "host"), "goethe").text, hostSits);
});

test("a move says what it will send: a free desk sets, a held desk swaps, a newcomer hires, and the own desk sends nothing", () => {
  const set = moveOf(dinesh, targetOf(dinesh, "stealth-garage-3-4"))!;
  assert.deepEqual([set.kind, set.ids, set.done], ["set", ["dinesh"], "Dinesh moved to Stealth garage, desk 3-4."]);
  const swap = moveOf(dinesh, targetOf(dinesh, "stealth-garage-1-2"))!;
  assert.deepEqual([swap.kind, swap.ids, swap.done], ["swap", ["dinesh", "jared"], "Dinesh and Jared swapped desks."]);
  const richard = newcomer("richard", "Richard", "architect");
  const hire = moveOf(richard, targetOf(richard, "stealth-garage-3-4"))!;
  assert.deepEqual([hire.kind, hire.ids, hire.done, hire.failed], ["hire", ["richard"], "Richard is on the floor at Stealth garage, desk 3-4.", "Richard was not hired."]);
  assert.equal(moveOf(dinesh, targetOf(dinesh, "stealth-garage-1-1")), null);
});

test("a blocked desk still makes a move, so the engine's own refusal can be shown", () => {
  const move = moveOf(dinesh, targetOf(dinesh, "pitch-deck"))!;
  assert.equal(move.kind, "set");
});

test("the menu lists the free desks and the people to swap with by room, and nothing for the host", () => {
  const menu = menuOf(targetsOf(showPack, view, dinesh), dinesh);
  assert.ok(menu.free.some((target) => menuLabel(target) === "Stealth garage, desk 3-4"));
  assert.ok(menu.free.some((target) => menuLabel(target) === "Bansuri"));
  assert.ok(menu.swap.some((target) => menuLabel(target) === "Stealth garage, desk 1-2: swap with Jared"));
  assert.ok(menu.swap.some((target) => menuLabel(target) === "Goethe: swap with Gilfoyle"));
  assert.ok(![...menu.free, ...menu.swap].some((target) => target.desk.id === "pitch-deck" || target.desk.id === "stealth-garage-1-1"));
  const host = seatedMover("erlich", "Erlich", "host");
  assert.deepEqual(menuOf(targetsOf(showPack, view, host), host).free, []);
  assert.match(menuOf(targetsOf(showPack, view, host), host).note, /keeps the host desk/);
});

test("the sentences the page repeats are the engine's own", async () => {
  const { readFileSync } = await import("node:fs");
  const source = readFileSync(new URL("../../domain/desk.go", import.meta.url), "utf8");
  assert.ok(source.includes(`"${hostSits}"`));
  assert.ok(source.includes(`"${hostsDesk}"`));
  assert.ok(source.includes('" sits there. Pick a free desk."'));
  assert.ok(sitsThere("Dinesh").endsWith(" sits there. Pick a free desk."));
});
