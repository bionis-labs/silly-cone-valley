import assert from "node:assert/strict";
import { test } from "node:test";

import type { Schedule, ScheduleCard } from "../schedulesmodel.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { scheduleCard, type ScheduleCardEnv } from "./schedulecard.ts";

installPage();

const schedule: Schedule = {
  id: "s1", name: "Error watch", every: 15, path: "/s/errors.jsonl", rules: [{ measure: "count", where: "level=error", operator: ">=", number: 3 }], action: "goal", project: "p1", instructions: "Look.",
  on: true, made_by: "host", state: "waiting", failure: "", next_at: null, last_check_at: null, last_run_at: null, last_goal: "", readings: { rules: [{ value: 2, holds: false }], lines: 2, skipped: 0, holds: false },
};
const card: ScheduleCard = { id: "s1", name: "Error watch", change: "made", current: schedule };

function show(given: ScheduleCard, env: Partial<ScheduleCardEnv> = {}) {
  const pressed: boolean[] = [];
  const node = scheduleCard(given, { projectName: () => "Demo", linked: true, busy: false, problem: "", switchOn: (on) => void pressed.push(on), ...env }) as unknown as TestElement;
  return { node, pressed, buttons: node.find("button"), links: node.find("a").map((link) => link.getAttribute("href")) };
}

test("the card says what runs, when, what it reads and lets the owner turn it off or open it", () => {
  const { node, buttons, links, pressed } = show(card);
  for (const words of ["Error watch", "Every 15 minutes, checks errors.jsonl", "Starts a goal in Demo", "Lines with level=error", "2 of 3", "Waiting"]) assert.ok(node.textContent.includes(words), words);
  assert.deepEqual(links, ["#/schedules/s1"]);
  assert.equal(buttons[0]!.textContent, "Turn off");
  buttons[0]!.click();
  assert.deepEqual(pressed, [false]);
});

test("a switched off schedule offers Turn on, and a removed one offers nothing", () => {
  const off = show({ ...card, current: { ...schedule, on: false, state: "off" } });
  off.buttons[0]!.click();
  assert.equal(off.buttons[0]!.textContent, "Turn on");
  assert.deepEqual(off.pressed, [true]);
  const gone = show({ ...card, change: "removed", current: null });
  assert.equal(gone.buttons.length, 0);
  assert.equal(gone.links.length, 0);
  assert.ok(gone.node.textContent.includes("Removed"));
});

test("the state sits on the title line", () => {
  const { node } = show(card);
  const head = node.find("div").find((each) => each.className === "schedule-title")!;
  assert.ok(head.textContent.includes("Error watch") && head.textContent.includes("Waiting"));
});

test("on the phone the card has no link to a page the phone does not have", () => {
  assert.deepEqual(show(card, { linked: false }).links, []);
});

test("a rule that holds is marked so the page can colour it, and one that does not is not", () => {
  const holds = (value: boolean) => show({ ...card, current: { ...schedule, readings: { rules: [{ value: 4, holds: value }], lines: 4, skipped: 0, holds: value } } }).node.find("span").map((span) => span.getAttribute("data-holds")).filter((mark) => mark !== null);
  assert.deepEqual(holds(true), ["true"]);
  assert.deepEqual(holds(false), ["false"]);
});

test("the switch button is named after its schedule, visible words first", () => {
  assert.equal(show(card).buttons[0]!.getAttribute("aria-label"), "Turn off Error watch");
});
