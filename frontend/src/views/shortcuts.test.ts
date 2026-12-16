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
  assert.deepEqual(shortcutItems(details({ runId: "r1" }), "bar", hooks).map((item) => item.label), ["Open profile", "Open conversation", "Open a war room", "Open Dinesh's monitor", "Watch Dinesh's run", "Stop Dinesh's current run"]);
});

test("Details always shows the same nine places, and turns off the ones that do not apply", () => {
  const idle = shortcutItems(details({}), "details", hooks);
  assert.deepEqual(idle.map((item) => item.icon), ["profile", "chat", "tasks", "room", "monitor", "activity", "records", "skills", "stop"]);
  assert.deepEqual(idle.map((item) => item.off !== undefined), [false, false, true, false, false, true, false, false, true]);
  const working = shortcutItems(details({ runId: "r1", links: [...details({}).links, { label: "Open the task", href: "#/tasks/t1" }] }), "details", hooks);
  assert.deepEqual(working.map((item) => item.off !== undefined), [false, false, false, false, false, false, false, false, false]);
  const host = shortcutItems(details({ role: "host", links: details({}).links.slice(0, 2) }), "details", hooks);
  assert.deepEqual(host.map((item) => item.off !== undefined), [false, false, true, true, false, true, false, false, true]);
});

test("the notes and skills shortcuts are profile sections the router understands", () => {
  const hrefs = shortcutItems(details({}), "details", hooks).flatMap((item) => (item.href === undefined ? [] : [item.href]));
  assert.deepEqual(hrefs.slice(-2).map((href) => parse(href)), [{ name: "profile", id: "dinesh", section: "memory" }, { name: "profile", id: "dinesh", section: "skills" }]);
});

test("the run shortcut opens the run page of the person's live run, and is off when there is none", () => {
  const live = shortcutItems(details({ runId: "r1" }), "details", hooks).find((item) => item.icon === "activity")!;
  assert.equal(live.href, "#/runs/r1");
  assert.deepEqual(parse(live.href!), { name: "run", id: "r1" });
  const idle = shortcutItems(details({}), "details", hooks).find((item) => item.icon === "activity")!;
  assert.equal(idle.href, undefined);
  assert.equal(idle.off, "Dinesh has no run right now");
});

test("the monitor shortcut asks for that person's monitor and is never turned off", () => {
  const asked: string[] = [];
  const item = shortcutItems(details({}), "bar", { ...hooks, monitor: (id) => void asked.push(id) }).find((candidate) => candidate.icon === "monitor")!;
  assert.equal(item.off, undefined);
  item.run!();
  assert.deepEqual(asked, ["dinesh"]);
});
