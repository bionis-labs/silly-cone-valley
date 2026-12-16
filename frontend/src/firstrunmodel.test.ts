import assert from "node:assert/strict";
import { test } from "node:test";

import type { RuntimeCheck, RuntimeState, FirstRunState } from "./api.ts";
import {
  allDone, canContinue, runtimeReady, runtimeStatus, emptyGoalText, entryStep, exampleGoals, firstGoal, fixText, needsFirstProject, nextOf, parseStep, previousOf, redirectsToSetup,
  setupGate, showsLoginNote, useForEveryone, startBlock, stepCount, stepTitle, steps, summaryOf, teamHiringDoneText, teamStartsSmallText, type SetupFacts, type Step,
} from "./firstrunmodel.ts";
import { goal, okClaude, projectAt, rootAt } from "./testing/floorkit.ts";

const claude = (state: RuntimeState): RuntimeCheck => ({ ...okClaude, state, blocked: !["ok", "ok_newer_minor"].includes(state) });
const project = projectAt("p", "Demo", rootAt("/r", "main"));

type Shorthand = Partial<Omit<SetupFacts, "runtimes">> & { runtime?: RuntimeCheck | undefined; codex?: RuntimeCheck | undefined };

const facts = (extra: Shorthand = {}): SetupFacts => {
  const { runtime, codex, ...rest } = extra;
  return { loaded: true, state: "open", projects: [], goals: [], ...rest, runtimes: { claude: "runtime" in extra ? runtime : okClaude, codex } };
};
const withProject = { projects: [project] };
const withGoal = { goals: [goal("g", { brief: "Add a readme\nwith more" })] };

test("the five steps are in the order of the flow and each counts itself in words", () => {
  assert.deepEqual([...steps], ["welcome", "runtime", "project", "host", "done"]);
  assert.equal(stepCount("welcome"), "Step 1 of 5");
  assert.equal(stepCount("runtime"), "Step 2 of 5");
  assert.equal(stepCount("done"), "Step 5 of 5");
});

test("a step is found by its exact name and anything else is no step", () => {
  for (const step of steps) assert.equal(parseStep(step), step);
  for (const bad of [undefined, "", "Claude", "lane", "welcome ", "done/"]) assert.equal(parseStep(bad), null, String(bad));
});

test("back and next walk the order and stop at both ends", () => {
  assert.equal(previousOf("welcome"), null);
  assert.equal(nextOf("done"), null);
  for (const [i, step] of steps.entries()) {
    if (i > 0) assert.equal(previousOf(step), steps[i - 1]);
    if (i < steps.length - 1) assert.equal(nextOf(step), steps[i + 1]);
  }
});

test("the flow redirects only when the engine has loaded, no project and no goal exist and the owner has not ended it", () => {
  assert.equal(redirectsToSetup(facts()), true);
  assert.equal(redirectsToSetup(facts({ loaded: false })), false, "nothing is known before the first load");
  for (const state of ["finished", "skipped"] as FirstRunState[]) assert.equal(redirectsToSetup(facts({ state })), false, state);
  assert.equal(redirectsToSetup(facts(withProject)), false);
  assert.equal(redirectsToSetup(facts(withGoal)), false);
  assert.equal(redirectsToSetup(facts({ ...withProject, ...withGoal })), false);
});

test("the gate decides once, at the first full load, and only for a page that opened on the Floor", () => {
  const gate = setupGate("floor");
  assert.equal(gate.opens(facts({ loaded: false })), false, "not loaded yet: it keeps waiting and has not decided");
  assert.equal(gate.opens(facts()), true, "the first loaded answer redirects");
  assert.equal(gate.opens(facts()), false, "never a second time, so the owner is not trapped");

  const deepLink = setupGate("projects");
  assert.equal(deepLink.opens(facts()), false, "a deep link is left alone");
  assert.equal(deepLink.opens(facts()), false, "and the decision stays made");

  const ended = setupGate("floor");
  assert.equal(ended.opens(facts({ state: "skipped" })), false);
});

test("a page that opened inside the guide is never sent back into it, however the owner got to the Floor", () => {
  const reload = setupGate("welcome");
  reload.left();
  assert.equal(reload.opens(facts()), false, "reloaded on a step, then Skip setup before the first snapshot landed");
});

test("an owner who left the Floor before the first snapshot landed is not redirected when it lands", () => {
  const gate = setupGate("floor");
  gate.left();
  assert.equal(gate.opens(facts()), false);

  const stayed = setupGate("floor");
  assert.equal(stayed.opens(facts({ loaded: false })), false);
  assert.equal(stayed.opens(facts()), true, "waiting for the load is not leaving");
});

test("the Floor asks for a first project only once the board is known and holds none", () => {
  assert.equal(needsFirstProject(facts()), true);
  assert.equal(needsFirstProject(facts({ loaded: false })), false);
  assert.equal(needsFirstProject(facts(withProject)), false);
  assert.equal(needsFirstProject(facts({ state: "skipped" })), true, "a skipped setup still leaves the prompt on an empty Floor");
});

test("a new owner starts at the welcome, whatever the checks say", () => {
  assert.equal(entryStep(facts()), "welcome");
  assert.equal(entryStep(facts({ runtime: claude("missing") })), "welcome");
});

test("an ended setup that is opened again starts at the welcome, even when everything is done", () => {
  for (const state of ["finished", "skipped"] as FirstRunState[]) {
    assert.equal(entryStep(facts({ state, ...withProject, ...withGoal })), "welcome", state);
    assert.equal(entryStep(facts({ state })), "welcome", state);
  }
});

test("an open setup resumes at the first part the engine says is not done", () => {
  assert.equal(entryStep(facts({ ...withProject, runtime: claude("not_signed_in") })), "runtime");
  assert.equal(entryStep(facts({ ...withProject })), "host");
  assert.equal(entryStep(facts({ ...withGoal })), "project");
  assert.equal(entryStep(facts({ ...withGoal, runtime: claude("too_old") })), "runtime");
  assert.equal(entryStep(facts({ ...withProject, ...withGoal })), "done");
  assert.equal(entryStep(facts({ ...withProject, runtime: undefined })), "runtime", "a desk that has no check yet is not ready");
});

test("Continue waits for the check on the Claude step, and a newer minor release counts as a pass", () => {
  for (const state of ["missing", "too_old", "unknown_version", "not_signed_in"] as RuntimeState[]) {
    assert.equal(canContinue("runtime", facts({ runtime: claude(state) })), false, state);
    assert.equal(runtimeReady(facts({ runtime: claude(state) }), "claude"), false, state);
  }
  for (const state of ["ok", "ok_newer_minor"] as RuntimeState[]) {
    assert.equal(canContinue("runtime", facts({ runtime: claude(state) })), true, state);
    assert.equal(runtimeReady(facts({ runtime: claude(state) }), "claude"), true, state);
  }
  assert.equal(canContinue("runtime", facts({ runtime: undefined })), false);
});

test("a blocking state the page does not know still blocks Continue", () => {
  const unknown = { ...okClaude, state: "from_the_future" as RuntimeState, blocked: true };
  assert.equal(canContinue("runtime", facts({ runtime: unknown })), false);
});

test("Continue on the project and goal steps needs the project and the goal, and the others are always open", () => {
  assert.equal(canContinue("project", facts()), false);
  assert.equal(canContinue("project", facts(withProject)), true);
  assert.equal(canContinue("host", facts(withProject)), false);
  assert.equal(canContinue("host", facts(withGoal)), true);
  assert.equal(canContinue("welcome", facts({ runtime: claude("missing") })), true);
  assert.equal(canContinue("done", facts()), true);
});

test("the claude status is words, so it does not rest on a color", () => {
  assert.equal(runtimeStatus(facts(), "claude"), "Claude Code is ready.");
  assert.equal(runtimeStatus(facts({ runtime: claude("ok_newer_minor") }), "claude"), "Claude Code is ready.");
  assert.equal(runtimeStatus(facts({ runtime: claude("missing") }), "claude"), "Claude Code is not ready yet.");
  assert.equal(runtimeStatus(facts({ runtime: undefined }), "claude"), "Checking Claude Code.");
});

test("Start goal says why it is off and where to fix it: Claude Code first, then the project, then the engine, and nothing when it can start", () => {
  const blocked = facts({ runtime: claude("not_signed_in") });
  assert.deepEqual(startBlock(blocked, "Erlich", true), { text: "Erlich cannot plan until Claude Code, Codex or Antigravity works.", fix: "runtime" });
  assert.deepEqual(startBlock(facts(), "Erlich", true), { text: "Add a project first. A goal needs a repository or a folder to work on.", fix: "project" });
  assert.equal(startBlock(facts({ runtime: claude("missing") }), "Erlich", true).fix, "runtime", "Claude Code is named before the missing project");
  assert.deepEqual(startBlock(facts(withProject), "Erlich", false), { text: "This engine does not accept goals.", fix: null });
  assert.deepEqual(startBlock(facts(withProject), "Erlich", true), { text: "", fix: null });
});

test("the fix links name the step they lead to", () => {
  assert.equal(fixText.runtime, "Go to Connect an agent");
  assert.equal(fixText.project, "Go to Add a project");
  assert.equal(fixText.host, "Go to Meet the host");
});

test("the empty goal message names the host", () => {
  assert.equal(emptyGoalText("Erlich"), "Write the goal first, so Erlich has something to plan.");
});

test("the example goals are plain sentences that do not name a repository, a path or money", () => {
  assert.ok(exampleGoals.length >= 2 && exampleGoals.length <= 3);
  for (const example of exampleGoals) {
    assert.match(example, /^[A-Z].*\.$/);
    assert.doesNotMatch(example, /[/\\$]|\bUSD\b|\bdollar/i);
  }
  assert.equal(new Set(exampleGoals).size, exampleGoals.length);
});

test("the last step says you are set only when all three parts are done", () => {
  assert.equal(stepTitle("done", "Erlich", facts({ ...withProject, ...withGoal })), "You are set");
  assert.equal(allDone(facts({ ...withProject, ...withGoal })), true);
  for (const part of [facts({ ...withGoal, runtime: claude("missing"), ...withProject }), facts(withProject), facts(withGoal), facts()]) {
    assert.equal(allDone(part), false);
    assert.equal(stepTitle("done", "Erlich", part), "Setup is not finished");
  }
});

test("every step has its own title and the host's name is the one in the roster", () => {
  const f = facts();
  assert.equal(stepTitle("welcome", "Erlich", f), "Welcome to Silly-Cone Valley");
  assert.equal(stepTitle("runtime", "Erlich", f), "Connect an agent");
  assert.equal(stepTitle("project", "Erlich", f), "Add a project");
  assert.equal(stepTitle("host", "Erlich", f), "Meet Erlich");
  assert.equal(stepTitle("host", "Someone Else", f), "Meet Someone Else");
  const titles = (steps as readonly Step[]).map((step) => stepTitle(step, "Erlich", f));
  assert.equal(new Set(titles).size, titles.length, "one title per step");
});

test("the summary names each part, whether it is done, and where to fix what is not", () => {
  const all = summaryOf(facts({ ...withProject, ...withGoal }));
  assert.deepEqual(all.map((line) => [line.label, line.done, line.fix]), [["Agent", true, null], ["Project", true, null], ["First goal", true, null]]);
  assert.equal(all[1].text, "Demo, branch main.");
  assert.equal(all[2].text, "Started: Add a readme", "only the first line of the goal");
  const folder = summaryOf(facts({ projects: [projectAt("p", "Notes", { ...rootAt("/n", ""), kind: "folder" })] }));
  assert.equal(folder[1].text, "Notes, a folder changed in place.");

  const none = summaryOf(facts({ runtime: claude("missing") }));
  assert.deepEqual(none.map((line) => [line.done, line.fix]), [[false, "runtime"], [false, "project"], [false, "host"]]);
  assert.deepEqual(none.map((line) => line.text), ["Not ready.", "None yet.", "Not started."]);
});

test("the first goal is the first one the engine lists, not the newest", () => {
  const two = facts({ goals: [goal("g1", { brief: "The first goal" }), goal("g2", { brief: "A newer goal" })] });
  assert.equal(firstGoal(two)?.id, "g1");
  assert.equal(summaryOf(two)[2].text, "Started: The first goal");
  assert.equal(firstGoal(facts()), undefined);
});

test("the login sentence is left out while the check says not signed in, because the banner says it", () => {
  assert.equal(showsLoginNote(facts()), true);
  assert.equal(showsLoginNote(facts({ runtime: claude("missing") })), true);
  assert.equal(showsLoginNote(facts({ runtime: claude("not_signed_in") })), false);
  assert.equal(showsLoginNote(facts({ runtime: undefined })), true);
});

test("hostile text in a project name or a goal stays text in the summary", () => {
  const hostile = projectAt("p", "<img src=x onerror=alert(1)>", rootAt("/r", "</b>"));
  const lines = summaryOf(facts({ projects: [hostile], goals: [goal("g", { brief: "<script>boom()</script>" })] }));
  assert.equal(lines[1].text, "<img src=x onerror=alert(1)>, branch </b>.");
  assert.equal(lines[2].text, "Started: <script>boom()</script>");
});

test("the words a person reads avoid the product's internal terms and money", () => {
  const words: string[] = [
    stepCount("host"), ...exampleGoals, emptyGoalText("Erlich"), startBlock(facts(), "Erlich", true).text, startBlock(facts({ runtime: claude("missing") }), "Erlich", true).text,
    ...summaryOf(facts()).map((line) => line.text), ...Object.values(fixText), ...(steps as readonly Step[]).map((step) => stepTitle(step, "Erlich", facts())),
  ];
  for (const text of words) assert.doesNotMatch(text, /\blane\b|\$|\bdollars?\b|\bcost\b/i, text);
});

test("the two sentences about hiring name the host, say who hires and stay free of money and internal terms", () => {
  for (const text of [teamStartsSmallText("Erlich"), teamHiringDoneText("Erlich")]) {
    assert.doesNotMatch(text, /\blane\b|\$|\bdollars?\b|\bcost/i, text);
    assert.match(text, /Erlich/);
  }
  assert.match(teamStartsSmallText("Gavin"), /^The team starts small: just you and Gavin\./);
  assert.match(teamHiringDoneText("Erlich"), /Approve and hire/);
});

test("Codex alone is enough to connect an agent: the step passes, the goal can start and the summary says which one is ready", () => {
  const codex: RuntimeCheck = { ...okClaude, kind: "codex", state: "ok", blocked: false, found: "0.177.3" };
  const onlyCodex = facts({ runtime: claude("missing"), codex, ...withProject, ...withGoal });

  assert.equal(runtimeReady(onlyCodex, "claude"), false);
  assert.equal(canContinue("runtime", onlyCodex), true);
  assert.equal(allDone(onlyCodex), true);
  assert.equal(entryStep(facts({ runtime: claude("missing"), codex, ...withProject })), "host");
  assert.equal(startBlock(onlyCodex, "Erlich", true).text, "");
  assert.equal(summaryOf(onlyCodex)[0].text, "Codex is ready.");
  assert.equal(runtimeStatus(onlyCodex, "codex"), "Codex is ready.");
});

test("with neither agent ready the step waits, and a codex that is not set up is said to be optional", () => {
  const gone: RuntimeCheck = { ...okClaude, kind: "codex", state: "missing", blocked: true };
  const neither = facts({ runtime: claude("missing"), codex: gone });

  assert.equal(canContinue("runtime", neither), false);
  assert.equal(startBlock(neither, "Erlich", true).fix, "runtime");
  assert.equal(runtimeStatus(neither, "codex"), "Codex is not set up. It is optional.");
  assert.equal(runtimeStatus(facts({ codex: undefined }), "codex"), "Checking Codex.");
});

test("the shortcut offers each ready agent only while the first one is not ready", () => {
  assert.deepEqual(useForEveryone(facts({ runtime: claude("missing"), codex: okClaude })), ["codex"]);
  assert.deepEqual(useForEveryone(facts({ runtime: claude("missing"), codex: claude("missing") })), []);
  assert.deepEqual(useForEveryone(facts({ codex: okClaude })), [], "Claude works, so nobody needs moving");
  assert.deepEqual(useForEveryone(facts({ runtime: undefined, codex: okClaude })), ["codex"]);
});
