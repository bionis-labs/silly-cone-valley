import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Persona } from "../api.ts";
import { PETTED_SECONDS, SLEEP_MIN } from "../floorpetlife.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, task, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

const pair: Persona[] = ["erlich", "dinesh", "jared"].map((id) => roster.find((candidate) => candidate.id === id)!);
const working = (id: string, since: string) => ({ run: run(`run-${id}`, id), task: task(`task-${id}`, { persona_id: id, state: "active", state_since: since, run_id: `run-${id}` }) });

type Options = { reduced?: boolean; visible?: boolean; stored?: Parameters<typeof testStage>[2]; workers?: { id: string; since: string }[] };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: options.visible ?? true, width: 1000, height: 760, time: 1000, wander: () => 0.3 }, { floorView: "automatic", motion: "system", ...(options.stored ?? { pet: "cat" }) });
  const store = new Store();
  const made = (options.workers ?? [{ id: "dinesh", since: "2026-11-28T10:00:00Z" }]).map(({ id, since }) => working(id, since));
  store.setPersonas(pair);
  store.setCapabilities([]);
  store.load(deskOf(made.map((entry) => entry.run)), null, { board: boardOf(made.map((entry) => entry.task)), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: [] } });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    host,
    stop,
    elapse(seconds: number, slice = 100) {
      for (let spent = 0; spent < seconds * 1000 - 1e-6; spent += slice) {
        t.state.time = (t.state.time ?? 0) + slice;
        t.advance(slice);
        for (const canvas of t.made) canvas.calls.length = 0;
        t.flush();
      }
    },
  };
}

type Harness = ReturnType<typeof open>;
const petNode = (h: Harness) => h.host.find("button").find((node) => node.id === "tag-pet")!;
const popup = (h: Harness) => h.host.find("*").find((node) => node.getAttribute("data-popup") === "pet")!;
const regionOf = (h: Harness) => h.host.find("section").find((node) => node.className.split(" ").includes("floor-region"))!;

test("with the pet set to None nothing of it exists: the button is hidden, nothing is scheduled beyond what the office does without it, and the pet never speaks", () => {
  const none = open({ stored: { pet: "none" } });
  assert.equal(petNode(none).hidden, true);
  none.elapse(400);
  assert.equal(petNode(none).hidden, true);
  const cat = open({ stored: { pet: "cat" }, reduced: true });
  const still = open({ stored: { pet: "none" }, reduced: true });
  assert.equal(cat.t.timers.length, still.t.timers.length, "Motion off: the pet adds no timer");
  assert.equal(cat.t.frames.length, still.t.frames.length);
});

test("the pet sleeps at the desk of the person who has worked longest, and its button is named by the pet, its kind and where it is", () => {
  const h = open({ workers: [{ id: "dinesh", since: "2026-11-28T10:00:00Z" }, { id: "jared", since: "2026-11-28T08:00:00Z" }] });
  const node = petNode(h);
  assert.equal(node.hidden, false);
  assert.match(node.getAttribute("aria-label")!, /^Miso, a cat, asleep at .*Jared.*'s desk$/);
  assert.equal(node.getAttribute("data-thing"), "pet");
  assert.equal(node.className, "floor-thing");
  assert.equal(node.getAttribute("aria-haspopup"), "dialog");
});

test("a dog and its own name are used when the owner chose them", () => {
  const h = open({ stored: { pet: "dog", petName: "Rex", dogColour: "brown" } });
  assert.match(petNode(h).getAttribute("aria-label")!, /^Rex, a dog, asleep at /);
});

test("with Motion off the pet is drawn still, asleep at its place, and nothing is scheduled for it however long the page stays", () => {
  const h = open({ reduced: true });
  const label = petNode(h).getAttribute("aria-label");
  const timers = h.t.timers.length;
  h.elapse(SLEEP_MIN * 3);
  assert.equal(petNode(h).getAttribute("aria-label"), label);
  assert.equal(h.t.timers.length, timers);
});

test("a hidden page schedules nothing for the pet", () => {
  const h = open({ visible: false });
  const baseline = open({ visible: false, stored: { pet: "none" } });
  assert.equal(h.t.timers.length, baseline.t.timers.length);
});

test("with Motion on the pet leaves its desk after its sleep, walks, and the button follows its words", () => {
  const h = open();
  const first = petNode(h).getAttribute("aria-label");
  assert.match(first!, /asleep/);
  const seen = new Set<string>();
  for (let step = 0; step < 900; step += 1) {
    h.elapse(1, 100);
    seen.add(petNode(h).getAttribute("aria-label")!.replace(/^[^,]+, a cat, /, "").replace(/at .*'s desk/, "at a desk"));
  }
  assert.ok([...seen].some((words) => /^walking to /.test(words)), [...seen].join(" | "));
  assert.ok([...seen].some((words) => /^(sitting|standing) /.test(words)), [...seen].join(" | "));
});

test("clicking the pet pets it: one polite announcement, a popup with its name and a purring line, and nobody is selected", () => {
  const h = open();
  petNode(h).fire("click", { clientX: 0, clientY: 0 });
  assert.deepEqual(h.t.spoken, ["Miso purrs."]);
  const card = popup(h);
  assert.equal(card.hidden, false);
  assert.equal(card.getAttribute("role"), "dialog");
  assert.equal(card.find("h2")[0].textContent, "Miso");
  assert.equal(card.find("p")[0].textContent, "Miso is purring.");
  assert.equal(h.host.find("button").filter((node) => node.className.split(" ").includes("floor-tag") && node.getAttribute("aria-pressed") === "true").length, 0);
  h.elapse(PETTED_SECONDS + 0.5);
  assert.match(popup(h).find("p")[0].textContent, /^Miso is asleep at /);
});

test("the Pet it button pets it again, and Escape closes the popup", () => {
  const h = open();
  petNode(h).fire("click", { clientX: 0, clientY: 0 });
  h.elapse(PETTED_SECONDS + 0.5);
  popup(h).find("button").find((node) => node.textContent === "Pet it")!.fire("click");
  assert.equal(h.t.spoken.length, 2);
  assert.equal(popup(h).find("p")[0].textContent, "Miso is purring.");
  regionOf(h).fire("keydown", { key: "Escape", ctrlKey: false, metaKey: false, altKey: false, target: popup(h).find("h2")[0] });
  assert.equal(popup(h).hidden, true);
});

test("with Motion off petting only announces: no timed pose is scheduled", () => {
  const h = open({ reduced: true });
  const timers = h.t.timers.length;
  petNode(h).fire("click", { clientX: 0, clientY: 0 });
  assert.deepEqual(h.t.spoken, ["Miso purrs."]);
  assert.equal(h.t.timers.length, timers);
});

test("the keys and gestures list names the pet", () => {
  const h = open();
  const words = h.host.find("*").map((node) => node.textContent).join("\n");
  assert.ok(/Click the office pet/.test(words));
});

test("the List's Office panel has one quiet line for the pet, and none with None", () => {
  const h = open({ stored: { pet: "cat", floorView: "list" } });
  const sign = h.host.find("section").find((node) => node.className.split(" ").includes("floor-pet-sign"))!;
  assert.equal(sign.hidden, false);
  assert.match(sign.find("p")[0].textContent, /^Miso, a cat, asleep at /);
  const none = open({ stored: { pet: "none", floorView: "list" } });
  assert.equal(none.host.find("section").find((node) => node.className.split(" ").includes("floor-pet-sign"))!.hidden, true);
});
