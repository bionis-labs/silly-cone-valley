import assert from "node:assert/strict";
import { test } from "node:test";

import type { Schedule } from "../schedulesmodel.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountSchedules } from "./schedules.ts";

const page = installPage();

const schedule: Schedule = {
  id: "s1", name: "Morning brief", days: ["mon"], time: "09:00", action: "tell", instructions: "Brief me.",
  on: true, made_by: "owner", state: "waiting", failure: "", next_at: "2026-12-28T12:00:00Z", last_check_at: null, last_run_at: null, last_goal: "", readings: null,
};

async function open(schedules: Schedule[]) {
  page.reset({
    "/api/v1/snapshot/schedules": () => ({ status: 200, body: { as_of_seq: 1, signals_folder: "/s", schedules } }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const store = new Store();
  store.capabilities = ["schedule.switch", "schedule.run", "schedule.remove"];
  const host = new TestElement("section", page.fake);
  page.body.append(host);
  const stop = mountSchedules(host as unknown as HTMLElement, store);
  await page.settle();
  const button = (text: string) => host.find("button").find((node) => node.textContent === text)!;
  const sent = () => page.commands().map((call) => JSON.parse(call.body));
  return { host, stop, button, sent };
}

test("with nothing scheduled the page offers New schedule once", async () => {
  const { host, stop } = await open([]);
  assert.ok(host.textContent.includes("No schedules yet"));
  assert.equal(host.find("a").filter((link) => link.textContent === "New schedule" && !link.hidden).length, 1);
  stop();
});

test("removing asks by name first, and keeping sends nothing", async () => {
  const { host, stop, button, sent } = await open([schedule]);
  button("Remove").click();
  assert.ok(host.textContent.includes("Remove Morning brief?"));
  button("Keep schedule").click();
  assert.deepEqual(sent(), []);
  button("Remove").click();
  button("Remove schedule").click();
  await page.settle();
  assert.deepEqual(sent(), [{ type: "schedule.remove", payload: { schedule_id: "s1" } }]);
  stop();
});

test("the switch and Run now send their commands for that schedule", async () => {
  const { host, stop, button, sent } = await open([schedule]);
  host.find("input")[0]!.click();
  await page.settle();
  button("Run now").click();
  await page.settle();
  assert.deepEqual(sent(), [
    { type: "schedule.switch", payload: { schedule_id: "s1", on: false } },
    { type: "schedule.run", payload: { schedule_id: "s1" } },
  ]);
  stop();
});
