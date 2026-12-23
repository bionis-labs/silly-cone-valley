import assert from "node:assert/strict";
import { test } from "node:test";

import type { RuntimeCheck, Lane, Project } from "../api.ts";
import { clockTime } from "../format.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, noLane, okClaude } from "../testing/floorkit.ts";
import { engineSettings, notifySnapshot } from "../testing/settingskit.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { holdAnswer, installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountSettings } from "./settings.ts";

const page = installPage();
const { fake, region } = page;

const ownerLane: Lane = { paused: true, reason: "owner", resumes_at: null, detail: "" };
const usageLane: Lane = { paused: true, reason: "usage_limit", resumes_at: "2026-11-27T21:40:00Z", detail: "" };
const loginLane: Lane = { paused: true, reason: "login", resumes_at: null, detail: "the CLI needs a new login" };
const signedOut: RuntimeCheck = { ...okClaude, state: "not_signed_in", blocked: true };

const server = { lane: noLane, runtime: okClaude, settings: () => ({ status: 200, body: engineSettings as unknown }), answer: null as unknown, refuse: null as { status: number; body: unknown } | null };

function open(options: { lane?: Lane; claude?: RuntimeCheck; projects?: Project[]; settings?: () => { status: number; body: unknown } } = {}) {
  server.lane = options.lane ?? noLane;
  server.runtime = options.runtime ?? okClaude;
  server.settings = options.settings ?? (() => ({ status: 200, body: engineSettings }));
  server.answer = null;
  server.refuse = null;
  page.reset({
    "/api/v1/snapshot/settings": () => server.settings(),
    "/api/v1/snapshot/notify": () => ({ status: 200, body: notifySnapshot() }),
    "/api/v1/snapshot/desk": () => ({ status: 200, body: deskOf([], server.lane, server.runtime) }),
    "/api/v1/commands": () => server.refuse ?? { status: 200, body: { accepted: true, result: server.answer ?? server.runtime } },
  });
  const store = new Store();
  const board = boardOf([]);
  if (options.projects) board.projects = options.projects;
  store.load(deskOf([], server.lane, server.runtime), null, { board, usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const { prefs } = memoryPrefs({});
  const stop = mountSettings(host as unknown as HTMLElement, store, prefs);
  return { host, store, stop, prefs };
}

const sectionOf = (host: TestElement, id: string) => host.find("section").find((node) => node.getAttribute("aria-labelledby") === id)!;
const factsOf = (section: TestElement) => Object.fromEntries(section.find("dt").map((term, i) => [term.textContent, section.find("dd")[i].textContent]));
const button = (host: TestElement, label: string) => host.find("button").find((node) => node.textContent === label);
const disabled = (node: TestElement) => (node as unknown as { disabled: boolean }).disabled === true;
const commandTypes = () => page.commands().map((call) => JSON.parse(call.body).type);
const project = (id: string, name: string, on: boolean): Project => ({
  id, name, repository: "/r", base_branch: "main", auto_approval: { on, max_items: 4, max_size: "M", kinds: ["code", "document"], hold_seconds: 30 }, last_check: null,
});

test("the Lane section states the program, the check, the sign-in and the lane in plain words", () => {
  const { host } = open();
  assert.deepEqual(factsOf(sectionOf(host, "settings-lane")), {
    "Claude Code": "2.1.332 at /usr/local/bin/claude",
    Check: "Passed",
    "Sign-in": "No sign-in problem found",
    "New runs": "New runs start when a task is ready.",
  });
});

test("a signed out Claude Code reads as blocked and not signed in", () => {
  const { host } = open({ runtime: signedOut });
  const facts = factsOf(sectionOf(host, "settings-lane"));
  assert.equal(facts.Check, "Blocked. Claude Code is not signed in.");
  assert.equal(facts["Sign-in"], "Not signed in");
});

test("Check again sends the check command and nothing else, shows the answer and announces it", async () => {
  const { host, store } = open({ runtime: signedOut });
  server.runtime = okClaude;
  button(host, "Check again")!.fire("click");
  await page.settle();
  assert.deepEqual(commandTypes(), ["runtime.check"]);
  assert.equal(store.desk?.runtimes.claude?.state, "ok");
  assert.equal(factsOf(sectionOf(host, "settings-lane")).Check, "Passed");
  assert.equal(region.textContent, "Claude Code passed the check. Runs can start.");
});

test("Check again goes busy while it asks, comes back, and keeps the focus", async () => {
  const { host } = open();
  const again = button(host, "Check again")!;
  again.focus();
  again.fire("click");
  assert.equal(disabled(again), true);
  await page.settle();
  assert.equal(disabled(again), false);
  assert.equal(fake.activeElement, again);
  assert.equal(button(host, "Check again"), again, "the same button, not replaced");
});

test("Pause new runs sends the hold command, the section follows the engine and Resume sends the resume command", async () => {
  const { host } = open();
  server.lane = ownerLane;
  button(host, "Pause new runs")!.fire("click");
  await page.settle();
  assert.deepEqual(commandTypes(), ["lane.hold"]);
  assert.equal(factsOf(sectionOf(host, "settings-lane"))["New runs"], "Paused by you. New runs start again when you resume them.");
  assert.equal(button(host, "Pause new runs"), undefined);

  server.lane = noLane;
  button(host, "Resume new runs")!.fire("click");
  await page.settle();
  assert.deepEqual(commandTypes(), ["lane.hold", "lane.resume"]);
  assert.equal(factsOf(sectionOf(host, "settings-lane"))["New runs"], "New runs start when a task is ready.");
  assert.ok(button(host, "Pause new runs"));
});

test("the button that was focused hands its focus to the one that replaces it", async () => {
  const { host } = open();
  const pause = button(host, "Pause new runs")!;
  pause.focus();
  server.lane = ownerLane;
  pause.fire("click");
  await page.settle();
  assert.equal(fake.activeElement, button(host, "Resume new runs"));
});

test("a browser that drops the focus from a button that disables itself still gets the focus back on the new button", async () => {
  const { host } = open();
  server.lane = ownerLane;
  button(host, "Pause new runs")!.fire("click");
  fake.activeElement = null;
  await page.settle();
  assert.equal(fake.activeElement, button(host, "Resume new runs"));
});

test("a rebuild the person did not cause leaves the focus where it is", async () => {
  const { host, store } = open();
  const other = button(host, "Check again")!;
  other.focus();
  store.load(deskOf([], ownerLane, okClaude), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(fake.activeElement, other);
});

test("at a usage limit it says when runs start again and offers to pause or to start now", async () => {
  const { host } = open({ lane: usageLane });
  const line = factsOf(sectionOf(host, "settings-lane"))["New runs"];
  assert.match(line, /^Paused at the usage limit\. New runs start again at .+\.$/);
  assert.deepEqual(sectionOf(host, "settings-lane").find("button").map((node) => node.textContent), ["Check again", "Pause new runs", "Start new runs now"]);
  server.lane = noLane;
  button(host, "Start new runs now")!.fire("click");
  await page.settle();
  assert.deepEqual(commandTypes(), ["lane.resume"]);
});

test("after a sign-in pause the one lane button confirms the login", async () => {
  const { host } = open({ lane: loginLane, runtime: okClaude });
  assert.equal(factsOf(sectionOf(host, "settings-lane"))["New runs"], "Paused until you sign in again and confirm here.");
  server.lane = noLane;
  button(host, "I signed in again")!.fire("click");
  await page.settle();
  assert.deepEqual(commandTypes(), ["lane.confirm_login"]);
});

test("a refused command shows its message beside the buttons and leaves the lane as it was", async () => {
  const { host } = open();
  page.answers["/api/v1/commands"] = () => ({ status: 500, body: { error: { code: "internal", message: "something went wrong" } } });
  button(host, "Pause new runs")!.fire("click");
  await page.settle();
  const problem = sectionOf(host, "settings-lane").find("p").find((node) => node.className === "field-error")!;
  assert.equal(problem.hidden, false);
  assert.equal(problem.getAttribute("role"), "alert");
  assert.notEqual(problem.textContent, "");
  assert.equal(disabled(button(host, "Pause new runs")!), false);
  assert.equal(factsOf(sectionOf(host, "settings-lane"))["New runs"], "New runs start when a task is ready.");
});

test("the Engine section shows the snapshot under Set before start, each value with its variable in code", async () => {
  const { host } = open();
  await page.settle();
  const engine = sectionOf(host, "settings-engine");
  assert.deepEqual(engine.find("h4").map((node) => node.textContent), []);
  assert.deepEqual(engine.find("h3").map((node) => node.textContent), ["Claude Code", "Codex", "Antigravity", "Models", "Context windows", "Memory", "Safety", "Browser", "Updates", "Standup", "Logging"]);
  const facts = factsOf(engine);
  assert.equal(facts["Host model"], "opus Set with SCV_MODEL_HOST.");
  assert.match(facts["Host window"], /^The CLI's own window Set with SCV_WINDOW_HOST\./);
  assert.match(facts["Builder window"], /^200000 tokens/);
  assert.match(facts["Claude Code program"], /^\/usr\/local\/bin\/claude, version 2\.1\.332 Set with SCV_CLAUDE_BIN\./);
  assert.deepEqual(engine.find("code").map((node) => node.textContent), ["SCV_CLAUDE_BIN", "SCV_CODEX_BIN", "SCV_ANTIGRAVITY_BIN", ...engineSettings.entries.filter((entry) => !entry.editable).map((entry) => entry.variable)]);
  assert.equal(page.calls.filter((call) => call.path === "/api/v1/snapshot/settings").length, 1);
});

test("each CLI shows when it last looked for an update, or why that failed, and no row before the first look", async () => {
  const at = "2026-12-23T09:01:00Z";
  const names = (host: TestElement) => sectionOf(host, "settings-engine").find("dt").filter((node) => node.textContent === "Last update check");
  const before = open().host;
  await page.settle();
  assert.equal(names(before).length, 3);
  assert.ok(names(before).every((node) => node.hidden));

  const { host } = open({ runtime: { ...okClaude, updated_at: at, update_failure: "No network" } });
  await page.settle();
  assert.deepEqual(names(host).map((node) => node.hidden), [false, true, true]);
  const shown = sectionOf(host, "settings-engine").find("dd").filter((node) => !node.hidden && node.textContent!.startsWith("Failed at "));
  assert.deepEqual(shown.map((node) => node.textContent), [`Failed at ${clockTime(at)}. No network`]);
});

test("only the live settings have a field, Save and Reset; the rest stay read only and nothing is sent on its own", async () => {
  const { host } = open();
  await page.settle();
  const engine = sectionOf(host, "settings-engine");
  assert.deepEqual(engine.find("input").map((node) => node.getAttribute("id")), ["settings-live-model_fast"]);
  assert.deepEqual(engine.find("select").map((node) => node.getAttribute("id")), ["settings-live-breakers", "settings-live-chrome", "settings-live-cli_updates", "settings-live-skill_updates"]);
  assert.deepEqual(engine.find("button").filter((node) => !node.hidden).map((node) => node.textContent), ["Save", "Reset", "Save", "Reset", "Save", "Reset", "Save", "Reset", "Save", "Reset"]);
  assert.ok(engine.find("button").filter((node) => !node.hidden && node.textContent !== "Check again").every(disabled), "nothing changed and nothing saved here yet");
  assert.match(factsOf(engine)["Circuit breakers"], /The app's default\. Change it here or set SCV_BREAKERS\./);
  assert.deepEqual(commandTypes(), []);
});

test("Save sends settings.set with the typed value, shows the engine's answer and says it applies with no restart; Reset sends null", async () => {
  const { host } = open();
  await page.settle();
  const engine = sectionOf(host, "settings-engine");
  const field = engine.find("input").find((node) => node.getAttribute("id") === "settings-live-model_fast")! as unknown as TestElement & { value: string };
  field.value = "claude-haiku-4-5";
  field.fire("input");
  const changed = engineSettings.entries.map((entry) => (entry.key === "model_fast" ? { ...entry, value: "claude-haiku-4-5", input: "claude-haiku-4-5", source: "settings" } : entry));
  server.answer = { entries: changed };
  engine.find("button").find((node) => node.getAttribute("id") === "settings-live-model_fast-save")!.fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body).payload), [{ key: "model_fast", value: "claude-haiku-4-5" }]);
  assert.equal(region.textContent, "Fast model is claude-haiku-4-5 from now on. No restart needed.");
  const after = sectionOf(host, "settings-engine");
  assert.match(factsOf(after)["Fast model"], /Saved here\. It wins over SCV_MODEL_FAST\./);

  server.answer = { entries: engineSettings.entries };
  after.find("button").find((node) => node.getAttribute("id") === "settings-live-model_fast-reset")!.fire("click");
  await page.settle();
  assert.deepEqual(JSON.parse(page.commands()[1].body).payload, { key: "model_fast", value: null });
  assert.equal(region.textContent, "Fast model is back to haiku, the app's default.");
});

test("Use my Chrome is an on and off choice that sends the chrome key on Save and null on Reset", async () => {
  const { host } = open();
  await page.settle();
  const engine = sectionOf(host, "settings-engine");
  const field = engine.find("select").find((node) => node.getAttribute("id") === "settings-live-chrome")! as unknown as TestElement & { value: string };
  assert.equal(engine.find("label").find((label) => label.getAttribute("for") === "settings-live-chrome")?.textContent, "Use my Chrome");
  assert.deepEqual(field.find("option").map((option) => option.getAttribute("value")), ["on", "off"]);
  assert.equal(field.value, "off");
  field.value = "on";
  field.fire("change");
  server.answer = { entries: engineSettings.entries.map((entry) => (entry.key === "chrome" ? { ...entry, value: "on", input: "on", source: "settings" } : entry)) };
  engine.find("button").find((node) => node.getAttribute("id") === "settings-live-chrome-save")!.fire("click");
  await page.settle();

  assert.equal(region.textContent, "Use my Chrome is on from each persona's next run.");
  const reset = sectionOf(host, "settings-engine").find("button").find((node) => node.getAttribute("id") === "settings-live-chrome-reset")!;
  assert.equal(reset.getAttribute("aria-label"), "Reset use my Chrome");
  server.answer = { entries: engineSettings.entries };
  reset.fire("click");
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body).payload), [{ key: "chrome", value: "on" }, { key: "chrome", value: null }]);
});

test("a refused save keeps the typed value, says why and puts the focus back in the field", async () => {
  const { host, store } = open();
  store.setCapabilities(["settings.set"]);
  await page.settle();
  const engine = sectionOf(host, "settings-engine");
  const field = engine.find("input").find((node) => node.getAttribute("id") === "settings-live-model_fast")! as unknown as TestElement & { value: string; disabled: boolean };
  assert.equal(field.disabled, false);
  field.value = "claude-haiku-4-5";
  field.fire("input");
  server.refuse = { status: 500, body: { error: { code: "internal", message: "the settings file could not be written" } } };
  engine.find("button").find((node) => node.getAttribute("id") === "settings-live-model_fast-save")!.fire("click");
  await page.settle();

  const problem = engine.find("p").find((node) => node.getAttribute("id") === "settings-live-model_fast-problem")!;
  assert.equal(problem.hidden, false);
  assert.match(problem.textContent, /could not be written/);
  assert.equal(field.value, "claude-haiku-4-5");
  assert.equal(field.disabled, false);
  assert.equal(fake.activeElement, field);
});

test("the page shows exactly the variables the snapshot names, never one it was not given, and no money", async () => {
  const given = engineSettings.entries.slice(0, 2).map((entry) => ({ ...entry, variable: entry.variable.replace("MODEL", "ODD") }));
  const { host } = open({ settings: () => ({ status: 200, body: { entries: given } }) });
  await page.settle();
  assert.deepEqual(host.find("code").map((node) => node.textContent), ["SCV_CLAUDE_BIN", "SCV_CODEX_BIN", "SCV_ANTIGRAVITY_BIN", "SCV_ODD_HOST", "SCV_ODD_BUILDER"]);
  assert.doesNotMatch(host.textContent, /MCP_TOKEN|SCV_ROOT|API_KEY|\$|dollar|price|budget/i);
});

test("a failing snapshot shows a plain error with Try again, and the rest of the page still works", async () => {
  const { host, prefs } = open({ settings: () => ({ status: 500, body: { error: { code: "internal", message: "the engine could not say" } } }) });
  await page.settle();
  const engine = sectionOf(host, "settings-engine");
  const problem = engine.find("p").find((node) => node.getAttribute("role") === "alert" && node.textContent !== "")!;
  assert.equal(problem.hidden, false);
  assert.match(problem.textContent, /^Could not read the engine settings\. /);
  assert.deepEqual(engine.find("h3").map((node) => node.textContent), ["Claude Code", "Codex", "Antigravity"], "no group was drawn");
  const retry = button(host, "Try again")!;
  assert.equal(retry.hidden, false);

  const theme = host.find("input").find((input) => input.getAttribute("name") === "theme" && input.getAttribute("value") === "night")!;
  (theme as unknown as { checked: boolean }).checked = true;
  theme.fire("change");
  assert.equal(prefs.get().theme, "night");
  button(host, "Pause new runs")!.fire("click");
  await page.settle();
  assert.deepEqual(commandTypes(), ["lane.hold"]);
  assert.ok(sectionOf(host, "settings-projects"));
});

test("Try again reads the snapshot again and replaces the error with the values", async () => {
  const { host } = open({ settings: () => ({ status: 500, body: { error: { code: "internal", message: "no" } } }) });
  await page.settle();
  server.settings = () => ({ status: 200, body: engineSettings });
  const retry = button(host, "Try again")!;
  retry.fire("click");
  assert.equal(disabled(retry), true);
  await page.settle();
  const engine = sectionOf(host, "settings-engine");
  assert.equal(engine.find("dl").length, 11);
  assert.equal(engine.find("p").find((node) => node.getAttribute("role") === "alert")!.hidden, true);
  assert.equal(retry.hidden, true);
  assert.equal(page.calls.filter((call) => call.path === "/api/v1/snapshot/settings").length, 2);
});

test("a successful Try again announces it and moves the focus to the Set before start heading", async () => {
  const { host } = open({ settings: () => ({ status: 500, body: { error: { code: "internal", message: "no" } } }) });
  await page.settle();
  server.settings = () => ({ status: 200, body: engineSettings });
  const retry = button(host, "Try again")!;
  retry.focus();
  retry.fire("click");
  await page.settle();
  const heading = sectionOf(host, "settings-engine").find("h2")[0];
  assert.equal(heading.getAttribute("tabindex"), "-1");
  assert.equal(fake.activeElement, heading);
  assert.equal(region.textContent, "Engine settings loaded.");
});

test("the first successful read announces nothing and does not take the focus", async () => {
  const { host } = open();
  const other = button(host, "Check again")!;
  other.focus();
  await page.settle();
  assert.equal(fake.activeElement, other);
  assert.equal(region.textContent, "");
  assert.ok(sectionOf(host, "settings-engine").find("dl").length > 1);
});

test("a failed Try again says so again, keeps the button and announces nothing", async () => {
  const { host } = open({ settings: () => ({ status: 500, body: { error: { code: "internal", message: "no" } } }) });
  await page.settle();
  button(host, "Try again")!.fire("click");
  await page.settle();
  assert.equal(button(host, "Try again")!.hidden, false);
  assert.equal(region.textContent, "");
});

test("the Program line follows the check on the desk, with no second read of the settings snapshot", async () => {
  const { host } = open();
  await page.settle();
  server.runtime = { ...okClaude, found: "2.1.340" };
  button(host, "Check again")!.fire("click");
  await page.settle();
  assert.match(factsOf(sectionOf(host, "settings-engine"))["Claude Code program"], /^\/usr\/local\/bin\/claude, version 2\.1\.340 /);
  assert.equal(page.calls.filter((call) => call.path === "/api/v1/snapshot/settings").length, 1);
});

test("an answer that arrives after the page was left changes nothing", async () => {
  const { host, stop } = open();
  stop();
  await page.settle();
  assert.deepEqual(sectionOf(host, "settings-engine").find("h3").map((node) => node.textContent), ["Claude Code", "Codex", "Antigravity"]);
});

test("the Projects section lists each project with its switch state and a link to its page, and edits nothing", () => {
  const { host } = open({ projects: [project("p1", "Alpha", true), project("p2", "Beta", false)] });
  const section = sectionOf(host, "settings-projects");
  assert.deepEqual(section.find("a").map((link) => [link.textContent, link.getAttribute("href")]), [["Alpha", "#/projects/p1"], ["Beta", "#/projects/p2"]]);
  assert.deepEqual(section.find("li").map((row) => row.find("span")[0].textContent), ["Auto-approval on", "Auto-approval off"]);
  for (const tag of ["input", "select", "button"]) assert.equal(section.find(tag).length, 0, tag);
});

test("the Projects section follows the board and says so when there are no projects", () => {
  const { host, store } = open({ projects: [] });
  const section = sectionOf(host, "settings-projects");
  assert.equal(section.find("li").length, 0);
  assert.equal(section.find("p").find((node) => node.textContent === "There are no projects yet.")!.hidden, false);
  const board = boardOf([]);
  board.projects = [project("p1", "Alpha", true)];
  store.load(deskOf([], noLane, okClaude), null, { board, usage: {} as never, goals: [] });
  assert.equal(section.find("li").length, 1);
  assert.equal(section.find("p").find((node) => node.textContent === "There are no projects yet.")!.hidden, true);
});

test("the Footprint section links to the footprint page", () => {
  const { host } = open();
  const link = sectionOf(host, "settings-footprint").find("a")[0];
  assert.equal(link.textContent, "See the footprint");
  assert.equal(link.getAttribute("href"), "#/footprint");
});

test("leaving the page stops the lane and project sections following the store", () => {
  const { host, store, stop } = open({ projects: [project("p1", "Alpha", true)] });
  stop();
  const board = boardOf([]);
  board.projects = [project("p1", "Alpha", false), project("p2", "Beta", true)];
  store.load(deskOf([], ownerLane, okClaude), null, { board, usage: {} as never, goals: [] });
  assert.equal(sectionOf(host, "settings-projects").find("li").length, 1);
  assert.equal(factsOf(sectionOf(host, "settings-lane"))["New runs"], "New runs start when a task is ready.");
});

test("every sentence on the new sections is plain: no exclamation marks, every button that shows starts with a verb, headings in sentence case", async () => {
  const { host } = open({ lane: usageLane, projects: [project("p1", "Alpha", true)] });
  await page.settle();
  assert.doesNotMatch(host.textContent, /!/);
  const shown = host.find("button").filter((node) => !node.hidden && node.className !== "look-swatch" && node.className !== "look-chip").map((node) => node.textContent);
  assert.ok(shown.includes("Check again") && shown.includes("Start new runs now"), shown.join(", "));
  const verbs = ["Make", "Reset", "Check", "Pause", "Resume", "Start", "Try", "Open", "Allow", "Read", "Save", "Use", "Clear", "Turn", "Add", "Pair"];
  for (const label of shown) assert.ok(verbs.includes(label.split(" ")[0]), label);
  for (const heading of [...host.find("h2"), ...host.find("h3"), ...host.find("h4")]) assert.match(heading.textContent.replace(/(?<=.)Floor/, "floor").replace("Claude Code", "Claude code").replace("GitHub", "Github"), /^[A-Z][^A-Z]*$/, heading.textContent);
});

test("when the check already says signed out, the sign-in pause is covered: no sign in again button, and the section says no runs start", () => {
  const { host } = open({ lane: loginLane, runtime: signedOut });
  const lane = sectionOf(host, "settings-lane");
  assert.deepEqual(lane.find("button").map((node) => node.textContent), ["Check again"]);
  const facts = factsOf(lane);
  assert.equal(facts["Sign-in"], "Not signed in");
  assert.equal(facts["New runs"], "No runs start until Claude Code passes the check.");
});

test("a login pause with a passing check names the failed sign-in and keeps the button that confirms it", () => {
  const { host } = open({ lane: loginLane, runtime: okClaude });
  assert.equal(factsOf(sectionOf(host, "settings-lane"))["Sign-in"], "A run reported a failed sign-in.");
  assert.ok(button(host, "I signed in again"));
});

test("when the check passes after being covered the confirm button appears by itself", async () => {
  const { host } = open({ lane: loginLane, runtime: signedOut });
  server.runtime = okClaude;
  button(host, "Check again")!.fire("click");
  await page.settle();
  assert.ok(button(host, "I signed in again"));
});

test("a command that failed does not leave the page ready to steal the focus when the lane changes later", async () => {
  const { host, store } = open();
  page.answers["/api/v1/commands"] = () => ({ status: 500, body: { error: { code: "internal", message: "no" } } });
  button(host, "Pause new runs")!.fire("click");
  await page.settle();
  fake.activeElement = null;
  store.load(deskOf([], ownerLane, okClaude), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.ok(button(host, "Resume new runs"));
  assert.equal(fake.activeElement, null, "the focus was not moved");
});

test("Save is the primary button of a live setting and its field, Save and Reset share one actions row", async () => {
  const { host } = open();
  await page.settle();
  const engine = sectionOf(host, "settings-engine");
  const save = engine.find("button").find((node) => node.getAttribute("id") === "settings-live-model_fast-save")!;

  assert.equal(save.className, "primary");
  assert.equal(save.parent!.className, "actions");
  assert.equal(save.parent!.parent!.className, "live-setting");
  assert.deepEqual(save.parent!.children.map((node) => (node as TestElement).getAttribute("id")), ["settings-live-model_fast", "settings-live-model_fast-save", "settings-live-model_fast-reset"]);
});

const at = "2026-12-03T10:00:00Z";
const changedKey = (store: Store, key: string, seq = 1) => store.ingest({ seq, type: "settings.changed", v: 1, at, data: { key, from: null, to: "x" } } as never);
const withValue = (key: string, value: string, from = engineSettings) => ({ entries: from.entries.map((entry) => (entry.key === key ? { ...entry, value, input: value, source: "settings" as const } : entry)) });
const settingsReads = () => page.calls.filter((call) => call.path === "/api/v1/snapshot/settings").length;
const liveField = (host: TestElement, key: string) => sectionOf(host, "settings-engine").byId(`settings-live-${key}`) as unknown as TestElement & { value: string; disabled: boolean };
const resync = (store: Store) => store.load(deskOf([], server.lane, server.runtime), null, { board: boardOf([]), usage: {} as never, goals: [] });
const live = async () => {
  const opened = open();
  opened.store.setCapabilities(["settings.set"]);
  await page.settle();
  return opened;
};

test("a setting changed in another window shows on an open Settings screen, whichever live key it is", async () => {
  for (const [key, value] of [["chrome", "on"], ["model_fast", "claude-haiku-4-5"]]) {
    const { host, store } = await live();
    server.settings = () => ({ status: 200, body: withValue(key, value) });
    const before = settingsReads();
    changedKey(store, key);
    await page.settle();

    assert.equal(liveField(host, key).value, value);
    assert.equal((liveField(host, `${key}-reset`)).disabled, false);
    assert.match(factsOf(sectionOf(host, "settings-engine"))[engineSettings.entries.find((entry) => entry.key === key)!.label], /Saved here/);
    assert.equal(settingsReads(), before + 1);
  }
});

test("after a resync an open Settings screen reads the live settings again, once", async () => {
  const { host, store } = await live();
  server.settings = () => ({ status: 200, body: withValue("chrome", "on") });
  const before = settingsReads();
  resync(store);
  await page.settle();

  assert.equal(liveField(host, "chrome").value, "on");
  assert.equal(settingsReads(), before + 1);
});

test("a reread keeps a typed value, a picked value and the keyboard focus", async () => {
  const { host, store } = await live();
  const typed = liveField(host, "model_fast");
  typed.value = "claude-haiku-4-5";
  typed.fire("input");
  const picked = liveField(host, "breakers");
  picked.value = "off";
  picked.fire("change");
  typed.focus();
  server.settings = () => ({ status: 200, body: withValue("chrome", "on") });
  changedKey(store, "chrome");
  await page.settle();

  assert.equal(liveField(host, "model_fast").value, "claude-haiku-4-5");
  assert.equal(liveField(host, "breakers").value, "off");
  assert.equal(liveField(host, "chrome").value, "on");
  assert.equal(fake.activeElement, liveField(host, "model_fast"));
});

test("a reread that was out when a save answered does not put the old value back", async () => {
  const { host, store } = await live();
  const releaseRead = holdAnswer("snapshot/settings");
  changedKey(store, "model_fast");
  const field = liveField(host, "chrome");
  field.value = "on";
  field.fire("change");
  server.answer = withValue("chrome", "on");
  server.settings = () => ({ status: 200, body: withValue("chrome", "on") });
  liveField(host, "chrome-save").fire("click");
  await page.settle();
  await releaseRead();

  assert.equal(liveField(host, "chrome").value, "on");
  assert.equal(liveField(host, "chrome-save").disabled, true);
});

test("a change that lands while a save is out is read once the save ends", async () => {
  const { host, store } = await live();
  const field = liveField(host, "chrome");
  field.value = "on";
  field.fire("change");
  server.answer = withValue("chrome", "on");
  const releaseSave = holdAnswer("/api/v1/commands");
  liveField(host, "chrome-save").fire("click");
  await page.settle();
  server.settings = () => ({ status: 200, body: withValue("model_fast", "sonnet", withValue("chrome", "on")) });
  changedKey(store, "model_fast");
  await page.settle();
  await releaseSave();

  assert.equal(liveField(host, "model_fast").value, "sonnet");
  assert.equal(liveField(host, "chrome").value, "on");
});

test("opened before the capabilities arrive, the live controls enable when they do", async () => {
  const { host, store } = open();
  await page.settle();
  assert.equal(liveField(host, "chrome").disabled, true);
  store.setCapabilities(["settings.set"]);

  assert.equal(liveField(host, "chrome").disabled, false);
  assert.equal(liveField(host, "model_fast").disabled, false);
});

test("a failed reread keeps the screen and says so", async () => {
  const { host, store } = await live();
  server.settings = () => ({ status: 500, body: { error: { code: "internal", message: "no" } } });
  changedKey(store, "chrome");
  await page.settle();

  assert.equal(liveField(host, "chrome").value, "off");
  assert.ok(button(host, "Try again") && !button(host, "Try again")!.hidden);
});
