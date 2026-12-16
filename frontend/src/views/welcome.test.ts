import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Board, RuntimeCheck, RuntimeState, FirstRunState, Goal, Project } from "../api.ts";
import { runtimeNotice, plainText } from "../runtimemodel.ts";
import { exampleGoals, type Step } from "../firstrunmodel.ts";
import { Store } from "../store.ts";
import { deskOf, goal, noLane, okClaude, projectAt, rootAt, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { withCanvases } from "../testing/canvas.ts";
import { testStage } from "../testing/stageenv.ts";
import { mountFloor } from "./floor.ts";
import { mountWelcome } from "./welcome.ts";

const page = installPage();
const { fake, region } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

const demo: Project = projectAt("p1", "Demo", rootAt("/Users/me/demo", "main", "demo"));
const claude = (state: RuntimeState, extra: Partial<RuntimeCheck> = {}): RuntimeCheck => ({
  ...okClaude, state, blocked: !["ok", "ok_newer_minor"].includes(state), found: "2.1.332", ...extra,
});
const board = (projects: Project[]): Board => ({ as_of_seq: 1, projects, tasks: [] });

type World = { check?: RuntimeCheck; projects?: Project[]; goals?: Goal[]; state?: FirstRunState };

function storeOf({ check = okClaude, projects = [], goals = [], state = "open" }: World = {}): Store {
  const store = new Store();
  store.setPersonas(roster);
  store.setCapabilities(["project.add", "goal.submit", "runtime.check", "firstrun.close"]);
  store.load(deskOf([], noLane, check, state), null, { board: board(projects), usage: {} as never, goals });
  return store;
}

type Answers = { commands?: (type: string, payload: Record<string, unknown>) => { status: number; body: unknown }; board?: Board; goals?: Goal[]; desk?: unknown };

function answer(answers: Answers = {}) {
  page.reset({
    "/api/v1/commands": () => {
      const sent = JSON.parse(page.calls.at(-1)!.body) as { type: string; payload: Record<string, unknown> };
      return answers.commands?.(sent.type, sent.payload) ?? { status: 200, body: { accepted: true, result: {} } };
    },
    "/api/v1/snapshot/board": () => ({ status: 200, body: answers.board ?? board([]) }),
    "/api/v1/snapshot/goals": () => ({ status: 200, body: { as_of_seq: 2, goals: answers.goals ?? [] } }),
    "/api/v1/snapshot/desk": () => ({ status: 200, body: answers.desk ?? deskOf([]) }),
  });
  (globalThis as { window: { location: { hash: string } } }).window.location.hash = "";
}

const hashNow = () => (globalThis as { window: { location: { hash: string } } }).window.location.hash;
const replacedNow = () => (globalThis as unknown as { window: { location: { replaced: string[] } } }).window.location.replaced;

function open(store: Store, step: Step | null) {
  const host = new TestElement("section", fake);
  const stop = mountWelcome(host as unknown as HTMLElement, store, step);
  return { host, stop };
}

const button = (host: TestElement, label: string) => host.find("button").find((node) => node.textContent === label);
const visible = (node: TestElement | undefined) => node !== undefined && node.hidden === false;
const formInputs = (host: TestElement) => {
  const inputs = host.find("input");
  const ending = (suffix: string) => inputs.find((node) => node.id.endsWith(suffix))!;
  return { name: ending("project-name"), repository: ending("-repository"), branch: ending("-branch") };
};
const commandTypes = () => page.commands().map((call) => (JSON.parse(call.body) as { type: string }).type);
const lastCommand = () => JSON.parse(page.commands().at(-1)!.body) as { type: string; payload: Record<string, unknown> };
const heading = (host: TestElement) => host.find("h1");

test("each step has exactly one heading, written in words, and a step count in text", () => {
  answer();
  const titles = new Map<Step, string>([["welcome", "Welcome to Silly-Cone Valley"], ["runtime", "Connect an agent"], ["project", "Add a project"], ["host", "Meet Erlich"]]);
  for (const [step, title] of titles) {
    const { host, stop } = open(storeOf(), step);
    assert.equal(heading(host).length, 1, step);
    assert.equal(heading(host)[0].textContent, title);
    assert.equal(heading(host)[0].getAttribute("tabindex"), "-1", "main.ts focuses it on every step change");
    assert.match(host.textContent, new RegExp(`Step ${["welcome", "runtime", "project", "host", "done"].indexOf(step) + 1} of 5`));
    stop();
  }
});

test("the welcome says what the product is and what setup does, and nothing about money or lanes", () => {
  answer();
  const { host, stop } = open(storeOf(), "welcome");

  assert.match(host.textContent, /team of AI personas that work on your repositories and folders while you watch from a floor plan/);
  assert.match(host.textContent, /check that Claude Code, Codex or Antigravity works, add a project, and give Erlich a first goal/);
  assert.match(host.textContent, /Setup guide/);
  assert.doesNotMatch(host.textContent, /\blane\b|\$|\bAPI key\b/i);
  assert.equal(visible(button(host, "Back")), false, "nothing is before the first step");
  assert.equal(visible(button(host, "Skip setup")), true);
  assert.equal(button(host, "Continue")?.disabled, false);
  stop();
});

test("Continue and Back walk the steps through the address", () => {
  answer();
  const { host, stop } = open(storeOf(), "welcome");
  button(host, "Continue")!.fire("click");
  assert.equal(hashNow(), "#/welcome/runtime");
  stop();

  const second = open(storeOf(), "runtime");
  button(second.host, "Back")!.fire("click");
  assert.equal(hashNow(), "#/welcome/welcome");
  second.stop();
});

test("every state that blocks shows the exact fix the check already says, in a form a screen reader can read, and holds Continue back", () => {
  answer();
  for (const check of [claude("missing", { found: "" }), claude("too_old", { found: "2.1.331" }), claude("unknown_version", { found: "", printed: "?" }), claude("unknown_version", { found: "" }), claude("not_signed_in")]) {
    const { host, stop } = open(storeOf({ check }), "runtime");
    const notice = runtimeNotice(check)!;

    assert.ok(host.textContent.includes(plainText(notice.fix)), `${check.state} says: ${notice.fix}`);
    assert.ok(host.textContent.includes(notice.title));
    assert.ok(host.textContent.includes("Claude Code is not ready yet."));
    assert.equal(button(host, "Continue")!.disabled, true, check.state);
    assert.equal(visible(button(host, "Skip setup")), true, "the owner can always leave");
    assert.ok(button(host, "Check again"));
    assert.equal(visible(button(host, "Skip this step")), false, "the check cannot be skipped one step at a time");
    stop();
  }
});

test("a passing check says Claude Code is ready, names the program in use and opens Continue", () => {
  answer();
  const { host, stop } = open(storeOf({ check: claude("ok", { path: "/opt/homebrew/bin/claude" }) }), "runtime");

  assert.ok(host.textContent.includes("Claude Code is ready."));
  assert.ok(host.textContent.includes("Using Claude Code 2.1.332 at /opt/homebrew/bin/claude."));
  assert.equal(button(host, "Continue")!.disabled, false);
  assert.equal(host.find("button").filter((node) => node.textContent === "Check again").length, 0, "a passing check has nothing to check again");
  stop();
});

test("a newer minor release passes with its note", () => {
  answer();
  const { host, stop } = open(storeOf({ check: claude("ok_newer_minor", { found: "2.2.0" }) }), "runtime");

  assert.equal(button(host, "Continue")!.disabled, false);
  assert.ok(host.textContent.includes("Claude Code 2.2.0 is newer than the version this app was tested on"));
  stop();
});

test("the Claude step says what the app does with your login, and offers no other way to sign in", () => {
  answer();
  const { host, stop } = open(storeOf(), "runtime");

  assert.match(host.textContent, /uses the Claude Code, Codex or Antigravity you have installed and signed in to\. One of them is enough\. It never handles your login\./);
  assert.doesNotMatch(host.textContent, /only way to sign in/);
  assert.doesNotMatch(host.textContent, /API key|\blane\b|\$|cloud provider/i);
  assert.equal(host.find("input").length, 0, "no field takes a key");
  stop();
});

test("the login sentence is said once: the step leaves it out while the banner below says the app never sees the login", () => {
  answer();
  const signedIn = open(storeOf(), "runtime");
  assert.equal(signedIn.host.textContent.split("login").length - 1, 1);
  signedIn.stop();

  const signedOut = open(storeOf({ check: claude("not_signed_in") }), "runtime");
  assert.equal(signedOut.host.textContent.split("never sees your login").length - 1, 1, "the banner's");
  assert.equal(signedOut.host.textContent.includes("never handles your login"), false, "the step's own is left out");
  signedOut.stop();
});

const liveNodes = (host: TestElement) =>
  host.find("p").concat(host.find("div"), host.find("span")).filter((node) => ["status", "alert"].includes(node.getAttribute("role") ?? "") || node.getAttribute("aria-live") !== null);

function said(): string[] {
  const written: string[] = [];
  Object.defineProperty(region, "textContent", {
    configurable: true,
    get: () => written.at(-1) ?? "",
    set: (value: string) => void (value !== "" && written.push(value)),
  });
  return written;
}

test("a Check again result is announced once: the step's own markup has no live region that says it again", async () => {
  for (const [result, text] of [[okClaude, "Claude Code passed the check. Runs can start."], [claude("not_signed_in"), "Claude Code still cannot be used."]] as const) {
    answer({ commands: () => ({ status: 200, body: { accepted: true, result } }), desk: deskOf([], noLane, okClaude, "open") });
    const heard = said();
    const { host, stop } = open(storeOf({ check: claude("not_signed_in") }), "runtime");
    assert.deepEqual(liveNodes(host).filter((node) => node.hidden === false && node.getAttribute("hidden") === null && node.textContent !== ""), [], "nothing is live before");

    button(host, "Check again")!.fire("click");
    await page.settle();

    assert.deepEqual(heard, [text]);
    assert.deepEqual(liveNodes(host).filter((node) => node.getAttribute("hidden") === null && node.textContent !== ""), [], "and nothing in the step is live after");
    assert.equal(host.find("p").filter((node) => node.className === "step-status")[0].getAttribute("role"), null);
    stop();
    delete (region as { textContent?: unknown }).textContent;
  }
});

test("Check again asks the engine, announces the answer, opens Continue and hands focus to it", async () => {
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: okClaude } }), desk: deskOf([], noLane, okClaude, "open") });
  const store = storeOf({ check: claude("not_signed_in") });
  const { host, stop } = open(store, "runtime");
  const next = button(host, "Continue")!;
  assert.equal(next.disabled, true);

  button(host, "Check again")!.fire("click");
  await page.settle();

  assert.deepEqual(commandTypes(), ["runtime.check"]);
  assert.equal(next.disabled, false);
  assert.equal(region.textContent, "Claude Code passed the check. Runs can start.");
  assert.equal(fake.activeElement, next);
  assert.ok(host.textContent.includes("Claude Code is ready."));
  stop();
});

test("a check that still fails says so and keeps Continue off", async () => {
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: claude("not_signed_in") } }) });
  const { host, stop } = open(storeOf({ check: claude("not_signed_in") }), "runtime");

  button(host, "Check again")!.fire("click");
  await page.settle();

  assert.equal(region.textContent, "Claude Code still cannot be used.");
  assert.equal(button(host, "Continue")!.disabled, true);
  stop();
});

test("the project step shows the form with the engine's own wording, and its Continue waits for a project", () => {
  answer();
  const { host, stop } = open(storeOf(), "project");

  assert.deepEqual(host.find("label").map((node) => node.textContent), ["Git repository", "Folder", "Repository folder", "Branch tasks start from", "Name in the project", "Project name"]);
  assert.match(host.textContent, /its own git worktree under \.scv\/worktrees/);
  assert.equal(button(host, "Continue")!.disabled, true);
  assert.equal(visible(button(host, "Skip this step")), true, "skipping is allowed");
  stop();
});

test("adding a project sends the form, shows its name and branch and moves focus to Continue", async () => {
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: demo } }), board: board([demo]) });
  const store = storeOf();
  const { host, stop } = open(store, "project");
  const { name, repository, branch } = formInputs(host);
  name.value = " Demo ";
  repository.value = "/Users/me/demo";
  branch.value = "main";
  button(host, "Add project")!.focus();

  host.find("form")[0].fire("submit");
  await page.settle();

  assert.deepEqual(lastCommand(), { type: "project.add", payload: { name: "Demo", repository: "/Users/me/demo", base_branch: "main" } });
  assert.equal(region.textContent, "Added Demo.");
  assert.equal(host.find("form")[0].hidden, true);
  const facts = host.find("dd").map((node) => node.textContent);
  assert.deepEqual(facts, ["Demo", "main", "/Users/me/demo"]);
  const next = button(host, "Continue")!;
  assert.equal(next.disabled, false);
  assert.equal(fake.activeElement, next);
  assert.equal(visible(button(host, "Skip this step")), false);
  stop();
});

test("a project the engine refuses shows its message and keeps what was typed", async () => {
  answer({ commands: () => ({ status: 400, body: { error: { code: "invalid", message: "invalid: repository: is not a git repository" } } }) });
  const { host, stop } = open(storeOf(), "project");
  const { name, repository, branch } = formInputs(host);
  name.value = "Demo";
  repository.value = "/nope";
  branch.value = "main";

  host.find("form")[0].fire("submit");
  await page.settle();

  const alert = host.find("p").find((node) => node.getAttribute("role") === "alert" && node.textContent !== "");
  assert.equal(alert?.textContent, "repository: is not a git repository");
  assert.equal(repository.value, "/nope");
  assert.equal(button(host, "Continue")!.disabled, true);
  stop();
});

test("a repository the engine refuses shows the engine's plain sentence beside the form", async () => {
  const sentences = [
    "/Users/me/demo is not the top folder of a git repository. Choose the folder that holds .git.",
    "The branch main does not exist in /Users/me/demo. Choose a branch it has.",
  ];
  for (const sentence of sentences) {
    answer({ commands: () => ({ status: 400, body: { error: { code: "invalid", message: `invalid: ${sentence}` } } }) });
    const { host, stop } = open(storeOf(), "project");
    host.find("input").forEach((node) => (node.value = "x"));

    host.find("form")[0].fire("submit");
    await page.settle();

    const alerts = host.find("p").filter((node) => node.getAttribute("role") === "alert" && node.textContent !== "");
    assert.deepEqual(alerts.map((node) => node.textContent), [sentence]);
    assert.equal(button(host, "Continue")!.disabled, true);
    stop();
  }
});

test("while a project is being added the button is only aria-disabled, so a browser never drops its focus, and a second send is ignored", async () => {
  let release: () => void = () => {};
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: demo } }), board: board([demo]) });
  page.gate = new Promise<void>((resolve) => (release = resolve));
  const { host, stop } = open(storeOf(), "project");
  host.find("input").forEach((node) => (node.value = "x"));
  const add = button(host, "Add project")!;
  add.focus();

  host.find("form")[0].fire("submit");
  host.find("form")[0].fire("submit");
  assert.equal(add.getAttribute("aria-disabled"), "true");
  assert.equal(add.disabled, false);
  assert.equal(fake.activeElement, add);
  release();
  await page.settle();

  assert.deepEqual(commandTypes(), ["project.add"]);
  assert.equal(add.getAttribute("aria-disabled"), null);
  stop();
});

test("the project form stays off for a viewer who cannot add projects", () => {
  answer();
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([], noLane, okClaude, "open"), null, { board: board([]), usage: {} as never, goals: [] });
  const { host, stop } = open(store, "project");

  assert.equal(button(host, "Add project")!.disabled, true);
  stop();
});

test("after a refusal the button points at the message, a new attempt clears it, and the focus never left the button", async () => {
  answer({ commands: () => ({ status: 400, body: { error: { code: "invalid", message: "invalid: nope" } } }) });
  const { host, stop } = open(storeOf(), "project");
  host.find("input").forEach((node) => (node.value = "x"));
  const add = button(host, "Add project")!;
  add.focus();

  host.find("form")[0].fire("submit");
  await page.settle();

  const message = host.find("p").find((node) => node.getAttribute("role") === "alert" && node.textContent === "nope")!;
  assert.equal(add.getAttribute("aria-describedby"), message.id);
  assert.equal(fake.activeElement, add);
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: demo } }), board: board([demo]) });
  host.find("form")[0].fire("submit");
  await page.settle();
  assert.equal(add.getAttribute("aria-describedby"), null);
  stop();
});

test("a repository that is already a project says so in the product's words", async () => {
  answer({ commands: () => ({ status: 409, body: { error: { code: "conflict", message: "conflict: project exists" } } }) });
  const { host, stop } = open(storeOf(), "project");
  host.find("input").forEach((node) => (node.value = "x"));

  host.find("form")[0].fire("submit");
  await page.settle();

  assert.ok(host.textContent.includes("This repository and branch are already a project."));
  stop();
});

test("a project added somewhere else satisfies the step as soon as the store hears of it", () => {
  answer();
  const store = storeOf();
  const { host, stop } = open(store, "project");
  assert.equal(button(host, "Continue")!.disabled, true);

  store.load(deskOf([], noLane, okClaude, "open"), null, { board: board([demo]), usage: {} as never, goals: [] });

  assert.equal(button(host, "Continue")!.disabled, false);
  assert.equal(host.find("form")[0].hidden, true);
  assert.deepEqual(host.find("dd").map((node) => node.textContent), ["Demo", "main", "/Users/me/demo"]);
  stop();
});

test("while Continue waits, the step bar says what opens it, and the line goes once it opens", () => {
  answer();
  const store = storeOf({ projects: [demo] });
  const { host, stop } = open(store, "host");
  const wait = () => host.find("span").find((node) => node.className.includes("step-wait"));

  assert.equal(button(host, "Continue")!.disabled, true);
  assert.equal(visible(wait()), true);
  assert.equal(wait()!.textContent, "Continue opens once your first goal starts.");

  store.load(deskOf([], noLane, okClaude, "open"), null, { board: board([demo]), usage: {} as never, goals: [goal("g1")] });

  assert.equal(button(host, "Continue")!.disabled, false);
  assert.equal(visible(wait()), false);
  stop();
});

test("the welcome heading keeps the product's name on one line and still reads as one sentence", () => {
  answer();
  const { host, stop } = open(storeOf(), "welcome");
  const title = host.find("h1")[0];

  assert.equal(title.textContent, "Welcome to Silly-Cone Valley");
  assert.equal(title.find("span").find((node) => node.className === "nowrap")?.textContent, "Silly-Cone Valley");
  stop();
});

test("hostile text in a project name stays text and builds no element", () => {
  answer();
  const hostile = projectAt("p1", "<img src=x onerror=alert(1)>", rootAt("/r/<script>x</script>", "<b>main</b>", "demo"));
  const { host, stop } = open(storeOf({ projects: [hostile] }), "project");

  assert.deepEqual(host.find("dd").map((node) => node.textContent), ["<img src=x onerror=alert(1)>", "<b>main</b>", "/r/<script>x</script>"]);
  assert.equal(host.find("img").length, 0);
  assert.equal(host.find("script").length, 0);
  assert.equal(host.find("b").length, 0);
  stop();
});

test("the host step shows the host's bust, one sentence on the host's job, and examples that are not about your repository", () => {
  answer();
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");

  assert.ok(host.find("span").some((node) => node.className.split(" ").includes("bust")), "the voxel bust, from bust.ts");
  assert.match(host.textContent, /Erlich is the host\. Tell Erlich what you want done, and Erlich proposes a plan of tasks for you to approve\./);
  const examples = host.find("ul").find((node) => node.getAttribute("aria-label") === "Example goals")!.find("button").map((node) => node.textContent);
  assert.deepEqual(examples, exampleGoals);
  stop();
});

test("an example fills the box and puts the cursor there", () => {
  answer();
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");
  const text = host.byId("first-goal")!;

  button(host, exampleGoals[1])!.fire("click");

  assert.equal(text.value, exampleGoals[1]);
  assert.equal(fake.activeElement, text);
  stop();
});

test("Start goal is off with the reason beside it while Claude Code is blocked, and the reason names the fix", () => {
  answer();
  const { host, stop } = open(storeOf({ check: claude("not_signed_in"), projects: [demo] }), "host");

  assert.equal(button(host, "Start goal")!.disabled, true);
  assert.equal(host.byId("first-goal-reason")!.textContent, "Erlich cannot plan until Claude Code, Codex or Antigravity works. Go to Connect an agent");
  assert.deepEqual(host.byId("first-goal-reason")!.find("a").map((link) => [link.textContent, link.getAttribute("href")]), [["Go to Connect an agent", "#/welcome/runtime"]], "a link to the step that fixes it, not to the Floor");
  assert.equal(button(host, "Start goal")!.getAttribute("aria-describedby"), "first-goal-reason");
  stop();
});

test("Start goal is off with the reason beside it while there is no project", () => {
  answer();
  const { host, stop } = open(storeOf(), "host");

  assert.equal(button(host, "Start goal")!.disabled, true);
  assert.equal(host.byId("first-goal-reason")!.textContent, "Add a project first. A goal needs a repository or a folder to work on. Go to Add a project");
  assert.deepEqual(host.byId("first-goal-reason")!.find("a").map((link) => link.getAttribute("href")), ["#/welcome/project"]);
  assert.equal(visible(button(host, "Skip this step")), true);
  stop();
});

test("with a project and a passing check Start goal is on and says nothing against itself", () => {
  answer();
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");

  assert.equal(button(host, "Start goal")!.disabled, false);
  assert.equal(host.byId("first-goal-reason")!.textContent, "");
  assert.equal(host.byId("first-goal-reason")!.find("a").length, 0);
  stop();
});

test("an empty goal says what to write and sends nothing", async () => {
  answer();
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");
  host.byId("first-goal-project")!.value = "p1";
  host.byId("first-goal")!.value = "   ";

  host.find("form")[0].fire("submit");
  await page.settle();

  assert.deepEqual(commandTypes(), []);
  const alert = host.byId("first-goal-error")!;
  assert.equal(alert.textContent, "Write the goal first, so Erlich has something to plan.");
  assert.equal(host.byId("first-goal")!.getAttribute("aria-invalid"), "true");
  stop();
});

test("Start goal sends the goal to the host, shows that it started and moves focus to Continue", async () => {
  const started = goal("g1", { brief: "Add a README section.\nMore detail.", state: "planning" });
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: started } }), goals: [started] });
  const store = storeOf({ projects: [demo] });
  const { host, stop } = open(store, "host");
  host.byId("first-goal-project")!.value = "p1";
  host.byId("first-goal")!.value = " Add a README section.\nMore detail. ";

  host.find("form")[0].fire("submit");
  await page.settle();

  assert.deepEqual(lastCommand(), { type: "goal.submit", payload: { project_id: "p1", brief: "Add a README section.\nMore detail." } });
  assert.equal(region.textContent, "Goal started. Erlich is planning it.");
  assert.ok(host.textContent.includes("Goal started: Add a README section."));
  assert.equal(host.find("form")[0].hidden, true);
  const next = button(host, "Continue")!;
  assert.equal(next.disabled, false);
  assert.equal(fake.activeElement, next);
  const links = host.find("a").map((node) => node.getAttribute("href"));
  assert.ok(links.includes("#/goals/g1"));
  assert.ok(links.some((href) => href?.startsWith("#/team/")), "the plan card is in the host's conversation");
  stop();
});

test("Enter starts the goal from the box, and Shift with Enter adds a line instead", async () => {
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: goal("g1") } }), goals: [goal("g1")] });
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");
  const text = host.byId("first-goal")!;
  host.byId("first-goal-project")!.value = "p1";
  text.value = "Do the thing";

  text.fire("keydown", { key: "Enter", shiftKey: true });
  await page.settle();
  assert.deepEqual(commandTypes(), []);

  text.fire("keydown", { key: "Enter" });
  await page.settle();
  assert.deepEqual(commandTypes(), ["goal.submit"]);
  stop();
});

test("a goal the engine refuses shows why and keeps the text", async () => {
  answer({ commands: () => ({ status: 409, body: { error: { code: "runtime_unusable", message: "Claude Code cannot be used" } } }) });
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");
  host.byId("first-goal-project")!.value = "p1";
  host.byId("first-goal")!.value = "Do the thing";

  host.find("form")[0].fire("submit");
  await page.settle();

  assert.notEqual(host.byId("first-goal-error")!.textContent, "");
  assert.equal(host.byId("first-goal")!.value, "Do the thing");
  assert.equal(host.find("form")[0].hidden, false);
  assert.equal(button(host, "Continue")!.disabled, true);
  stop();
});

test("a goal that already exists satisfies the step and its progress follows the engine", () => {
  answer();
  const store = storeOf({ projects: [demo], goals: [goal("g1", { brief: "Earlier goal", state: "planning" })] });
  const { host, stop } = open(store, "host");
  assert.ok(host.textContent.includes("Goal started: Earlier goal"));
  assert.equal(button(host, "Continue")!.disabled, false);
  assert.ok(host.textContent.includes("Erlich is planning"));

  store.load(deskOf([], noLane, okClaude, "open"), null, { board: board([demo]), usage: {} as never, goals: [goal("g1", { brief: "Earlier goal", state: "proposed" })] });

  assert.ok(host.textContent.includes("Plan ready"), "the state label of a proposed plan");
  stop();
});

test("the last step lists each part with a word for its state, and says you are set only when all are done", () => {
  answer();
  const full = open(storeOf({ projects: [demo], goals: [goal("g1", { brief: "Ship it" })] }), "done");
  assert.equal(heading(full.host)[0].textContent, "You are set");
  const summary = (host: TestElement) => host.find("ul").find((node) => node.className === "setup-summary")!.find("li");
  assert.deepEqual(summary(full.host).map((node) => node.textContent), [
    "Agent: Done Claude Code is ready.", "Project: Done Demo, branch main.", "First goal: Done Started: Ship it",
  ]);
  assert.equal(button(full.host, "Go to the Floor")!.disabled, false);
  assert.equal(visible(button(full.host, "Skip setup")), false);
  assert.match(full.host.textContent, /Open this guide again any time from Setup guide in the menu\./);
  full.stop();

  const part = open(storeOf({ check: claude("missing") }), "done");
  assert.equal(heading(part.host)[0].textContent, "Setup is not finished");
  assert.match(summary(part.host)[0].textContent, /Not done/);
  part.stop();
});

test("Go to the Floor records a finished setup when everything is done and a skipped one when it is not", async () => {
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: { state: "finished" } } }) });
  const store = storeOf({ projects: [demo], goals: [goal("g1")] });
  const { host, stop } = open(store, "done");

  button(host, "Go to the Floor")!.fire("click");
  await page.settle();

  assert.deepEqual(lastCommand(), { type: "firstrun.close", payload: { how: "finished" } });
  assert.equal(store.desk?.first_run.state, "finished");
  assert.equal(hashNow(), "#/floor");
  stop();

  answer();
  const partial = open(storeOf({ projects: [demo] }), "done");
  button(partial.host, "Go to the Floor")!.fire("click");
  await page.settle();
  assert.deepEqual(lastCommand(), { type: "firstrun.close", payload: { how: "skipped" } });
  partial.stop();
});

test("a setup that has ended is not recorded again when it is reopened and left", async () => {
  answer();
  const { host, stop } = open(storeOf({ state: "skipped", projects: [demo], goals: [goal("g1")] }), "done");

  button(host, "Go to the Floor")!.fire("click");
  await page.settle();

  assert.deepEqual(commandTypes(), []);
  assert.equal(hashNow(), "#/floor");
  stop();
});

test("Skip setup records a skip, says that setup is closed and how to open it again, and goes to the Floor from every step", async () => {
  for (const step of ["welcome", "runtime", "project", "host"] as Step[]) {
    answer({ commands: () => ({ status: 200, body: { accepted: true, result: { state: "skipped" } } }) });
    const store = storeOf({ check: claude("missing") });
    const { host, stop } = open(store, step);

    button(host, "Skip setup")!.fire("click");
    await page.settle();

    assert.deepEqual(lastCommand(), { type: "firstrun.close", payload: { how: "skipped" } }, step);
    assert.equal(store.desk?.first_run.state, "skipped", step);
    assert.equal(hashNow(), "#/floor", step);
    assert.equal(region.textContent, "Setup closed. Open it again from Setup guide.", step);
    stop();
  }
});

test("Skip setup on a setup that has already ended only leaves", async () => {
  answer();
  const { host, stop } = open(storeOf({ state: "finished" }), "welcome");

  button(host, "Skip setup")!.fire("click");
  await page.settle();

  assert.deepEqual(commandTypes(), []);
  assert.equal(hashNow(), "#/floor");
  stop();
});

test("when the engine cannot record the skip the owner stays, sees why, and can try again", async () => {
  answer({ commands: () => ({ status: 500, body: { error: { code: "internal", message: "The disk is full." } } }) });
  const { host, stop } = open(storeOf(), "welcome");

  button(host, "Skip setup")!.fire("click");
  await page.settle();

  assert.equal(hashNow(), "");
  const alert = host.find("p").find((node) => node.getAttribute("role") === "alert");
  assert.equal(alert?.textContent, "The disk is full.");
  assert.equal(button(host, "Skip setup")!.disabled, false);
  stop();
});

test("the bare address shows the step the engine's facts point at, in place: the address and the history are not touched", () => {
  const cases: [World, Step, string][] = [
    [{}, "welcome", "Welcome to Silly-Cone Valley"],
    [{ check: claude("missing") }, "welcome", "Welcome to Silly-Cone Valley"],
    [{ projects: [demo], check: claude("not_signed_in") }, "runtime", "Connect an agent"],
    [{ projects: [demo] }, "host", "Meet Erlich"],
    [{ goals: [goal("g1")] }, "project", "Add a project"],
    [{ projects: [demo], goals: [goal("g1")] }, "done", "You are set"],
    [{ state: "skipped", projects: [demo], goals: [goal("g1")] }, "welcome", "Welcome to Silly-Cone Valley"],
  ];
  for (const [world, want, titleOf] of cases) {
    answer();
    const { host, stop } = open(storeOf(world), null);

    assert.equal(heading(host).length, 1, JSON.stringify(world));
    assert.equal(heading(host)[0].textContent, titleOf, want);
    assert.match(host.textContent, new RegExp(`Step ${["welcome", "runtime", "project", "host", "done"].indexOf(want) + 1} of 5`));
    assert.equal(hashNow(), "", "the address stays the bare one, so Setup guide never leaves two entries that look the same");
    assert.deepEqual(replacedNow(), []);
    stop();
  }
});

test("the bare address shows the welcome with its heading and title while it waits, and switches in place when the facts say another step", () => {
  answer();
  const store = new Store();
  store.setPersonas(roster);
  const { host, stop } = open(store, null);
  assert.equal(heading(host).length, 1, "the page has its heading while it waits");
  assert.equal(heading(host)[0].textContent, "Welcome to Silly-Cone Valley");
  assert.equal((fake as unknown as { title: string }).title, "Welcome to Silly-Cone Valley · Silly-Cone Valley");

  store.load(deskOf([], noLane, okClaude, "open"), null, { board: board([demo]), usage: {} as never, goals: [] });

  assert.equal(heading(host).length, 1, "one heading after the switch, not two");
  assert.equal(heading(host)[0].textContent, "Meet Erlich");
  assert.equal(fake.activeElement, heading(host)[0], "the new heading takes the focus, as on every step change");
  assert.equal((fake as unknown as { title: string }).title, "Meet Erlich · Silly-Cone Valley");
  assert.equal(hashNow(), "");
  assert.deepEqual(replacedNow(), []);
  stop();
});

test("the bare address that stays on the welcome does not steal the focus from where it is", () => {
  answer();
  const store = new Store();
  store.setPersonas(roster);
  const { host, stop } = open(store, null);
  const next = button(host, "Continue")!;
  next.focus();

  store.load(deskOf([], noLane, okClaude, "open"), null, { board: board([]), usage: {} as never, goals: [] });

  assert.equal(fake.activeElement, next);
  assert.equal(heading(host)[0].textContent, "Welcome to Silly-Cone Valley");
  stop();
});

test("a step in the address stays where it is, whatever the facts say", () => {
  answer();
  const { stop } = open(storeOf({ projects: [demo], goals: [goal("g1")] }), "runtime");
  assert.equal(hashNow(), "", "a reload on a step keeps that step");
  stop();
});

test("the steps are an ordered list that marks where the owner is: the steps before it done, the ones after it next, whatever the engine knows", () => {
  answer();
  const stepsOf = (host: TestElement) => host.find("ol").find((node) => node.getAttribute("aria-label") === "Setup steps")!.find("li");
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");
  assert.deepEqual(stepsOf(host).map((node) => node.getAttribute("aria-current")), [null, null, null, "step", null]);
  assert.deepEqual(stepsOf(host).map((node) => node.getAttribute("data-state")), ["done", "done", "done", "current", "next"]);
  stop();
  const early = open(storeOf({ check: claude("missing") }), "project");
  assert.deepEqual(stepsOf(early.host).map((node) => node.getAttribute("data-state")), ["done", "done", "current", "next", "next"]);
  early.stop();
  const ahead = open(storeOf({ projects: [demo], goals: [goal("g1")] }), "welcome");
  assert.deepEqual(stepsOf(ahead.host).map((node) => node.getAttribute("data-state")), ["current", "next", "next", "next", "next"]);
  assert.deepEqual(stepsOf(ahead.host).map((node) => node.textContent.includes(", done")), [false, false, false, false, false]);
  ahead.stop();
});

test("the step bar keeps Continue last and the other choices quiet", () => {
  answer();
  const { host, stop } = open(storeOf(), "runtime");
  const bar = host.find("div").find((node) => node.className === "step-bar")!;
  const shown = bar.find("button").filter((node) => !node.hidden);
  assert.equal(shown.at(-1)!.className, "primary step-next");
  assert.ok(shown.slice(0, -1).every((node) => node.className === "quiet"));
  stop();
});

test("no step has a field for a key, a price or a daily cap", () => {
  answer();
  for (const step of ["welcome", "runtime", "project", "host", "done"] as Step[]) {
    const { host, stop } = open(storeOf({ projects: [demo], goals: [goal("g1")], check: claude("missing") }), step);
    assert.doesNotMatch(host.textContent, /\$|\bdollars?\b|\bAPI key\b|\blane\b|daily cap|per month/i, step);
    stop();
  }
});

const everyNode = (node: TestElement): TestElement[] => [node, ...node.children.flatMap((child) => (child instanceof TestElement ? everyNode(child) : []))];

test("whatever answers a click in any step is a real button, link or field, and every button says what type it is", () => {
  answer();
  const acting = new Set(["button", "a", "input", "select", "textarea", "form"]);
  for (const step of ["welcome", "runtime", "project", "host", "done"] as Step[]) {
    const { host, stop } = open(storeOf({ check: claude("missing"), projects: step === "project" ? [] : [demo] }), step);
    for (const node of everyNode(host)) {
      if (node.listeners.has("click")) assert.ok(acting.has(node.tag), `${step}: a ${node.tag} answers a click`);
      if (node.tag === "button") assert.ok(["button", "submit"].includes(node.getAttribute("type") ?? ""), `${step}: ${node.textContent} has no type`);
      if (node.getAttribute("role") === "button") assert.fail(`${step}: ${node.tag} acts as a button`);
    }
    stop();
  }
});

function floorPrompt(store: Store) {
  const host = new TestElement("section", fake);
  const restore = withCanvases(fake);
  mountFloor(host as unknown as HTMLElement, store, testStage(fake, { narrow: true }).env);
  restore();
  return { host, prompt: host.find("section").find((node) => node.getAttribute("data-notice") === "first-project")! };
}

test("an empty Floor says so and offers Add a project and Setup guide, also after setup was skipped", () => {
  answer();
  for (const state of ["open", "skipped", "finished"] as FirstRunState[]) {
    const { prompt } = floorPrompt(storeOf({ state }));

    assert.equal(prompt.hidden, false, state);
    assert.equal(prompt.find("h2")[0].textContent, "Nobody is working yet");
    assert.deepEqual(prompt.find("a").map((link) => [link.textContent, link.getAttribute("href")]), [["Add a project", "#/projects"], ["Setup guide", "#/welcome"]]);
  }
});

test("the Floor shows no prompt once a project exists, and none before the engine has answered", () => {
  answer();
  assert.equal(floorPrompt(storeOf({ projects: [demo] })).prompt.hidden, true);
  assert.equal(floorPrompt(new Store()).prompt.hidden, true);
  const store = storeOf();
  const { prompt } = floorPrompt(store);
  assert.equal(prompt.hidden, false);

  store.load(deskOf([], noLane, okClaude, "open"), null, { board: board([demo]), usage: {} as never, goals: [] });

  assert.equal(prompt.hidden, true);
});

test("before the roster is known the host step says the host, and when it arrives the heading and the tab title name the host", () => {
  answer();
  const store = new Store();
  const { host, stop } = open(store, "host");
  assert.equal(heading(host)[0].textContent, "Meet the host");
  assert.equal(host.find("span").some((node) => node.className.split(" ").includes("bust")), false, "no sentence starts with a name that is not known yet");

  store.setPersonas(roster);

  assert.equal(heading(host)[0].textContent, "Meet Erlich");
  assert.equal((fake as unknown as { title: string }).title, "Meet Erlich · Silly-Cone Valley");
  assert.ok(host.find("span").some((node) => node.className.split(" ").includes("bust")));
  stop();
});

test("Control Enter in the box does nothing while Start goal is off, so the reason beside it is the whole story", async () => {
  answer();
  const { host, stop } = open(storeOf({ check: claude("missing") }), "host");
  host.byId("first-goal")!.value = "Do the thing";

  host.byId("first-goal")!.fire("keydown", { key: "Enter", metaKey: true });
  host.find("form")[0].fire("submit");
  await page.settle();

  assert.deepEqual(commandTypes(), []);
  stop();
});

test("a goal that is being sent cannot be sent twice", async () => {
  let release: () => void = () => {};
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: goal("g1") } }), goals: [goal("g1")] });
  page.gate = new Promise<void>((resolve) => (release = resolve));
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");
  host.byId("first-goal-project")!.value = "p1";
  host.byId("first-goal")!.value = "Do the thing";

  host.find("form")[0].fire("submit");
  host.find("form")[0].fire("submit");
  host.byId("first-goal")!.fire("keydown", { key: "Enter", ctrlKey: true });
  release();
  await page.settle();

  assert.deepEqual(commandTypes(), ["goal.submit"]);
  stop();
});

test("the project picker shows only when there is more than one project to choose from", () => {
  answer();
  const one = open(storeOf({ projects: [demo] }), "host");
  assert.equal(one.host.byId("first-goal-project")!.hidden, true);
  one.stop();

  const two = open(storeOf({ projects: [demo, projectAt("p2", "Other", rootAt("/Users/me/demo", "dev", "demo"))] }), "host");
  assert.equal(two.host.byId("first-goal-project")!.hidden, false);
  two.stop();
});

test("Go to the Floor is off while the engine is recording the end of setup, so it is recorded once", async () => {
  let release: () => void = () => {};
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: { state: "finished" } } }) });
  page.gate = new Promise<void>((resolve) => (release = resolve));
  const { host, stop } = open(storeOf({ projects: [demo], goals: [goal("g1")] }), "done");
  const button1 = button(host, "Go to the Floor")!;

  button1.fire("click");
  assert.equal(button1.disabled, true);
  release();
  await page.settle();

  assert.deepEqual(commandTypes(), ["firstrun.close"]);
  stop();
});

test("the welcome names the host once the roster is known and says the host before", () => {
  answer();
  const store = new Store();
  const { host, stop } = open(store, "welcome");
  assert.match(host.textContent, /and give the host a first goal\./);

  store.setPersonas(roster);

  assert.match(host.textContent, /and give Erlich a first goal\./);
  stop();
});

test("the project picker has a visible label, sits above the goal box, and shows and hides together with the select", () => {
  answer();
  const two = open(storeOf({ projects: [demo, projectAt("p2", "Other", rootAt("/Users/me/demo", "dev", "demo"))] }), "host");
  const label = two.host.find("label").find((node) => node.getAttribute("for") === "first-goal-project")!;
  assert.equal(label.textContent, "Project");
  assert.equal(label.hidden, false);
  assert.equal(two.host.byId("first-goal-project")!.getAttribute("aria-label"), null, "the visible label is the name");
  const form = two.host.find("form")[0];
  const order = form.children.filter((child): child is TestElement => child instanceof TestElement);
  const index = (id: string) => order.findIndex((node) => node.id === id || node.getAttribute("for") === id);
  assert.ok(index("first-goal-project") < index("first-goal"), "above the goal box");
  assert.ok(order.indexOf(label) < order.indexOf(two.host.byId("first-goal-project")!));
  two.stop();

  const one = open(storeOf({ projects: [demo] }), "host");
  assert.equal(one.host.find("label").find((node) => node.getAttribute("for") === "first-goal-project")!.hidden, true);
  assert.equal(one.host.byId("first-goal-project")!.hidden, true);
  one.stop();
});

test("the goal form and the project form do not use the browser's own check, so the empty-goal message is the one shown", async () => {
  answer();
  const host = open(storeOf({ projects: [demo] }), "host");
  assert.equal(host.host.find("form")[0].getAttribute("novalidate"), "");
  host.host.byId("first-goal")!.value = "";
  host.host.find("form")[0].fire("submit");
  await page.settle();
  assert.equal(host.host.byId("first-goal-error")!.textContent, "Write the goal first, so Erlich has something to plan.");
  host.stop();

  const project = open(storeOf(), "project");
  assert.equal(project.host.find("form")[0].getAttribute("novalidate"), "");
  project.stop();
});

test("Go to the Floor says what happened: done when it records finished, closed when it records skipped, nothing when it records nothing", async () => {
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: { state: "finished" } } }) });
  const done = open(storeOf({ projects: [demo], goals: [goal("g1")] }), "done");
  button(done.host, "Go to the Floor")!.fire("click");
  await page.settle();
  assert.equal(region.textContent, "Setup is done.");
  done.stop();

  answer({ commands: () => ({ status: 200, body: { accepted: true, result: { state: "skipped" } } }) });
  const partial = open(storeOf({ projects: [demo] }), "done");
  button(partial.host, "Go to the Floor")!.fire("click");
  await page.settle();
  assert.equal(region.textContent, "Setup closed. Open it again from Setup guide.");
  partial.stop();

  answer();
  const ended = open(storeOf({ state: "finished", projects: [demo] }), "done");
  button(ended.host, "Go to the Floor")!.fire("click");
  await page.settle();
  assert.equal(region.textContent, "", "nothing was recorded, so nothing is announced");
  ended.stop();
});

test("while the roster is not known the host is the host in the middle of a sentence and The host at the start of one", async () => {
  answer({ commands: () => ({ status: 200, body: { accepted: true, result: goal("g1") } }), goals: [goal("g1")] });
  const store = new Store();
  store.setCapabilities(["goal.submit"]);
  store.load(deskOf([], noLane, okClaude, "open"), null, { board: board([demo]), usage: {} as never, goals: [] });
  const { host, stop } = open(store, "host");

  host.byId("first-goal")!.value = "   ";
  host.find("form")[0].fire("submit");
  await page.settle();
  assert.equal(host.byId("first-goal-error")!.textContent, "Write the goal first, so the host has something to plan.");

  host.byId("first-goal-project")!.value = "p1";
  host.byId("first-goal")!.value = "Do the thing";
  host.find("form")[0].fire("submit");
  await page.settle();
  assert.equal(region.textContent, "Goal started. The host is planning it.");
  assert.ok(host.textContent.includes("see it in the host's conversation"));
  stop();
});

test("the guide's first goal is the first one the engine lists, on the goal step and on the last step", () => {
  answer();
  const goals = [goal("g1", { brief: "The first goal" }), goal("g2", { brief: "A newer goal" })];
  const onHost = open(storeOf({ projects: [demo], goals }), "host");
  assert.ok(onHost.host.textContent.includes("Goal started: The first goal"));
  assert.ok(!onHost.host.textContent.includes("A newer goal"));
  assert.ok(onHost.host.find("a").some((link) => link.getAttribute("href") === "#/goals/g1"));
  onHost.stop();

  const onDone = open(storeOf({ projects: [demo], goals }), "done");
  assert.ok(onDone.host.textContent.includes("Started: The first goal"));
  onDone.stop();
});

test("what is not done on the last step links to the step that does it, and the Claude one never sends the owner to the Floor", () => {
  answer();
  const { host, stop } = open(storeOf({ check: claude("missing") }), "done");

  const hrefs = host.find("li").flatMap((line) => line.find("a").map((link) => [link.textContent, link.getAttribute("href")]));
  assert.deepEqual(hrefs, [["Go to Connect an agent", "#/welcome/runtime"], ["Go to Add a project", "#/welcome/project"], ["Go to Meet the host", "#/welcome/host"]]);
  assert.doesNotMatch(host.textContent, /Open the Floor/);
  stop();
});

test("an engine that does not take goals leaves Start goal off and says so, with no link to follow", () => {
  answer();
  const store = storeOf({ projects: [demo] });
  store.setCapabilities(["project.add"]);
  const { host, stop } = open(store, "host");

  assert.equal(button(host, "Start goal")!.disabled, true);
  assert.equal(host.byId("first-goal-reason")!.textContent, "This engine does not accept goals.");
  assert.equal(host.byId("first-goal-reason")!.find("a").length, 0);
  stop();
});

test("the Meet the host step says the team starts small and how people are hired, in one plain paragraph", () => {
  answer();
  const { host, stop } = open(storeOf({ projects: [demo] }), "host");

  const paragraph = host.find("p").filter((node) => node.textContent.startsWith("The team starts small"));
  assert.equal(paragraph.length, 1);
  assert.equal(paragraph[0].textContent, "The team starts small: just you and Erlich. When a plan needs builders or a reviewer, Erlich asks you to hire them, and you can hire anyone from the cast on the Floor or the Team page at any time. Anyone you hire can be sent home again.");
  assert.doesNotMatch(host.textContent, /\$|\bdollars?\b|\bcost/i);
  stop();
});

test("the host's name in that paragraph follows the host", () => {
  answer();
  const people = roster.map((person) => (person.id === "erlich" ? { ...person, name: "Gavin" } : person));
  const store = storeOf({ projects: [demo] });
  store.setPersonas(people);
  const { host, stop } = open(store, "host");

  assert.match(host.textContent, /The team starts small: just you and Gavin\. When a plan needs builders or a reviewer, Gavin asks you/);
  stop();
});

test("the You are set step says how hiring works, and says the host never hires on their own", () => {
  answer();
  for (const world of [{ projects: [demo], goals: [goal("g1")] }, { check: claude("missing") }]) {
    const { host, stop } = open(storeOf(world), "done");

    const paragraph = host.find("p").filter((node) => node.textContent.startsWith("Your team starts small"));
    assert.equal(paragraph.length, 1);
    assert.equal(paragraph[0].textContent, "Your team starts small. When a goal needs a builder or a reviewer, the plan asks you for them: choose Approve and hire, or hire from the card that appears in the Inbox. You can also hire from the Floor and send people home from the Team page, and Erlich never hires on their own.");
    stop();
  }
});

test("the guide's rules are unchanged: five steps, no new step for hiring", () => {
  answer();
  const { host, stop } = open(storeOf(), "host");

  assert.match(host.textContent, /Step 4 of 5/);
  stop();
});

test("Continue with Codex ready and Claude Code missing moves everyone to Codex first", async () => {
  answer({ commands: (type) => ({ status: 200, body: { accepted: true, result: type === "team.set_runtime" ? { runtime: "codex", moved: 15 } : {} } }) });
  const store = storeOf({ check: claude("missing") });
  store.setRuntime("codex", { ...okClaude, kind: "codex", path: "/opt/homebrew/bin/codex" });
  const { host, stop } = open(store, "runtime");
  const next = button(host, "Use Codex and continue")!;
  assert.equal(next.disabled, false);

  next.fire("click");
  await page.settle();

  assert.deepEqual(commandTypes(), ["team.set_runtime"]);
  assert.deepEqual(lastCommand().payload, { runtime: "codex" });
  assert.equal(hashNow(), "#/welcome/project");
  stop();
});

test("a refused move keeps the guide on the agent step and says why", async () => {
  answer({ commands: () => ({ status: 409, body: { error: { code: "conflict", message: "Something is busy" } } }) });
  const store = storeOf({ check: claude("missing") });
  store.setRuntime("codex", { ...okClaude, kind: "codex", path: "/opt/homebrew/bin/codex" });
  const { host, stop } = open(store, "runtime");
  const before = hashNow();

  button(host, "Use Codex and continue")!.fire("click");
  await page.settle();

  assert.equal(hashNow(), before);
  assert.match(host.textContent, /Something is busy/);
  stop();
});

test("with Claude Code ready, Continue moves nobody", async () => {
  answer();
  const store = storeOf();
  store.setRuntime("codex", { ...okClaude, kind: "codex", path: "/opt/homebrew/bin/codex" });
  const { host, stop } = open(store, "runtime");

  button(host, "Continue")!.fire("click");
  await page.settle();

  assert.deepEqual(commandTypes(), []);
  assert.equal(hashNow(), "#/welcome/project");
  stop();
});
