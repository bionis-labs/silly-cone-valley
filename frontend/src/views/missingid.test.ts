import assert from "node:assert/strict";
import { test } from "node:test";

import { ApiError, isGone } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";
import { mountRoom } from "./room.ts";
import { mountTask } from "./task.ts";

const page = installPage();

const malformed = (field: string) => ({ status: 400, body: { error: { code: "invalid", message: `invalid: ${field}: is not a uuid`, field } } });

test("an address with an id the engine cannot parse is the same as one nobody has: gone, not a failure", () => {
  assert.equal(isGone(new ApiError(404, "not_found", "no")), true);
  assert.equal(isGone(new ApiError(400, "invalid", "invalid: goal_id: is not a uuid", "goal_id")), true);
  assert.equal(isGone(new ApiError(400, "invalid", "invalid: text: is empty", "text")), false);
  assert.equal(isGone(new ApiError(500, "internal", "boom")), false);
  assert.equal(isGone(new Error("offline")), false);
});

test("a mistyped goal address says the goal does not exist and offers the list, with no engine words", async () => {
  page.reset({ "/api/v1/snapshot/goal/": () => malformed("goal_id") });
  const root = new TestElement("section", page.fake);
  const stop = mountGoal(root as unknown as HTMLElement, new Store(), "new");
  await page.settle();

  assert.equal(root.find("h1")[0].textContent, "Goal not found");
  assert.ok(root.textContent.includes("That goal does not exist. Open Goals."), root.textContent);
  assert.ok(!root.textContent.includes("uuid"));
  stop();
});

test("a mistyped task address says the task does not exist and offers the list", async () => {
  page.reset({ "/api/v1/snapshot/task/": () => malformed("task_id") });
  const root = new TestElement("section", page.fake);
  const stop = mountTask(root as unknown as HTMLElement, new Store(), "new");
  await page.settle();

  assert.equal(root.find("h1")[0].textContent, "Task not found");
  assert.ok(root.textContent.includes("That task does not exist. Open Tasks."), root.textContent);
  assert.ok(!root.textContent.includes("uuid"));
  stop();
});

test("a mistyped war room address shows the war room's own missing page", async () => {
  page.reset({ "/api/v1/snapshot/room/": () => malformed("room_id") });
  const root = new TestElement("section", page.fake);
  const stop = mountRoom(root as unknown as HTMLElement, new Store(), "new");
  await page.settle();

  assert.ok(root.textContent.includes("That war room doesn't exist"), root.textContent);
  assert.ok(!root.textContent.includes("uuid"));
  stop();
});
