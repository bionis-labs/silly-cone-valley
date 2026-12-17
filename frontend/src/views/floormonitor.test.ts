import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { AnyEvent } from "../events.ts";
import { Barcode } from "../runbarcode.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { testStage } from "../testing/stageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";
import { createMonitor, type MonitorCalls } from "./floormonitor.ts";

const page = installPage();
const { fake } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

const stamp = (seq: number) => new Date(Date.parse("2026-12-17T10:00:00Z") + seq * 1000).toISOString();

const requested = (seq: number, tool: string, input: string, verdict = "allow", hash = `h${seq}`): AnyEvent =>
  ({ seq, type: "tool.requested", v: 1, at: stamp(seq), data: { run_id: "r1", tool_use_id: `u${seq}`, tool, input, input_hash: hash, verdict, tier: "T0" } }) as AnyEvent;

const completed = (seq: number, of: number, failed = false): AnyEvent =>
  ({ seq, type: "tool.completed", v: 1, at: stamp(seq), data: { run_id: "r1", tool_use_id: `u${of}`, is_error: failed, preview: "" } }) as AnyEvent;

const bash = (command: string) => JSON.stringify({ command });

function barcodeOf(events: AnyEvent[]): Barcode {
  const barcode = new Barcode();
  barcode.load(events);
  return barcode;
}

function panel() {
  const watching: { id: string; push: (calls: MonitorCalls | null) => void; stopped: boolean }[] = [];
  const monitor = createMonitor({
    watch: (id, push) => {
      const entry = { id, push, stopped: false };
      watching.push(entry);
      return () => {
        entry.stopped = true;
      };
    },
  });
  return { monitor, watching, push: (calls: MonitorCalls | null) => watching[watching.length - 1].push(calls) };
}

const items = (root: TestElement) => root.find("li");
const text = (node: TestElement) => node.textContent;

test("a person with no run shows a plain idle line and no rows", () => {
  const p = panel();
  p.monitor.show("dinesh", "Dinesh");
  assert.deepEqual(p.watching.map((entry) => entry.id), ["dinesh"]);
  assert.equal(p.monitor.element.find("h2")[0].textContent, "Dinesh's monitor");
  assert.equal(p.monitor.element.getAttribute("aria-label"), "Dinesh's monitor, nothing running");
  const idle = p.monitor.element.find("p")[0];
  assert.equal(idle.textContent, "Nothing running.");
  assert.equal(idle.hidden, false);
  assert.equal(items(p.monitor.element).length, 0);
});

test("a run with no calls yet says so", () => {
  const p = panel();
  p.monitor.show("dinesh", "Dinesh");
  p.push(barcodeOf([]));
  assert.equal(p.monitor.element.find("p")[0].textContent, "No calls yet.");
  assert.equal(p.monitor.element.getAttribute("aria-label"), "Dinesh's monitor, the calls in their current run");
});

test("every call is a row with its tool, its command or target, and its state, as real text in a labelled region", () => {
  const p = panel();
  p.monitor.show("dinesh", "Dinesh");
  p.push(barcodeOf([requested(1, "Bash", bash("go test ./...")), completed(2, 1), requested(3, "Read", JSON.stringify({ file_path: "src/api.ts" })), requested(4, "Bash", bash("npm run check")), completed(5, 4, true)]));
  const region = p.monitor.element.find("div").find((node) => node.getAttribute("role") === "region")!;
  assert.equal(region.getAttribute("aria-label"), "Calls in the current run");
  assert.equal(region.getAttribute("tabindex"), "0");
  assert.equal(p.monitor.element.find("canvas").length, 0);
  const rows = items(p.monitor.element);
  assert.equal(rows.length, 3);
  assert.deepEqual(rows.map((row) => row.getAttribute("data-verb")), ["tests", "read", "tests"]);
  assert.match(text(rows[0]), /Bash go test \.\/\.\.\./);
  assert.match(text(rows[0]), /Done$/);
  assert.match(text(rows[1]), /Read src\/api\.ts/);
  assert.match(text(rows[1]), /Running$/);
  assert.match(text(rows[2]), /npm run check/);
  assert.match(text(rows[2]), /Failed$/);
});

test("a denied call reads as denied and a repeated call shows its count", () => {
  const p = panel();
  p.monitor.show("dinesh", "Dinesh");
  p.push(barcodeOf([requested(1, "Bash", bash("rm -rf x"), "deny"), requested(2, "Read", "{}", "allow", "same"), requested(3, "Read", "{}", "allow", "same")]));
  const rows = items(p.monitor.element);
  assert.match(text(rows[0]), /Denied$/);
  assert.match(text(rows[2]), /×2$/);
});

test("a later update keeps the rows it has, appends the new ones and changes a row's state in place", () => {
  const p = panel();
  p.monitor.show("dinesh", "Dinesh");
  const barcode = barcodeOf([requested(1, "Bash", bash("make"))]);
  p.push(barcode);
  const first = items(p.monitor.element)[0];
  assert.match(text(first), /Running$/);
  barcode.add(completed(2, 1));
  barcode.add(requested(3, "Grep", JSON.stringify({ pattern: "TODO" })));
  p.push(barcode);
  const rows = items(p.monitor.element);
  assert.equal(rows.length, 2);
  assert.equal(rows[0], first, "the same row node is reused");
  assert.match(text(first), /Done$/);
  assert.equal(first.getAttribute("data-outcome"), "done");
  assert.match(text(rows[1]), /Grep TODO/);
});

test("a gap between calls is not a row, and the list is capped at the newest calls", () => {
  const p = panel();
  p.monitor.show("dinesh", "Dinesh");
  const events = Array.from({ length: 230 }, (_, i) => ({ ...requested(i + 1, "Read", JSON.stringify({ file_path: `f${i}` })), at: stamp(i + (i >= 5 ? 200 : 0)) }) as AnyEvent);
  p.push(barcodeOf(events));
  const rows = items(p.monitor.element);
  assert.equal(rows.length, 200);
  assert.match(text(rows[199]), /f229/);
});

test("showing someone else stops the first watch and clears the rows, and hide stops watching", () => {
  const p = panel();
  p.monitor.show("dinesh", "Dinesh");
  p.push(barcodeOf([requested(1, "Read", "{}")]));
  p.monitor.show("jared", "Jared");
  assert.equal(p.watching[0].stopped, true);
  assert.equal(items(p.monitor.element).length, 0);
  assert.equal(p.monitor.element.find("h2")[0].textContent, "Jared's monitor");
  p.monitor.hide();
  assert.equal(p.watching[1].stopped, true);
});

function floor() {
  page.reset({});
  const t = testStage(fake, { origin: { x: 0, y: 0 }, reduced: true, narrow: false, width: 1000, height: 760 }, {});
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, host, stop };
}

test("the W key on a focused person opens their monitor, and Escape closes it", () => {
  const h = floor();
  const region = h.host.find("section").find((node) => node.className.split(" ").includes("floor-region"))!;
  const tag = h.host.find("button").find((node) => node.id === "tag-dinesh")!;
  fake.activeElement = tag;
  const popup = h.host.find("*").find((node) => node.getAttribute("data-popup") === "monitor")!;
  assert.equal(popup.hidden, true);
  const key = region.fire("keydown", { key: "w", ctrlKey: false, metaKey: false, altKey: false, target: tag });
  assert.equal(key.defaultPrevented, true);
  assert.equal(popup.hidden, false);
  assert.equal(popup.find("h2")[0].textContent, "Dinesh's monitor");
  assert.equal(popup.find("p")[0].textContent, "Nothing running.");
  region.fire("keydown", { key: "Escape", ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
  assert.equal(popup.hidden, true);
  h.stop();
});

test("a person on a live run shows their calls on the open monitor, and a new call arrives without reopening", async () => {
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([run("r1", "dinesh")]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  page.reset({ "/api/v1/snapshot/run/r1": () => ({ status: 200, body: { run: run("r1", "dinesh"), events: [requested(1, "Bash", bash("go vet ./..."))], next_after: 1, more: false } }) });
  const t = testStage(fake, { origin: { x: 0, y: 0 }, reduced: true, narrow: false, width: 1000, height: 760 }, {});
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  const region = host.find("section").find((node) => node.className.split(" ").includes("floor-region"))!;
  const tag = host.find("button").find((node) => node.id === "tag-dinesh")!;
  fake.activeElement = tag;
  region.fire("keydown", { key: "w", ctrlKey: false, metaKey: false, altKey: false, target: tag });
  await page.settle();
  const popup = host.find("*").find((node) => node.getAttribute("data-popup") === "monitor")!;
  assert.match(text(items(popup)[0]), /Bash go vet \.\/\.\.\./);
  store.ingest(requested(2, "Read", JSON.stringify({ file_path: "a.go" })));
  assert.equal(items(popup).length, 2);
  stop();
});
