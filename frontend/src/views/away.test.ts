import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import { startAway, type AwayWatch } from "../away.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, task, team } from "../testing/floorkit.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { createAwayStrip } from "./awaystrip.ts";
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

const WALL = Date.parse("2026-12-15T14:00:00Z");
const hour = 60 * 60 * 1000;
const during = new Date(WALL - hour).toISOString();

const storeWith = (...tasks: ReturnType<typeof task>[]) => {
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
  return store;
};

const finished = (id: string, persona: string) => task(id, { state: "done", persona_id: persona, state_since: during, title: "SECRET title" });

function watchOf(store: Store, lastSeen: number): AwayWatch {
  return startAway(memoryPrefs({ lastSeen }).prefs, {
    now: () => WALL,
    visible: () => true,
    listen: () => undefined,
    every: () => () => undefined,
    read: () => ({ tasks: store.tasks, asks: [], rooms: [], goals: [], nameOf: (id) => store.nameOf(id) }),
  });
}

test("the strip lists a line for each person with a link, names the time away and says it once", () => {
  const store = storeWith(finished("t1", "dinesh"), finished("t2", "dinesh"), finished("t3", "jared"));
  const spoken: string[] = [];
  const strip = createAwayStrip(watchOf(store, WALL - 3 * hour), store, (text) => void spoken.push(text));
  const root = strip.element as unknown as TestElement;
  assert.equal(root.hidden, false);
  assert.equal(root.find("h2")[0].textContent, "Welcome back");
  assert.equal(root.find("p")[0].textContent, "You were away for 3 h.");
  const lines = root.find("li").filter((node) => node.className === "away-line");
  assert.deepEqual(lines.map((line) => line.textContent), ["Dinesh finished 2 tasks.", "Jared finished a task."]);
  assert.equal(lines[0].find("img").length, 1);
  assert.deepEqual(lines.map((line) => line.find("a")[0].getAttribute("href")), ["#/team/dinesh", "#/tasks/t3"]);
  assert.ok(!root.textContent.includes("SECRET"));
  strip.render();
  assert.deepEqual(spoken, ["While you were away. Dinesh finished 2 tasks. Jared finished a task."]);
  strip.stop();
});

test("Dismiss closes the strip, and so does following a line", () => {
  const store = storeWith(finished("t1", "dinesh"));
  const watch = watchOf(store, WALL - 3 * hour);
  const strip = createAwayStrip(watch, store, () => undefined);
  const root = strip.element as unknown as TestElement;
  const dismiss = root.find("button")[0];
  assert.equal(dismiss.textContent, "Dismiss");
  assert.ok(dismiss.getAttribute("aria-label")!.startsWith("Dismiss"));
  dismiss.click();
  assert.equal(root.hidden, true);

  const again = createAwayStrip(watchOf(store, WALL - 3 * hour), store, () => undefined);
  const link = (again.element as unknown as TestElement).find("a")[0];
  link.click();
  assert.equal((again.element as unknown as TestElement).hidden, true);
});

test("the strip is hidden when nothing happened and on a first launch", () => {
  const store = storeWith(finished("t1", "dinesh"));
  assert.equal((createAwayStrip(watchOf(store, 0), store, () => undefined).element as unknown as TestElement).hidden, true);
  assert.equal((createAwayStrip(watchOf(storeWith(), WALL - 3 * hour), storeWith(), () => undefined).element as unknown as TestElement).hidden, true);
});

test("more than five lines end with the count that did not fit", () => {
  const people = ["dinesh", "jared", "gilfoyle", "erlich", "richard", "monica", "gavin"];
  const store = storeWith(...people.map((persona, index) => finished(`t${index}`, persona)));
  const strip = createAwayStrip(watchOf(store, WALL - 3 * hour), store, () => undefined);
  const root = strip.element as unknown as TestElement;
  assert.equal(root.find("li").filter((node) => node.className === "away-line").length, 5);
  assert.equal(root.find("li").find((node) => node.className === "away-more")!.textContent, "and 2 more.");
});

function floorWith(options: { mode?: "map" | "list"; away: AwayWatch | undefined }) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: false, narrow: false, visible: true, width: 1000, height: 760, time: 1000, wall: WALL, wander: null }, { floorView: options.mode ?? "map", motion: "system" });
  const store = storeWith(finished("t1", "dinesh"));
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, { ...t.env, away: options.away });
  t.flush();
  const toast = host.find("p").find((node) => node.className === "floor-toast")!;
  return { t, host, toast, store };
}

test("the Map says it once in the existing toast with its own label, announces it once and lets it go", () => {
  const store = storeWith(finished("t1", "dinesh"));
  const watch = watchOf(store, WALL - 3 * hour);
  const h = floorWith({ away: watch });
  assert.equal(h.toast.hidden, false);
  assert.equal(h.toast.find("strong")[0].textContent, "While you were away");
  assert.equal(h.toast.find("bdi")[0].textContent, "Dinesh finished a task.");
  assert.deepEqual(h.t.spoken, ["While you were away. Dinesh finished a task."]);
  h.t.advance(15001);
  h.t.flush();
  assert.equal(h.toast.hidden, true);
  const second = floorWith({ away: watch });
  assert.equal(second.toast.hidden, true, "claimed once, so a second visit says nothing");
});

test("a dismissed strip, the list view and no watch leave the Map quiet", () => {
  const store = storeWith(finished("t1", "dinesh"));
  const dismissed = watchOf(store, WALL - 3 * hour);
  dismissed.dismiss();
  assert.equal(floorWith({ away: dismissed }).toast.hidden, true);
  const listed = watchOf(store, WALL - 3 * hour);
  assert.equal(floorWith({ mode: "list", away: listed }).toast.hidden, true);
  assert.ok(listed.current() !== null, "the list view leaves it for later");
  assert.equal(floorWith({ away: undefined }).toast.hidden, true);
});
