import assert from "node:assert/strict";
import { test } from "node:test";

import type { Receipt, Review, Task } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, task } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMobileTask } from "./mobiletask.ts";

const page = installPage();

const commit = "c".repeat(40);
const diff = `diff --git a/api/limit.go b/api/limit.go
--- a/api/limit.go
+++ b/api/limit.go
@@ -1,2 +1,2 @@
 package api
-var limit = 10
+var limit = 5
`;

const receipt = (gate: string, verdict: string, extra: Partial<Receipt> = {}): Receipt => ({ id: gate, gate, verdict, commit, started_at: "", ended_at: "", evidence: [], review: null, ...extra });
const reviewReceipt = (): Receipt =>
  receipt("review", "pass", {
    review: { verdict: "changes_requested", categories: [{ category: "tests", result: "fail", evidence: [] }], findings: [{ severity: "major", category: "tests", path: "api/limit.go", line: 2, text: "The new limit has no test.", fix: "Add a test." }], dropped: 0, reasoning: "The limit changed and nothing checks it." },
  });
const reviewOf = (): Review => ({ commit, files: [{ path: "api/limit.go", kind: "modified", added: 1, removed: 1 }], text: diff, truncated: false });

const open = async (edit: Partial<Task> = {}, receipts: Receipt[] = [receipt("tests", "pass"), reviewReceipt()], answers: Record<string, () => { status: number; body: unknown }> = {}) => {
  const work = task("t1", { state: "verified", goal_id: "", commit, title: "Rate limit", ...edit });
  const store = new Store();
  store.load(deskOf([]), null, { board: boardOf([work]), usage: {} as never, goals: [] });
  page.reset({
    "/api/v1/snapshot/task/t1/review": () => ({ status: 200, body: reviewOf() }),
    "/api/v1/snapshot/task/t1": () => ({ status: 200, body: { task: work, receipts, events: [], next_after: 0, more: false } }),
    ...answers,
  });
  const screen = createMobileTask(store, "t1");
  screen.render();
  await page.settle();
  return { screen, node: screen.node as unknown as TestElement };
};

const seen = (node: TestElement): TestElement[] => (node.hidden ? [] : [node, ...node.children.flatMap((child) => (child instanceof TestElement ? seen(child) : []))]);
const heads = (node: TestElement) => seen(node).filter((part) => part.tag === "h2").map((heading) => heading.textContent);

test("a task with work to judge shows the review, the checks and what changed", async () => {
  const { screen, node } = await open();
  assert.deepEqual(heads(node), ["Review", "Checks", "What changed"]);
  assert.ok(node.textContent.includes("The limit changed and nothing checks it."));
  assert.ok(node.textContent.includes("The new limit has no test."));
  assert.ok(node.find("span").some((part) => part.textContent === "api/limit.go"));
  const place = node.find("span").find((part) => part.textContent === "api/limit.go:2")!;
  assert.equal(place.find("wbr").length, 1, "the path may break after its slash");
  screen.stop();
});

test("the approve buttons come after the review and the checks and before the diff", async () => {
  const { screen, node } = await open({ goal_id: "" });
  const order = seen(node)
    .filter((part) => part.tag === "h2" || part.className === "mobile-decide")
    .map((part) => (part.className === "mobile-decide" ? "buttons" : part.textContent));
  assert.deepEqual(order, ["Review", "Checks", "buttons", "What changed"]);
  screen.stop();
});

test("a failed check opens its fold and the passing ones are summed up", async () => {
  const failed = await open({}, [receipt("tests", "fail", { evidence: [{ kind: "log", ref: "", summary: "1 failing", notes: [] }] })]);
  const fold = failed.node.find("details")[0]!;
  assert.equal((fold as unknown as { open: boolean }).open, true);
  assert.ok(fold.find("summary")[0]!.textContent.includes("1 check"));
  failed.screen.stop();

  const passed = await open({}, [receipt("tests", "pass"), receipt("lint", "pass")]);
  const summary = passed.node.find("summary")[0]!.textContent;
  assert.equal(summary, "All 2 checks passed");
  passed.screen.stop();
});

test("a task nobody has handed in yet has no review, checks or changes", async () => {
  const { screen, node } = await open({ state: "active", commit: "" });
  assert.deepEqual(heads(node), []);
  screen.stop();
});

test("a task the merge sent back shows the merge report", async () => {
  const { screen, node } = await open({ merge: "CONFLICT in api/limit.go" });
  assert.ok(heads(node).includes("Sent back by the merge"));
  assert.ok(node.find("pre").some((block) => block.textContent === "CONFLICT in api/limit.go"));
  screen.stop();
});

test("when the changes cannot be read the panel says so and the rest still shows", async () => {
  const { screen, node } = await open({}, [receipt("tests", "pass")], { "/api/v1/snapshot/task/t1/review": () => ({ status: 500, body: { error: "git is busy" } }) });
  assert.ok(heads(node).includes("Checks"));
  assert.ok(node.find("p").some((line) => line.className === "field-error"));
  screen.stop();
});
