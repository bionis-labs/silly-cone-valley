import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { parseMonitor, type MonitorView } from "../monitormodel.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { testStage } from "../testing/stageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";
import { createMonitor } from "./floormonitor.ts";

const page = installPage();
const { fake } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

const diff = (lines: number): MonitorView =>
  parseMonitor({ persona_id: "dinesh", task_id: "t1", more: false, roots: [{ root: "r1", branch: "main", files: [{ path: "a.go", added: lines, removed: 0, lines: Array.from({ length: lines }, (_, i) => ({ kind: "add", text: `line ${i}` })) }] }] })!;

function panel(options: { moving?: boolean; answers: (MonitorView | null)[] }) {
  const t = testStage(fake, { reduced: false });
  const asked: string[] = [];
  const answers = [...options.answers];
  const state = { moving: options.moving ?? true };
  const monitor = createMonitor(showPack, t.env, { read: async (id) => (asked.push(id), answers.length > 1 ? answers.shift()! : answers[0]), moving: () => state.moving });
  return { t, monitor, asked, state };
}

const settle = () => page.settle();
const texts = (root: TestElement) => root.find("li").map((item) => item.textContent);

test("showing a monitor reads the person's changes at once and lists them as text for a screen reader", async () => {
  const p = panel({ answers: [diff(2)] });
  p.monitor.show("dinesh", "Dinesh");
  await settle();
  assert.deepEqual(p.asked, ["dinesh"]);
  const region = p.monitor.element.find("div").find((node) => node.getAttribute("role") === "region")!;
  assert.equal(region.getAttribute("aria-label"), "Changes in the working folder");
  assert.equal(region.getAttribute("tabindex"), "0");
  assert.deepEqual(texts(region), ["File: a.go +2 -0", "Added: +line 0", "Added: +line 1"]);
  assert.equal(p.monitor.element.find("canvas")[0].getAttribute("aria-hidden"), "true");
  assert.equal(p.monitor.element.getAttribute("aria-label"), "Dinesh's monitor, the changes in their working folder");
  assert.equal(p.monitor.element.find("h2")[0].textContent, "Dinesh's monitor");
});

test("someone with nothing to show gets the idle screen and no lines", async () => {
  const p = panel({ answers: [parseMonitor({ persona_id: "dinesh", task_id: "", roots: [], more: false })] });
  p.monitor.show("dinesh", "Dinesh");
  await settle();
  assert.equal(texts(p.monitor.element).length, 0);
  assert.equal(p.monitor.element.getAttribute("aria-label"), "Dinesh's monitor, no changes yet");
});

test("while it is open and motion is on it reads again every few seconds, and a closed monitor stops asking", async () => {
  const p = panel({ answers: [diff(1), diff(3)] });
  p.monitor.show("dinesh", "Dinesh");
  await settle();
  assert.equal(p.asked.length, 1);
  p.t.advance(4000);
  await settle();
  assert.equal(p.asked.length, 2);
  assert.equal(texts(p.monitor.element).length, 4);
  p.monitor.hide();
  p.t.advance(60000);
  await settle();
  assert.equal(p.asked.length, 2);
});

test("with motion off it reads once and shows a still page", async () => {
  const p = panel({ moving: false, answers: [diff(60)] });
  p.monitor.show("dinesh", "Dinesh");
  await settle();
  p.t.advance(60000);
  await settle();
  assert.equal(p.asked.length, 1);
  assert.equal(p.t.frames.length, 0, "no frame is asked for");
});

test("a long diff runs a frame chain only while the page is visible and stops when closed", async () => {
  const p = panel({ answers: [diff(80)] });
  p.monitor.show("dinesh", "Dinesh");
  await settle();
  assert.equal(p.t.frames.length, 1);
  p.t.flush();
  assert.equal(p.t.frames.length, 1, "it asks for the next frame while it scrolls");
  p.monitor.hide();
  p.t.flush();
  assert.equal(p.t.frames.length, 0);
});

test("an answer that arrives after the monitor moved to someone else is dropped", async () => {
  const t = testStage(fake, { reduced: false });
  const late: ((view: MonitorView | null) => void)[] = [];
  const monitor = createMonitor(showPack, t.env, { read: () => new Promise((resolve) => late.push(resolve)), moving: () => true });
  monitor.show("dinesh", "Dinesh");
  monitor.show("jared", "Jared");
  late[0](diff(1));
  await settle();
  assert.equal(texts(monitor.element).length, 0);
  late[1](diff(1));
  await settle();
  assert.equal(texts(monitor.element).length, 2);
});

function floor() {
  page.reset({ "/api/v1/snapshot/monitor": () => ({ status: 200, body: { persona_id: "dinesh", task_id: "t1", more: false, roots: [{ root: "r1", branch: "main", files: [{ path: "a.go", added: 1, removed: 0, lines: [{ kind: "add", text: "hello" }] }] }] } }) });
  const t = testStage(fake, { origin: { x: 0, y: 0 }, reduced: true, narrow: false, width: 1000, height: 760 }, {});
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, host, stop };
}

test("the W key on a focused person opens their monitor, and Escape closes it", async () => {
  const h = floor();
  const region = h.host.find("section").find((node) => node.className.split(" ").includes("floor-region"))!;
  const tag = h.host.find("button").find((node) => node.id === "tag-dinesh")!;
  fake.activeElement = tag;
  const popup = h.host.find("*").find((node) => node.getAttribute("data-popup") === "monitor")!;
  assert.equal(popup.hidden, true);
  const key = region.fire("keydown", { key: "w", ctrlKey: false, metaKey: false, altKey: false, target: tag });
  assert.equal(key.defaultPrevented, true);
  await settle();
  assert.equal(popup.hidden, false);
  assert.ok(page.calls.some((call) => call.path === "/api/v1/snapshot/monitor?persona=dinesh"));
  assert.equal(popup.find("h2")[0].textContent, "Dinesh's monitor");
  assert.ok(popup.find("li").some((item) => item.textContent.includes("hello")));
  region.fire("keydown", { key: "Escape", ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
  assert.equal(popup.hidden, true);
  h.stop();
});
