import assert from "node:assert/strict";
import { test } from "node:test";

import { trailAfter, trailFrom, type Move } from "./backtrail.ts";

const walk = (...steps: (string | [Move, string])[]): string[] =>
  steps.reduce<readonly string[]>((trail, step) => (typeof step === "string" ? trailAfter(trail, `#/${step}`, "go") : trailAfter(trail, `#/${step[1]}`, step[0])), trailFrom("")).map((hash) => hash.slice(2));

const cases: { name: string; steps: (string | [Move, string])[]; want: string[] }[] = [
  { name: "the Inbox is the bottom", steps: ["inbox"], want: ["inbox"] },
  { name: "each screen opened from another goes on top", steps: [["tab", "more"], "projects", "project/p1", "task/t1"], want: ["inbox", "more", "projects", "project/p1", "task/t1"] },
  { name: "a tab starts over above the Inbox", steps: [["tab", "more"], "projects", "project/p1", ["tab", "work/goals"]], want: ["inbox", "work/goals"] },
  { name: "the Inbox tab forgets everything", steps: [["tab", "more"], "projects", ["tab", "inbox"]], want: ["inbox"] },
  { name: "a Back link returns to the screen below", steps: [["tab", "more"], "projects", "project/p1", ["up", "projects"]], want: ["inbox", "more", "projects"] },
  { name: "a Back link to a screen never visited takes the place of this one", steps: ["goal/g1", ["up", "work/goals"]], want: ["inbox", "work/goals"] },
  { name: "opening a screen already below returns to it", steps: ["goal/g1", "task/t1", "goal/g1"], want: ["inbox", "goal/g1"] },
  { name: "another part of Work is the same screen", steps: [["tab", "work/goals"], "work/tasks"], want: ["inbox", "work/tasks"] },
  { name: "another filter of Knowledge is the same screen", steps: ["knowledge", "knowledge?project=p1"], want: ["inbox", "knowledge?project=p1"] },
  { name: "two tasks are two screens", steps: ["task/t1", "task/t2"], want: ["inbox", "task/t1", "task/t2"] },
  { name: "an open form is on top", steps: [["tab", "work/goals"], "new/goal"], want: ["inbox", "work/goals", "new/goal"] },
  { name: "a sent form is gone from below what it made", steps: [["tab", "work/goals"], "new/goal", "goal/g1"], want: ["inbox", "work/goals", "goal/g1"] },
  { name: "a saved edit returns to what was edited", steps: ["task/t1", "edit/task/t1", "task/t1"], want: ["inbox", "task/t1"] },
  { name: "a form opened from a form goes back to it", steps: ["incoming", "new/goal"], want: ["inbox", "incoming", "new/goal"] },
  { name: "both forms are gone once the second is sent", steps: ["incoming", "new/goal", "goal/g1"], want: ["inbox", "goal/g1"] },
  { name: "a Back link out of a form drops only the form", steps: ["person/dinesh", "new/task", ["up", "work/tasks"]], want: ["inbox", "person/dinesh", "work/tasks"] },
];

for (const { name, steps, want } of cases) test(name, () => assert.deepEqual(walk(...steps), want));

test("a page opened deep has the Inbox below it", () => {
  assert.deepEqual(trailFrom("#/task/t1"), ["#/inbox", "#/task/t1"]);
  assert.deepEqual(trailFrom(""), ["#/inbox"]);
});
