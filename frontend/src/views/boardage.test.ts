import assert from "node:assert/strict";
import { test } from "node:test";

import type { AgeClock } from "../age.ts";
import type { Task } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { TestElement, TextNode } from "../testing/testdom.ts";
import { mountTasks } from "./tasks.ts";

const page = installPage();

const roster = team("dinesh\tDinesh\tbuilder");

const start = Date.parse("2026-12-02T10:00:00.000Z");
const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;
const ago = (ms: number): string => new Date(start - ms).toISOString();

const t = (id: string, state: Task["state"], since: string, extra: Partial<Task> = {}) => blankTask(id, { state, title: id, objective: "o", criteria: [{ id: "c1", text: "x" }], state_since: since, ...extra });

function fakeClock(): AgeClock & { advance: (ms: number) => void; live: () => number; started: () => number } {
  let now = start;
  const timers: { run: () => void; ms: number; live: boolean }[] = [];
  return {
    now: () => now,
    every: (run, ms) => {
      const timer = { run, ms, live: true };
      timers.push(timer);
      return () => void (timer.live = false);
    },
    advance(ms) {
      now += ms;
      for (const timer of timers) if (timer.live) timer.run();
    },
    live: () => timers.filter((timer) => timer.live).length,
    started: () => timers.length,
  };
}

function open(tasks: Task[]) {
  page.reset({});
  const store = new Store();
  store.setPersonas(roster);
  store.setCapabilities(["task.create"]);
  store.board = boardOf(tasks);
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const clock = fakeClock();
  const stop = mountTasks(host as unknown as HTMLElement, store, memoryPrefs({}).prefs, undefined, clock);
  return { store, host, stop, clock };
}

const ageOf = (host: TestElement, id: string) => host.byId(`card-${id}`)!.find("span").find((node) => node.className === "row-meta card-age");
const link = (host: TestElement, id: string) => host.byId(`card-${id}`)!;

test("each card says how long its task has been in its state, in plain words", () => {
  const { host, stop } = open([t("a", "ready", ago(12 * minute)), t("b", "active", ago(2 * hour + 5 * minute)), t("c", "draft", ago(3 * day)), t("d", "verified", ago(10 * 1000))]);

  assert.equal(ageOf(host, "a")!.textContent, "In this state for 12 min");
  assert.equal(ageOf(host, "b")!.textContent, "In this state for 2 hours");
  assert.equal(ageOf(host, "c")!.textContent, "In this state for 3 days");
  assert.equal(ageOf(host, "d")!.textContent, "In this state for under a minute");
  stop();
});

test("a card whose task has no time says nothing rather than a wrong time", () => {
  const { host, stop } = open([t("a", "ready", "")]);

  assert.equal(ageOf(host, "a"), undefined);
  stop();
});

test("cards in the Off the board drawer carry the time too, since a deferred task is also waiting", () => {
  const { host, stop } = open([t("a", "deferred", ago(5 * day)), t("b", "frozen", ago(hour), { attention: "frozen", frozen: "safety stop" })]);

  assert.equal(ageOf(host, "a")!.textContent, "In this state for 5 days");
  assert.equal(ageOf(host, "b")!.textContent, "In this state for 1 hour");
  stop();
});

test("the clock changes the words in place: same card, same focus, same Tab stop, and the text node is replaced only when the words change", () => {
  const { host, clock, stop } = open([t("a", "ready", ago(59 * minute + 40 * 1000)), t("b", "ready", ago(2 * minute))]);
  link(host, "b").focus();
  const cardB = link(host, "b");
  const node = ageOf(host, "a")!;
  const before = node.children[0] as TextNode;
  const other = ageOf(host, "b")!.children[0] as TextNode;
  const stops = ["a", "b"].map((id) => link(host, id).getAttribute("tabindex"));

  clock.advance(10_000);
  assert.equal(node.textContent, "In this state for 59 min");
  assert.ok(node.children[0] === before, "the words did not change, so the text node was left alone");
  assert.ok(ageOf(host, "b")!.children[0] === other);

  clock.advance(30_000);
  assert.equal(node.textContent, "In this state for 1 hour");
  assert.ok(node.children[0] !== before);
  assert.equal(ageOf(host, "a"), node, "the same element");
  assert.equal(link(host, "b"), cardB, "the card was not rebuilt");
  assert.equal(page.fake.activeElement, cardB, "the focus stayed on the card");
  assert.deepEqual(["a", "b"].map((id) => link(host, id).getAttribute("tabindex")), stops);
  stop();
});

test("a refresh that changes nothing about a task leaves its card and its age text alone", () => {
  const { store, host, stop } = open([t("a", "ready", ago(3 * minute))]);
  link(host, "a").focus();
  const card = link(host, "a");
  const text = ageOf(host, "a")!.children[0];

  store.board = boardOf([t("a", "ready", ago(3 * minute))]);
  store.setCapabilities([]);

  assert.equal(link(host, "a"), card);
  assert.ok(ageOf(host, "a")!.children[0] === text);
  assert.equal(page.fake.activeElement, card);
  stop();
});

test("when the engine moves the task, the card is rebuilt with the new time, and the old text stops being updated", () => {
  const { store, host, clock, stop } = open([t("a", "ready", ago(30 * minute))]);
  const old = ageOf(host, "a")!;

  store.board = boardOf([t("a", "active", ago(5 * 1000))]);
  store.setCapabilities([]);

  assert.equal(ageOf(host, "a")!.textContent, "In this state for under a minute");
  clock.advance(2 * minute);
  assert.equal(ageOf(host, "a")!.textContent, "In this state for 2 min");
  assert.equal(old.textContent, "In this state for 30 min", "a detached card is no longer touched");
  stop();
});

test("one interval runs for the page, at a pace that fits a text that changes by the minute, and leaving the page clears it", () => {
  const { clock, stop } = open([t("a", "ready", ago(minute)), t("b", "ready", ago(minute)), t("c", "deferred", ago(minute))]);

  assert.equal(clock.started(), 1, "one timer for every card");
  assert.equal(clock.live(), 1);
  stop();
  assert.equal(clock.live(), 0);
});

test("a tick with no card on the board does nothing and a board rebuilt many times still runs one timer", () => {
  const { store, clock, stop } = open([]);

  clock.advance(minute);
  store.board = boardOf([t("a", "ready", ago(minute))]);
  store.setCapabilities([]);
  store.board = boardOf([t("a", "ready", ago(minute)), t("b", "draft", ago(minute))]);
  store.setCapabilities(["task.create"]);

  assert.equal(clock.started(), 1);
  assert.equal(clock.live(), 1);
  stop();
});
