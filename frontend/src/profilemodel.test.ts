import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Usage } from "./api.ts";
import { factsOfRole, historyOf, memoryRows, modelRows, policyGroups, policyIntro, roleFacts } from "./profilemodel.ts";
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
  assert.match(modelRows("host", engineSettings)[2].note, /lede/);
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

const withEntry = (key: string, value: string) => ({ entries: engineSettings.entries.map((entry) => (entry.key === key ? { ...entry, value } : entry)) });
const textOf = (settings: Parameters<typeof policyGroups>[0]) => policyGroups(settings).flatMap((group) => [group.title, group.lead, ...group.items]).join("\n");

test("the policy words are plain, have no sandbox or clone in them, and say every persona is your regular Claude session", () => {
  const text = `${policyIntro}\n${textOf(engineSettings)}`;
  assert.doesNotMatch(text, /\bT[0-4]\b/);
  assert.doesNotMatch(text, /[$€£!]/);
  assert.doesNotMatch(text, /sandbox|clone|full access/i);
  assert.match(policyIntro, /^Every persona works as your regular Claude session, in a git worktree for each task or in place in a folder\./);
});

test("the memory sentences name the runs that always start fresh", () => {
  const notes = Object.fromEntries(["builder", "reviewer"].flatMap((role) => memoryRows(role, engineSettings)).map((row) => [row.variable, row.note]));
  assert.match(notes.SCV_BUILDER_MEMORY, /except a task that reads research, which always starts fresh/);
  assert.match(notes.SCV_REVIEWER_MEMORY, /except a research review, which always starts fresh/);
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

test("the policy names what the app still does and what it leaves to Claude, and follows the breakers setting", () => {
  const on = policyGroups(engineSettings);
  const text = on.flatMap((group) => [group.title, group.lead, ...group.items]).join("\n");

  assert.deepEqual(on.map((group) => group.id), ["restricts", "leaves"]);
  assert.match(text, /Writes by file tools to the app's own folder are refused, because a broken event log or database cannot be got back/);
  assert.match(text, /accident guard, not a wall: a shell command can still write there\. Reading the folder, searching it and shell commands that name it are left to Claude/);
  assert.doesNotMatch(text, /probe/);
  assert.match(text, /With a shell they can act as you through the app's API, including approving a push or deciding a card, and they can change the app's own data\. No tool the app itself gives them can do either\. A shell can\./);
  assert.match(text, /Read-only shell commands such as cat, grep, find and head run with no prompt in every mode/);
  assert.match(text, /run history and the event log/);
  assert.doesNotMatch(text, /work log/);
  assert.match(text, /steered and then stopped/);
  const off = policyGroups(withEntry("breakers", "off"));
  assert.match(off.flatMap((group) => group.items).join("\n"), /circuit breakers are off/);
});
