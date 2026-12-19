import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Run } from "../api.ts";
import { currentTab, parseRoute, routeHref } from "../mobilemodel.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileRun } from "./mobilerun.ts";

const page = installPage();
(globalThis as { EventSource?: unknown }).EventSource = class { static CLOSED = 2; readyState = 0; addEventListener() {} close() {} };

const storeWith = (runs: Run[]) => {
  const store = new Store();
  store.setPersonas(team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder"));
  store.load(deskOf(runs), null, { board: boardOf([]), usage: {} as never, goals: [] });
  return store;
};

const open = (runs: Run[], id = "r1", answers: Record<string, () => { status: number; body: unknown }> = {}) => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }), ...answers });
  const screen = createMobileRun(storeWith(runs), id);
  screen.render();
  const node = screen.node as unknown as TestElement;
  const buttons = () => node.find("button").map((button) => button.textContent);
  const press = async (label: string) => {
    node.find("button").find((button) => button.textContent === label)!.click();
    await page.settle();
  };
  const sent = () => page.commands().map((call) => JSON.parse(String(call.body)));
  return { screen, node, buttons, press, sent };
};

test("a run has its own route, found under More, and a bare or broken one falls back to the Runs list", () => {
  assert.deepEqual(parseRoute("#/run/r%201"), { screen: "run", persona: null, part: null, item: "r 1" });
  assert.equal(routeHref("run", "r 1"), "#/run/r%201");
  assert.equal(parseRoute("#/run").screen, "runs");
  assert.equal(currentTab(parseRoute("#/run/r1"), "erlich"), "more");
});

test("a run shows who it belongs to, its state and the facts of the run", () => {
  const { screen, node } = open([run("r1", "dinesh", { turns: 3, model: "opus", workspace: "/work/demo" })]);
  assert.equal(node.find("h1")[0]!.textContent, "Dinesh");
  assert.ok(node.find("a").some((link) => link.className.includes("mobile-back") && link.getAttribute("href") === "#/runs"));
  assert.ok(node.textContent.includes("Live"));
  const facts = node.find("details")[0]!;
  assert.equal(facts.find("summary")[0]!.textContent, "This run");
  assert.ok(facts.textContent.includes("opus") && facts.textContent.includes("/work/demo"));
  screen.stop();
});

test("a working run offers Interrupt turn and Stop run, and stopping asks first and then sends run.stop", async () => {
  const { screen, buttons, press, sent } = open([run("r1", "dinesh")]);
  assert.deepEqual(buttons().filter((label) => ["Interrupt turn", "Resume run", "Stop run"].includes(label)), ["Interrupt turn", "Stop run"]);
  await press("Stop run");
  assert.deepEqual(buttons().filter((label) => label.startsWith("Stop") || label.startsWith("Keep")), ["Stop run for good", "Keep it running"]);
  assert.deepEqual(sent(), []);
  await press("Keep it running");
  assert.ok(buttons().includes("Stop run"));
  await press("Stop run");
  await press("Stop run for good");
  assert.deepEqual(sent(), [{ type: "run.stop", payload: { run_id: "r1" } }]);
  screen.stop();
});

test("Interrupt turn sends run.interrupt", async () => {
  const { screen, press, sent } = open([run("r1", "dinesh")]);
  await press("Interrupt turn");
  assert.deepEqual(sent(), [{ type: "run.interrupt", payload: { run_id: "r1" } }]);
  screen.stop();
});

test("a run that is asleep offers Resume run, and the composer waits for it", async () => {
  const { screen, node, buttons, press, sent } = open([run("r1", "dinesh", { state: "hibernated", turn_running: false })]);
  assert.ok(buttons().includes("Resume run"));
  assert.equal(buttons().includes("Interrupt turn"), false);
  assert.equal((node.find("textarea")[0] as unknown as { disabled: boolean }).disabled, true);
  assert.ok(node.textContent.includes("Resume the run to send a message."));
  await press("Resume run");
  assert.deepEqual(sent(), [{ type: "run.resume", payload: { run_id: "r1" } }]);
  screen.stop();
});

test("the composer sends run.send with the text typed", async () => {
  const { screen, node, sent } = open([run("r1", "dinesh")]);
  const composer = node.find("textarea")[0] as TestElement & { value: string };
  composer.value = "also add a test";
  node.find("button").find((button) => button.getAttribute("aria-label") === "Send")!.click();
  await page.settle();
  const [message] = sent();
  assert.equal(message.type, "run.send");
  assert.deepEqual({ ...message.payload }, { run_id: "r1", text: "also add a test" });
  screen.stop();
});

test("a request waiting on the run is shown with its command and can be allowed or denied here", () => {
  const { screen, node, buttons } = open([run("r1", "dinesh", { waiting: true, approvals: [approval("a1")] })]);
  assert.ok(node.textContent.includes("Needs you"));
  assert.ok(node.textContent.includes("echo a1"));
  assert.ok(buttons().includes("Allow once"));
  assert.ok(buttons().includes("Deny"));
  screen.stop();
});

test("a run that ended is read from the engine by id and offers no controls", async () => {
  const old = run("old", "dinesh", { state: "ended", ended_as: "stopped", turns: 3 });
  const { screen, node, buttons } = open([], "old", { "/api/v1/snapshot/run/old": () => ({ status: 200, body: { run: old, events: [], next_after: 0, more: false } }) });
  assert.equal(node.find("h1")[0]!.textContent, "Loading…");
  await page.settle();
  assert.equal(node.find("h1")[0]!.textContent, "Dinesh");
  assert.ok(node.textContent.includes("This run ended."));
  assert.equal(buttons().some((label) => label.startsWith("Stop") || label === "Interrupt turn" || label === "Resume run"), false);
  screen.stop();
});

test("a run the engine does not know says so and links back to Runs", async () => {
  const { screen, node } = open([], "nobody");
  await page.settle();
  assert.equal(node.find("h1")[0]!.textContent, "Run not found");
  assert.ok(node.textContent.includes("That run doesn't exist"));
  assert.ok(node.find("a").some((link) => link.getAttribute("href") === "#/runs" && link.textContent === "Back to Runs"));
  screen.stop();
});

test("leaving the screen stops its timers and subscriptions", async () => {
  const { screen } = open([run("r1", "dinesh")]);
  screen.stop();
  const before = page.calls.length;
  await page.settle();
  assert.equal(page.calls.length, before);
});

const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");

test("the run screen fills the viewport so the feed scrolls on its own above the composer", () => {
  assert.match(css, /\.mobile\[data-screen="run"\][^{]*\{[^}]*height: 100dvh/);
  assert.match(css, /\.mobile-run \.scroller \{[^}]*flex: 1 1 auto[^}]*max-height: none/);
  assert.match(css, /\.mobile-run-body \{[^}]*flex: 1 1 auto[^}]*min-height: 0/);
});
