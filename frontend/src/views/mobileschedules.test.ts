import assert from "node:assert/strict";
import { test } from "node:test";

import { messageOf } from "../api.ts";
import { currentTab, parseRoute, routeHref } from "../mobilemodel.ts";
import type { Schedule } from "../schedulesmodel.ts";
import { Store } from "../store.ts";
import { holdAnswer, installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMobileSchedules } from "./mobileschedules.ts";

const page = installPage();

const schedule: Schedule = {
  id: "s1", name: "Error watch", every: 15, path: "/s/errors.jsonl", rules: [{ measure: "count", where: "level=error", operator: ">=", number: 3 }], repeat: "once", action: "goal", project: "p1", instructions: "Look.",
  on: true, made_by: "owner", state: "failed", failure: "path: the file could not be read", next_at: "2026-12-28T12:00:00Z", last_check_at: null, last_run_at: "2026-12-21T12:00:00Z", last_goal: "g1", readings: { rules: [{ value: 2, holds: false }], lines: 2, skipped: 0, holds: false },
};

const answered = { status: 200, body: { accepted: true, result: {} } };

async function open(schedules: Schedule[], command: () => { status: number; body: unknown } = () => answered) {
  page.reset({
    "/api/v1/snapshot/schedules": () => ({ status: 200, body: { as_of_seq: 1, signals_folder: "/s", schedules } }),
    "/api/v1/commands": command,
  });
  const store = new Store();
  store.capabilities = ["schedule.save", "schedule.switch", "schedule.run", "schedule.remove"];
  const screen = createMobileSchedules(store);
  const node = screen.node as unknown as TestElement;
  page.body.append(node);
  await page.settle();
  const button = (text: string) => node.find("button").find((each) => each.textContent === text)!;
  const links = () => node.find("a").map((link) => link.getAttribute("href"));
  const sent = () => page.commands().map((call) => JSON.parse(call.body));
  return { node, stop: screen.stop, button, links, sent };
}

test("a schedule shows what it does, reads and last did, with Back to More and no way to edit or make one", async () => {
  const { node, stop, links } = await open([schedule]);
  assert.equal(node.find("h1")[0]!.textContent, "Schedules");
  for (const words of ["Error watch", "Failed", "Every 15 minutes, checks errors.jsonl", "Starts a goal in Unknown project", "Lines with level=error", "2 of 3", "Again", "Last run", "Next check", "the file could not be read", "Run now", "Remove"]) assert.ok(node.textContent.includes(words), words);
  assert.ok(!node.textContent.includes("Edit") && !node.textContent.includes("New schedule"));
  assert.deepEqual(links(), ["#/more", "#/goal/g1"]);
  stop();
});

test("with nothing scheduled the screen says where schedules are made and offers no button", async () => {
  const { node, stop, links } = await open([]);
  assert.ok(node.textContent.includes("No schedules yet."));
  assert.ok(node.textContent.includes("Ask your host to make one"));
  assert.deepEqual(links(), ["#/more"]);
  assert.equal(node.find("button").length, 0);
  stop();
});

test("the switch and Run now send for that schedule, and a second tap while one runs sends nothing", async () => {
  const { node, stop, button, sent } = await open([schedule]);
  let release = holdAnswer("/api/v1/commands");
  node.find("input")[0]!.click();
  node.find("input")[0]!.click();
  button("Run now").click();
  await page.settle();
  await release();
  release = holdAnswer("/api/v1/commands");
  button("Run now").click();
  button("Run now").click();
  await page.settle();
  await release();
  assert.deepEqual(sent(), [
    { type: "schedule.switch", payload: { schedule_id: "s1", on: false } },
    { type: "schedule.run", payload: { schedule_id: "s1" } },
  ]);
  stop();
});

test("removing asks by name before it sends, and a refusal shows the engine's sentence", async () => {
  const { node, stop, button, sent } = await open([schedule], () => ({ status: 409, body: { error: { code: "conflict", message: "the schedule is running" } } }));
  button("Remove").click();
  assert.ok(node.textContent.includes("Remove Error watch?"));
  assert.deepEqual(sent(), []);
  button("Remove schedule").click();
  await page.settle();
  assert.deepEqual(sent(), [{ type: "schedule.remove", payload: { schedule_id: "s1" } }]);
  assert.ok(node.textContent.includes("the schedule is running"));
  stop();
});

test("a removed schedule leaves the list, and focus goes to the title", async () => {
  const { node, stop, button } = await open([schedule]);
  button("Remove").click();
  page.answers["/api/v1/snapshot/schedules"] = () => ({ status: 200, body: { as_of_seq: 2, signals_folder: "/s", schedules: [] } });
  button("Remove schedule").click();
  await page.settle();
  assert.ok(!node.textContent.includes("Error watch"));
  assert.equal(page.fake.activeElement, node.find("h1")[0]);
  stop();
});

test("removing one schedule keeps the question open on another", async () => {
  const { node, stop, button } = await open([schedule, { ...schedule, id: "s2", name: "Friday" }]);
  button("Remove").click();
  const release = holdAnswer("/api/v1/commands");
  button("Remove schedule").click();
  node.find("button").find((each) => each.id === "schedule-remove-s2")!.click();
  await release();
  assert.ok(node.textContent.includes("Remove Friday?"));
  stop();
});

test("a Remote that cannot be reached leaves the list still, and a first load names the Remote", async () => {
  const root = new TestElement("html", page.fake);
  root.dataset.mobile = "";
  Object.assign(page.fake, { documentElement: root });
  const { node, stop } = await open([schedule]);
  const before = node.textContent;
  page.answers["/api/v1/snapshot/schedules"] = () => {
    throw new TypeError("fetch failed");
  };
  node.find("input")[0]!.click();
  await page.settle();
  assert.equal(node.textContent, before);
  assert.equal(messageOf(new TypeError("fetch failed")), "Can't reach the Remote. Try again.");
  Object.assign(page.fake, { documentElement: undefined });
  stop();
});

test("the Schedules address opens this screen under the More tab", () => {
  const route = parseRoute(routeHref("schedules"));
  assert.equal(routeHref("schedules"), "#/schedules");
  assert.equal(route.screen, "schedules");
  assert.equal(currentTab(route, "erlich"), "more");
});
