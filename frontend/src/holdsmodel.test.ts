import assert from "node:assert/strict";
import { test } from "node:test";

import { holdsText, holdsUp } from "./holdsmodel.ts";

const task = (id: string, deps: string[], persona_id = "", state = "ready") => ({ id, deps, persona_id, state }) as never;
const names = (id: string) => ({ dinesh: "Dinesh", jared: "Jared", gilfoyle: "Gilfoyle", erlich: "Erlich" })[id] ?? id;

const tasks = [task("a", [], "dinesh", "active"), task("b", ["a"], "jared"), task("c", ["b"], "gilfoyle"), task("d", ["x"], "erlich"), task("e", ["a"], "", "cancelled"), task("f", ["a"], "jared", "done")];

test("a card holds up its own task and every open task that waits on it, down the chain", () => {
  assert.deepEqual(holdsUp("dinesh", "a", tasks), { tasks: 3, people: ["dinesh", "jared", "gilfoyle"] });
  assert.deepEqual(holdsUp("jared", "c", tasks), { tasks: 1, people: ["jared", "gilfoyle"] });
});

test("a finished or cancelled task holds nothing up, and an unknown task leaves only the person waiting", () => {
  assert.deepEqual(holdsUp("jared", "f", tasks), { tasks: 0, people: ["jared"] });
  assert.deepEqual(holdsUp("dinesh", "", tasks), { tasks: 0, people: ["dinesh"] });
  assert.deepEqual(holdsUp("dinesh", "missing", tasks), { tasks: 0, people: ["dinesh"] });
});

test("a dependency loop ends the walk", () => {
  const loop = [task("p", ["q"], "dinesh"), task("q", ["p"], "jared")];
  assert.deepEqual(holdsUp("dinesh", "p", loop), { tasks: 2, people: ["dinesh", "jared"] });
});

test("the line names the tasks and up to two people, then counts the rest", () => {
  assert.equal(holdsText({ tasks: 3, people: ["dinesh"] }, names), "Holds up 3 tasks and Dinesh.");
  assert.equal(holdsText({ tasks: 1, people: ["dinesh", "jared"] }, names), "Holds up 1 task, Dinesh and Jared.");
  assert.equal(holdsText({ tasks: 0, people: ["dinesh"] }, names), "Holds up Dinesh.");
  assert.equal(holdsText({ tasks: 2, people: ["dinesh", "jared", "gilfoyle"] }, names), "Holds up 2 tasks, Dinesh, Jared and 1 more person.");
  assert.equal(holdsText({ tasks: 0, people: ["dinesh", "jared", "gilfoyle", "erlich"] }, names), "Holds up Dinesh, Jared and 2 more people.");
  assert.equal(holdsText({ tasks: 0, people: [] }, names), "");
});
