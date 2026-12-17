import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Usage } from "./api.ts";
import { factsOfRole, historyOf, memoryRows, modelRows, roleFacts, shellWarning } from "./profilemodel.ts";
import { run, task, team } from "./testing/floorkit.ts";
import { engineSettings } from "./testing/settingskit.ts";

const golden = readFileSync(new URL("../../bridges/testdata/role_groups.txt", import.meta.url), "utf8")
  .trim()
  .split("\n")
  .map((line) => line.split("\t"));
const defaultTeam = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

test("every role states the model group and the memory switches the engine's own test pins", () => {
  assert.equal(golden.length, 11);
  for (const [role, group, keys] of golden) {
    const facts = factsOfRole(role);
    assert.equal(facts.group, group, role);
    assert.equal(facts.switches.join(",") || "-", keys, role);
  }
  assert.deepEqual(Object.keys(roleFacts).sort(), golden.map(([role]) => role).sort());
});

test("every persona of the default team has a role the page can state", () => {
  for (const persona of defaultTeam) assert.ok(roleFacts[persona.role], persona.role);
});

test("a role the page does not know gets what the engine gives every role that is not the host or the reviewer", () => {
  const facts = factsOfRole("intern");
  assert.equal(facts.group, "builder");
  assert.deepEqual(facts.switches, []);
  assert.equal(facts.title, "intern");
});

test("the host's model rows are the host model and window, and the fast model with what it does", () => {
  assert.deepEqual(
    modelRows("host", engineSettings).map((row) => [row.label, row.value, row.variable]),
    [["Host model", "opus", "SCV_MODEL_HOST"], ["Host window", "The CLI's own window", "SCV_WINDOW_HOST"], ["Fast model", "haiku", "SCV_MODEL_FAST"]],
  );
});

test("the reviewer uses the reviewer model, and every other role uses the builder model", () => {
  assert.deepEqual(modelRows("reviewer", engineSettings).map((row) => row.variable), ["SCV_MODEL_REVIEWER", "SCV_WINDOW_REVIEWER"]);
  for (const role of ["architect", "builder", "researcher", "pm", "qa", "legal", "growth", "devops", "ux"]) {
    assert.deepEqual(modelRows(role, engineSettings).map((row) => row.variable), ["SCV_MODEL_BUILDER", "SCV_WINDOW_BUILDER"], role);
  }
});

test("model rows follow the settings the engine sent and say nothing about a value it did not send", () => {
  const changed = { entries: engineSettings.entries.map((entry) => (entry.key === "model_builder" ? { ...entry, value: "haiku" } : entry)) };
  assert.equal(modelRows("builder", changed)[0].value, "haiku");
  assert.deepEqual(modelRows("builder", { entries: [] }), []);
});

test("memory rows name the variable of each switch that applies to the role", () => {
  assert.deepEqual(memoryRows("builder", engineSettings).map((row) => [row.variable, row.value]), [["SCV_BUILDER_MEMORY", "on"], ["SCV_BUILDER_COMPACT", "on"]]);
  assert.deepEqual(memoryRows("architect", engineSettings).map((row) => row.variable), ["SCV_BUILDER_MEMORY", "SCV_BUILDER_COMPACT"]);
  assert.deepEqual(memoryRows("reviewer", engineSettings).map((row) => [row.variable, row.value]), [["SCV_REVIEWER_MEMORY", "on"]]);
  assert.deepEqual(memoryRows("researcher", engineSettings).map((row) => [row.variable, row.value]), [["SCV_RESEARCH_MEMORY", "off"]]);
  assert.deepEqual(memoryRows("host", engineSettings), []);
  assert.match(factsOfRole("host").keeps, /No memory switch applies/);
  assert.deepEqual(memoryRows("qa", engineSettings).map((row) => row.variable), ["SCV_BUILDER_MEMORY", "SCV_BUILDER_COMPACT"]);
  assert.deepEqual(memoryRows("pm", engineSettings).map((row) => row.variable), ["SCV_BUILDER_MEMORY", "SCV_BUILDER_COMPACT", "SCV_RESEARCH_MEMORY"]);
});

const usage: Usage = {
  as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, windows: [],
  personas: [{ persona_id: "dinesh", runs: 4, turns: 12, input_tokens: 1500, output_tokens: 90000, cache_read_tokens: 5, cache_write_tokens: 6, context_tokens: 42000 }],
  rooms: { opened: 0, decided: 0, to_you: 0, closed: 0, runs: 0, turns: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0 },
};

test("history counts runs, turns and tokens from the usage snapshot and has no money", () => {
  const { rows } = historyOf("dinesh", usage, [], []);
  const byLabel = Object.fromEntries(rows.map((row) => [row.label, row.value]));
  assert.equal(byLabel.Runs, "4");
  assert.equal(byLabel.Turns, "12");
  assert.equal(byLabel["Tokens in"], "1,500");
  assert.equal(byLabel["Tokens out"], "90K");
  assert.equal(byLabel["Conversation size"], undefined);
  assert.doesNotMatch(JSON.stringify(rows), /[$€£]|price|cost/i);
});

test("history says not known yet before usage has loaded, and zero for a persona with no runs", () => {
  assert.equal(historyOf("dinesh", null, [], []).rows[0].value, "Not known yet");
  assert.equal(historyOf("carla", usage, [], []).rows[0].value, "0");
});

test("running now counts only the live runs of the persona", () => {
  const runs = [run("r1", "dinesh", { state: "ended" }), run("r2", "carla"), run("r3", "dinesh", { state: "hibernated" }), run("r4", "dinesh", { state: "live" }), run("r5", "carla")];
  const history = historyOf("dinesh", usage, runs, []);
  assert.equal(history.rows.find((row) => row.label === "Running now")?.value, "1");
  assert.equal(historyOf("john", usage, runs, []).rows.find((row) => row.label === "Running now")?.value, "0");
});

test("history counts the tasks given to the persona and how many are done", () => {
  const tasks = [task("t1", { persona_id: "dinesh", state: "done" }), task("t2", { persona_id: "dinesh", state: "active" }), task("t3", { persona_id: "carla", state: "done" })];
  assert.equal(historyOf("dinesh", usage, [], tasks).rows.at(-1)?.value, "2 given, 1 done");
  assert.equal(historyOf("john", usage, [], tasks).rows.at(-1)?.value, "None given");
});

test("the permissions panel is one plain warning about the shell acting as you through the app's API", () => {
  assert.match(shellWarning, /act as you through the app's API, including approving a push or deciding a card/);
  assert.doesNotMatch(shellWarning, /\bT[0-4]\b|[$€£!]|sandbox|clone|full access/i);
});
