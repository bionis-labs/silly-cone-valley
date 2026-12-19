import assert from "node:assert/strict";
import { test } from "node:test";

import type { Landing } from "./api.ts";
import { defaultDeliveryTarget, hasStepsLeft, isDeliveryTarget, stageOfLanding, stageOfLandings, stepsOf, targetOptions } from "./deliverymodel.ts";

const landing = (root: string, pushed: boolean, pull_request = ""): Landing => ({ root, branch: "scv/x", pushed, pull_request, compare: "" });

test("the setting offers the four stops a work can end at, with a draft pull request as the default and no merge", () => {
  assert.deepEqual(targetOptions.map((option) => option.value), ["local", "pushed", "draft_pr", "open_pr"]);
  assert.equal(defaultDeliveryTarget, "draft_pr");
  assert.equal(isDeliveryTarget("open_pr"), true);
  assert.equal(isDeliveryTarget("merged"), false);
  assert.equal(isDeliveryTarget(""), false);
});

test("a landing sits at the stage its pull request phase and its push say, and a closed pull request leaves it pushed", () => {
  assert.equal(stageOfLanding(landing("r", false), undefined), "local");
  assert.equal(stageOfLanding(landing("r", true), undefined), "pushed");
  assert.equal(stageOfLanding(landing("r", true, "https://x/1"), undefined), "draft_pr");
  assert.equal(stageOfLanding(landing("r", true, "https://x/1"), "draft"), "draft_pr");
  assert.equal(stageOfLanding(landing("r", true, "https://x/1"), "unknown"), "draft_pr");
  assert.equal(stageOfLanding(landing("r", true, "https://x/1"), "open"), "open_pr");
  assert.equal(stageOfLanding(landing("r", true, "https://x/1"), "merged"), "merged");
  assert.equal(stageOfLanding(landing("r", true, "https://x/1"), "closed"), "pushed");
});

test("work in several roots is only as far along as its slowest root, and work with no landing has no stage", () => {
  assert.equal(stageOfLandings([], []), null);
  const two = [landing("api", true, "https://x/1"), landing("web", true)];
  assert.equal(stageOfLandings(two, [{ root: "api", address: "https://x/1", phase: "merged" }]), "pushed");
  assert.equal(stageOfLandings([landing("api", true, "https://x/1"), landing("web", true, "https://x/2")], [{ root: "api", address: "https://x/1", phase: "merged" }, { root: "web", address: "https://x/2", phase: "open" }]), "open_pr");
});

test("every step up to the current stage is spent, the preferred stop is marked, and nothing is left once merged", () => {
  assert.deepEqual(stepsOf(null, "draft_pr").map((step) => [step.label, step.reached, step.preferred]), [
    ["Commit", false, false], ["Push", false, false], ["Draft PR", false, true], ["Open PR", false, false], ["Merge", false, false],
  ]);
  assert.deepEqual(stepsOf("pushed", "open_pr").map((step) => step.reached), [true, true, false, false, false]);
  assert.deepEqual(stepsOf("merged", "local").map((step) => step.reached), [true, true, true, true, true]);
  assert.equal(hasStepsLeft(null), true);
  assert.equal(hasStepsLeft("open_pr"), true);
  assert.equal(hasStepsLeft("merged"), false);
});
