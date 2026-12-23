import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { RuntimeCheck, RuntimeState, Lane } from "./api.ts";
import { autoApprovalText, liveSettingHint, liveResetText, liveSavedText, liveValueProblem, movedEveryoneText, runtimeProgram, runtimeUpdateText, engineGroups, laneFacts, laneLine, notKnownYet, signInCovered } from "./settingsmodel.ts";
import { clockTime } from "./format.ts";
import { boardOf, deskOf, noLane, okClaude } from "./testing/floorkit.ts";
import { engineSettings } from "./testing/settingskit.ts";

const check = (state: RuntimeState, extra: Partial<RuntimeCheck> = {}): RuntimeCheck => ({
  ...okClaude, state, blocked: !["ok", "ok_newer_minor"].includes(state), ...extra,
});

function shapeOf(value: unknown, path = ""): string[] {
  if (Array.isArray(value)) return value.length === 0 ? [`${path}[] empty`] : [...new Set(value.flatMap((item) => shapeOf(item, `${path}[]`)))];
  if (typeof value === "object" && value !== null) return Object.entries(value).flatMap(([key, item]) => shapeOf(item, `${path}.${key}`));
  return [`${path} ${typeof value === "boolean" ? "bool" : typeof value}`];
}

function goldenShape(group: string): string[] {
  const lines = readFileSync(new URL("../../drivers/httpapi/testdata/snapshot_shapes.txt", import.meta.url), "utf8").split("\n");
  const found = new Set<string>();
  for (const line of lines) {
    const parts = /^(.+?) (\.\S+) (\S+)$/.exec(line);
    if (parts?.[1] === group) found.add(`${parts[2]} ${parts[3]}`);
  }
  return [...found].sort();
}

test("the client's settings type is the shape the engine pins in its golden file", () => {
  assert.deepEqual([...new Set(shapeOf(engineSettings))].sort(), goldenShape("settings"));
});

test("the sample snapshot holds the closed list of variables, each once, every one starting with SCV_, and nothing but the entries", () => {
  const variables = engineSettings.entries.map((entry) => entry.variable);
  assert.equal(new Set(variables).size, variables.length);
  assert.ok(variables.every((name) => /^SCV_[A-Z_]+$/.test(name)));
  assert.equal(variables.includes("SCV_MCP_TOKEN"), false);
  assert.deepEqual(Object.keys(engineSettings), ["entries"]);
});

test("the entries are grouped in the order the engine sends them, a group once", () => {
  assert.deepEqual(engineGroups(engineSettings).map((group) => [group.title, group.entries.length]), [
    ["Models", 4], ["Context windows", 3], ["Memory", 4], ["Safety", 1], ["Browser", 1], ["Updates", 2], ["Standup", 3], ["Logging", 1],
  ]);
  assert.deepEqual(engineGroups({ ...engineSettings, entries: [] }), []);
});

test("the program line says where Claude Code is and which version the check found, from the desk's check", () => {
  assert.equal(runtimeProgram(okClaude), "/usr/local/bin/claude, version 2.1.332");
  assert.equal(runtimeProgram(check("ok", { found: "" })), "/usr/local/bin/claude");
  assert.equal(runtimeProgram(check("missing", { found: "" })), "/usr/local/bin/claude. Not found.");
  assert.equal(runtimeProgram(check("unknown_version", { found: "" })), "/usr/local/bin/claude");
  assert.equal(runtimeProgram(undefined), notKnownYet);
});

test("the last update check is a time, or the time it failed with the CLI's own reason, and nothing before the first one", () => {
  const at = "2026-12-23T09:01:00Z";
  assert.equal(runtimeUpdateText(undefined), "");
  assert.equal(runtimeUpdateText(okClaude), "");
  assert.equal(runtimeUpdateText(check("ok", { updated_at: null, update_failure: "" })), "");
  assert.equal(runtimeUpdateText(check("ok", { updated_at: at, update_failure: "" })), clockTime(at));
  assert.equal(runtimeUpdateText(check("ok", { updated_at: at, update_failure: "No \u202enetwork" })), `Failed at ${clockTime(at)}. No <U+202E>network`);
});

test("updating the CLIs is an on and off choice that applies from now on", () => {
  assert.equal(liveValueProblem("cli_updates", "off"), "");
  assert.equal(liveValueProblem("cli_updates", "maybe"), "Choose on or off.");
  assert.equal(liveSettingHint("cli_updates"), "");
  const entry = engineSettings.entries.find((each) => each.key === "cli_updates")!;
  assert.equal(liveSavedText({ ...entry, value: "off" }), "Update CLIs automatically is off from now on. No restart needed.");
});

test("updating the skills is an on and off choice that applies from now on", () => {
  assert.equal(liveValueProblem("skill_updates", "off"), "");
  assert.equal(liveValueProblem("skill_updates", "maybe"), "Choose on or off.");
  const entry = engineSettings.entries.find((each) => each.key === "skill_updates")!;
  assert.equal(liveSavedText({ ...entry, value: "off" }), "Update skills automatically is off from now on. No restart needed.");
});

test("each lane sentence says what holds new runs and what frees them", () => {
  const tests: [string, Lane, RegExp][] = [
    ["running", noLane, /^New runs start when a task is ready\.$/],
    ["owner", { paused: true, reason: "owner", resumes_at: null, detail: "" }, /^Paused by you\. New runs start again when you resume them\.$/],
    ["login", { paused: true, reason: "login", resumes_at: null, detail: "" }, /^Paused until you sign in again and confirm here\.$/],
    ["usage with a time", { paused: true, reason: "usage_limit", resumes_at: "2026-11-27T21:40:00Z", detail: "" }, /^Paused at the usage limit\. New runs start again at .+\.$/],
    ["usage without", { paused: true, reason: "usage_limit", resumes_at: null, detail: "" }, /^Paused at the usage limit\.$/],
  ];
  for (const [name, lane, want] of tests) assert.match(laneLine(lane), want, name);
});

const factsOf = (desk: Parameters<typeof laneFacts>[0]) => Object.fromEntries(laneFacts(desk).map(({ label, value }) => [label, value]));
const loginLane: Lane = { paused: true, reason: "login", resumes_at: null, detail: "" };

test("the lane facts follow the check: passed, newer than tested, blocked, missing and too old", () => {
  const rows = (c: RuntimeCheck, lane: Lane = noLane) => factsOf(deskOf([], lane, c));
  assert.deepEqual(rows(okClaude), { "Claude Code": "2.1.332 at /usr/local/bin/claude", Check: "Passed", "Sign-in": "No sign-in problem found", "New runs": "New runs start when a task is ready." });
  assert.equal(rows(check("ok_newer_minor", { found: "2.2.0" })).Check, "Passed. Claude Code 2.2.0 is newer than the version this app was tested on.");
  assert.equal(rows(check("not_signed_in")).Check, "Blocked. Claude Code is not signed in.");
  assert.equal(rows(check("not_signed_in"))["Sign-in"], "Not signed in");
  assert.equal(rows(check("missing", { found: "" }))["Claude Code"], "Not found");
  assert.equal(rows(check("missing", { found: "" }))["Sign-in"], "Not known until the check passes");
  assert.equal(rows(check("unknown_version", { found: "" }))["Claude Code"], "Version not known at /usr/local/bin/claude");
  assert.equal(rows(check("too_old", { found: "2.0.1" })).Check, "Blocked. Claude Code 2.0.1 is too old.");
});

test("with no desk yet every fact says it is not known, and never that runs start or that the check was made", () => {
  assert.deepEqual(factsOf(null), { "Claude Code": notKnownYet, Check: notKnownYet, "Sign-in": notKnownYet, "New runs": notKnownYet });
});

test("a blocked check says no runs start, whatever the lane says, and a passing one lets the lane speak", () => {
  for (const state of ["missing", "too_old", "unknown_version", "not_signed_in"] as const) {
    assert.equal(factsOf(deskOf([], noLane, check(state)))["New runs"], "No runs start until Claude Code passes the check.", state);
    assert.equal(factsOf(deskOf([], loginLane, check(state)))["New runs"], "No runs start until Claude Code passes the check.", state);
  }
  assert.equal(factsOf(deskOf([], loginLane, okClaude))["New runs"], "Paused until you sign in again and confirm here.");
});

test("a login pause with a passing check says a run reported the failed sign-in, and a signed out check says not signed in", () => {
  assert.equal(factsOf(deskOf([], loginLane, okClaude))["Sign-in"], "A run reported a failed sign-in.");
  assert.equal(factsOf(deskOf([], loginLane, check("not_signed_in")))["Sign-in"], "Not signed in");
  assert.equal(factsOf(deskOf([], { ...loginLane, paused: false }, okClaude))["Sign-in"], "No sign-in problem found");
});

test("the sign-in pause is covered when the check already says signed out, as the banner decides", () => {
  assert.equal(signInCovered(deskOf([], loginLane, check("not_signed_in"))), true);
  assert.equal(signInCovered(deskOf([], loginLane, okClaude)), false);
  assert.equal(signInCovered(deskOf([], noLane, check("not_signed_in"))), false);
  assert.equal(signInCovered(null), false);
});

test("a project's switch reads on or off, in words that match the Projects page", () => {
  const [project] = boardOf([]).projects;
  assert.equal(autoApprovalText(project), "Auto-approval on");
  assert.equal(autoApprovalText({ auto_approval: { ...project.auto_approval, on: false } }), "Auto-approval off");
});

test("the default agent takes only a known runtime and moving everyone is said in words", () => {
  assert.equal(liveValueProblem("default_runtime", "codex"), "");
  assert.notEqual(liveValueProblem("default_runtime", "gemini"), "");
  assert.equal(movedEveryoneText("codex", 0), "Everyone already uses Codex.");
  assert.equal(movedEveryoneText("codex", 1), "1 person uses Codex now.");
  assert.equal(movedEveryoneText("antigravity", 5), "5 people use Antigravity now.");
  assert.equal(liveSettingHint("default_runtime"), "");
  assert.notEqual(liveSettingHint("breakers"), "");
});

test("Use my Chrome takes on or off and carries no hint", () => {
  assert.equal(liveValueProblem("chrome", "on"), "");
  assert.equal(liveValueProblem("chrome", "off"), "");
  assert.equal(liveValueProblem("chrome", "maybe"), "Choose on or off.");
  assert.equal(liveSettingHint("chrome"), "");
});

test("Use my Chrome applies from each persona's next run, the other settings from now on", () => {
  const entry = (key: string, label: string, value: string) => ({ group: "g", key, label, value, variable: "SCV_X", source: "settings" as const });
  assert.equal(liveSavedText(entry("chrome", "Use my Chrome", "on")), "Use my Chrome is on from each persona's next run.");
  assert.equal(liveSavedText(entry("chrome", "Use my Chrome", "off")), "Use my Chrome is off from each persona's next run.");
  assert.equal(liveSavedText(entry("max_live", "Live runs at once", "4")), "Live runs at once is 4 from now on. No restart needed.");
  assert.equal(liveResetText(entry("chrome", "Use my Chrome", "off")), "Use my Chrome is back to off, the app's default.");
});
