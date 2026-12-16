import assert from "node:assert/strict";
import { test } from "node:test";

import type { Details } from "../floornav.ts";
import { parse } from "../router.ts";
import { shortcutItems } from "./shortcuts.ts";

const hooks = { stop: () => {}, monitor: () => {} };
const details = (over: Partial<Details>): Details =>
  ({ personaId: "dinesh", name: "Dinesh", role: "builder", runId: null, links: [{ label: "Open profile", href: "#/team/dinesh/profile" }, { label: "Open conversation", href: "#/team/dinesh" }, { label: "Open a war room", href: "#/rooms/new/dinesh" }], ...over }) as Details;

test("the bar is profile, message, task, war room, then stop while they work", () => {
  assert.deepEqual(shortcutItems(details({}), "bar", hooks).map((item) => item.label), ["Open profile", "Open conversation", "Open a war room", "Open Dinesh's monitor"]);
  assert.deepEqual(shortcutItems(details({ runId: "r1" }), "bar", hooks).map((item) => item.label), ["Open profile", "Open conversation", "Open a war room", "Open Dinesh's monitor", "Stop Dinesh's current run"]);
});

test("Details always shows the same eight places, and turns off the ones that do not apply", () => {
  const idle = shortcutItems(details({}), "details", hooks);
  assert.deepEqual(idle.map((item) => item.icon), ["profile", "chat", "tasks", "room", "monitor", "records", "skills", "stop"]);
  assert.deepEqual(idle.map((item) => item.off !== undefined), [false, false, true, false, false, false, false, true]);
  const working = shortcutItems(details({ runId: "r1", links: [...details({}).links, { label: "Open the task", href: "#/tasks/t1" }] }), "details", hooks);
  assert.deepEqual(working.map((item) => item.off !== undefined), [false, false, false, false, false, false, false, false]);
  const host = shortcutItems(details({ role: "host", links: details({}).links.slice(0, 2) }), "details", hooks);
  assert.deepEqual(host.map((item) => item.off !== undefined), [false, false, true, true, false, false, false, true]);
});

test("the notes and skills shortcuts are profile sections the router understands", () => {
  const hrefs = shortcutItems(details({}), "details", hooks).flatMap((item) => (item.href === undefined ? [] : [item.href]));
  assert.deepEqual(hrefs.slice(-2).map((href) => parse(href)), [{ name: "profile", id: "dinesh", section: "memory" }, { name: "profile", id: "dinesh", section: "skills" }]);
});

test("the monitor shortcut asks for that person's monitor and is never turned off", () => {
  const asked: string[] = [];
  const item = shortcutItems(details({}), "bar", { ...hooks, monitor: (id) => void asked.push(id) }).find((candidate) => candidate.icon === "monitor")!;
  assert.equal(item.off, undefined);
  item.run!();
  assert.deepEqual(asked, ["dinesh"]);
});
