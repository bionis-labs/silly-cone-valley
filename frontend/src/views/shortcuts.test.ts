import assert from "node:assert/strict";
import { test } from "node:test";

import type { Details } from "../floornav.ts";
import { parse } from "../router.ts";
import { installPage } from "../testing/pageenv.ts";
import { shortcutItems, shortcutNodes } from "./shortcuts.ts";

installPage();

const hooks = { stop: () => {}, chat: () => {}, monitor: () => {} };
const details = (over: Partial<Details>): Details =>
  ({ personaId: "dinesh", name: "Dinesh", role: "builder", runId: null, links: [{ label: "Open profile", href: "#/team/dinesh/profile" }, { label: "Open conversation", href: "#/team/dinesh" }, { label: "Open a war room", href: "#/rooms/new/dinesh" }], ...over }) as Details;

test("the bar is message, full chat, profile, war room, monitor, then stop while they work", () => {
  assert.deepEqual(shortcutItems(details({}), "bar", hooks).map((item) => item.label), ["Open conversation", "Open Dinesh's full chat", "Open profile", "Open a war room", "Open Dinesh's monitor"]);
  assert.deepEqual(shortcutItems(details({ runId: "r1" }), "bar", hooks).map((item) => item.label), ["Open conversation", "Open Dinesh's full chat", "Open profile", "Open a war room", "Open Dinesh's monitor", "Stop Dinesh's current run"]);
});

test("Details always shows the same eight places, and turns off the ones that do not apply", () => {
  const idle = shortcutItems(details({}), "details", hooks);
  assert.deepEqual(idle.map((item) => item.icon), ["chat", "expand", "profile", "tasks", "room", "monitor", "records", "stop"]);
  assert.deepEqual(idle.map((item) => item.off !== undefined), [false, false, false, true, false, false, false, true]);
  const working = shortcutItems(details({ runId: "r1", links: [...details({}).links, { label: "Open the task", href: "#/tasks/t1" }] }), "details", hooks);
  assert.deepEqual(working.map((item) => item.off !== undefined), [false, false, false, false, false, false, false, false]);
  const host = shortcutItems(details({ role: "host", links: details({}).links.slice(0, 2) }), "details", hooks);
  assert.deepEqual(host.map((item) => item.off !== undefined), [false, false, false, true, true, false, false, true]);
});

test("the notes shortcut is a profile section the router understands", () => {
  const hrefs = shortcutItems(details({}), "details", hooks).flatMap((item) => (item.href === undefined ? [] : [item.href]));
  assert.deepEqual(parse(hrefs.at(-1)!), { name: "profile", id: "dinesh", section: "memory" });
});

test("the full chat shortcut opens the person's conversation page, with or without a run, and there is no run shortcut", () => {
  for (const surface of ["bar", "details"] as const) {
    for (const over of [{}, { runId: "r1" }]) {
      const items = shortcutItems(details(over), surface, hooks);
      const full = items.find((item) => item.icon === "expand")!;
      assert.equal(full.href, "#/team/dinesh");
      assert.deepEqual(parse(full.href!), { name: "persona", id: "dinesh" });
      assert.equal(items.some((item) => item.icon === "activity"), false);
    }
  }
});

test("the monitor shortcut asks for that person's monitor and is never turned off", () => {
  const asked: string[] = [];
  const item = shortcutItems(details({}), "bar", { ...hooks, monitor: (id) => void asked.push(id) }).find((candidate) => candidate.icon === "monitor")!;
  assert.equal(item.off, undefined);
  item.run!();
  assert.deepEqual(asked, ["dinesh"]);
});

test("the stop shortcut is marked as the dangerous one and no navigation item is", () => {
  const nodes = shortcutNodes(details({ runId: "r1" }), "bar", hooks);
  assert.deepEqual(nodes.map((node) => [node.getAttribute("data-label"), node.getAttribute("data-danger") !== null]).filter(([, danger]) => danger), [["Stop Dinesh's current run", true]]);
});
