import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, IssueWire, ProjectIssuesWire } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, goal, projectAt, rootAt } from "../testing/floorkit.ts";
import { holdAnswer, installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createGoalForm } from "./goalform.ts";
import { issueFact } from "./issuepicker.ts";

const page = installPage();
type Control = TestElement & { value: string };

const issue = (number: number, extra: Partial<IssueWire> = {}): IssueWire => ({ address: `https://github.com/acme/shop/issues/${number}`, repo: "acme/shop", number, title: `Issue ${number}`, body: "Steps", labels: ["bug"], author: "a", updated_at: "2026-12-24T10:00:00Z", goal_id: "", ...extra });
const wire = (extra: Partial<ProjectIssuesWire> = {}): ProjectIssuesWire => ({ repos: [{ root: "r", repo: "acme/shop" }], issues: [issue(7), issue(9, { title: "<b>Bold</b>", goal_id: "g3" })], failure: "", ...extra });

async function open(issues: () => ProjectIssuesWire = wire, goals = [goal("g1")], answered: Goal & { existing?: boolean } = goal("g1"), phone = false) {
  const submitted: string[] = [];
  page.reset({
    "/api/v1/snapshot/project/plain/issues": () => ({ status: 200, body: wire({ repos: [], issues: [] }) }),
    "/api/v1/snapshot/project/": () => ({ status: 200, body: issues() }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: answered } }),
  });
  const store = new Store();
  store.setCapabilities(["goal.submit", "snapshot.project_issues"]);
  store.load(deskOf([]), null, { board: { ...boardOf([]), projects: [projectAt("p", "Shop", rootAt("/r", "main")), projectAt("plain", "Plain", rootAt("/q", "main"))] }, usage: {} as never, goals });
  const goalForm = createGoalForm(store, { prefix: "goal", phone, onSubmitted: (made) => submitted.push(made.id), onCancel: () => {} });
  const form = goalForm.form as unknown as TestElement;
  page.body.append(form);
  const project = form.byId("goal-project") as Control;
  project.value = "p";
  goalForm.refresh();
  await page.settle();
  const brief = form.byId("goal-brief") as Control;
  const fromIssue = () => form.find("button").find((node) => node.textContent === "From an issue")!;
  return { store, goalForm, form, project, brief, fromIssue, submitted };
}

const dialog = () => page.body.find("dialog")[0];
const button = (root: TestElement, text: string) => root.find("button").find((node) => node.textContent === text)!;
const find = () => dialog()!.find("input")[0]!;
const rows = () => dialog()!.find("*").filter((node) => node.className === "issue-row");
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { payload: Record<string, unknown> });
const pick = async (view: Awaited<ReturnType<typeof open>>) => {
  view.fromIssue().fire("click");
  await page.settle();
  rows()[0]!.fire("click");
  await page.settle();
};

test("From an issue shows only for a project with a GitHub repository", async () => {
  const view = await open();
  assert.equal(view.fromIssue().hidden, false);
  view.project.value = "plain";
  view.project.fire("change");
  await page.settle();
  assert.equal(view.fromIssue().hidden, true);
});

test("picking an issue fills the brief, shows the chip and sends the address", async () => {
  const view = await open(wire, [], goal("g1", { brief: "Issue 7\n\nSteps" }));
  await pick(view);

  assert.equal(view.brief.value, "Issue 7\n\nSteps");
  assert.equal(dialog(), undefined);
  assert.ok(view.form.textContent.includes("acme/shop#7"));
  view.form.fire("submit");
  await page.settle();
  assert.deepEqual(sent()[0]!.payload, { project_id: "p", brief: "Issue 7\n\nSteps", issue: "https://github.com/acme/shop/issues/7" });
  assert.deepEqual(view.submitted, ["g1"]);
  assert.equal(page.region.textContent, "Goal submitted. The host is planning it.");
});

for (const [name, leave] of [
  ["Remove", (view: Awaited<ReturnType<typeof open>>) => button(view.form, "Remove").fire("click")],
  ["a project change", (view: Awaited<ReturnType<typeof open>>) => { view.project.value = "plain"; view.project.fire("change"); }],
] as const) {
  test(`${name} takes the chip away, and the issue's text with it unless the owner edited it`, async () => {
    const untouched = await open();
    await pick(untouched);
    leave(untouched);
    assert.ok(!untouched.form.textContent.includes("acme/shop#7"));
    assert.equal(untouched.brief.value, "");

    const edited = await open();
    await pick(edited);
    edited.brief.value = "Issue 7, but only the Enter key";
    leave(edited);
    assert.equal(edited.brief.value, "Issue 7, but only the Enter key");
    edited.form.fire("submit");
    await page.settle();
    assert.equal(sent()[0]!.payload.issue, undefined);
  });
}

test("words the owner typed are replaced only after a yes", async () => {
  const view = await open();
  view.brief.value = "My own goal";
  await pick(view);
  const question = () => page.body.find("dialog")[1]!;
  button(question(), "Keep text").fire("click");
  assert.equal(view.brief.value, "My own goal");
  assert.ok(dialog());

  rows()[0]!.fire("click");
  button(question(), "Replace text").fire("click");
  await page.settle();
  assert.equal(view.brief.value, "Issue 7\n\nSteps");
  assert.equal(dialog(), undefined);
});

test("an issue with a goal links to it, and a stranger's title stays text", async () => {
  const view = await open();
  view.fromIssue().fire("click");
  await page.settle();
  const linked = rows()[1]!;

  assert.equal(linked.tag, "a");
  assert.equal(linked.getAttribute("href"), "#/goals/g3");
  assert.ok(linked.textContent.includes("In progress"));
  assert.equal(linked.find("span").find((node) => node.textContent === "In progress")!.getAttribute("data-tone"), "idle");
  assert.ok(linked.textContent.includes("<b>Bold</b>"));
  assert.equal(linked.find("b").length, 0);
});

test("the picker says when it is loading, when none is open and why it failed, with Try again", async () => {
  let answer = wire();
  const view = await open(() => answer);
  answer = wire({ issues: [], failure: "GitHub cannot be reached. Check the network and try again." });
  view.fromIssue().fire("click");
  assert.ok(dialog()!.find("div").some((node) => node.getAttribute("aria-label") === "Loading issues"));
  await page.settle();
  assert.ok(dialog()!.textContent.includes("GitHub cannot be reached. Check the network and try again."));
  assert.ok(!dialog()!.textContent.includes("No open issues"));

  answer = wire({ issues: [] });
  button(dialog()!, "Try again").fire("click");
  await page.settle();
  assert.ok(dialog()!.textContent.includes("No open issues"));
});

test("a filter with no match names what was typed and can be cleared", async () => {
  const view = await open();
  view.fromIssue().fire("click");
  await page.settle();
  const filter = find() as Control;
  filter.value = "zebra";
  filter.fire("input");
  assert.equal(rows().length, 0);
  assert.ok(dialog()!.textContent.includes("No issues match “zebra”"));

  button(dialog()!, "Clear filter").fire("click");
  assert.equal(rows().length, 2);
});

test("the goal page names the issue and opens it outside", () => {
  const ref = { address: "https://github.com/acme/shop/issues/7", repo: "acme/shop", number: 7 };
  const phone = issueFact(ref, true) as unknown as TestElement;
  const mac = issueFact(ref, false) as unknown as TestElement;

  assert.equal(phone.textContent, "Issueacme/shop#7");
  assert.equal(phone.find("a")[0]!.getAttribute("href"), ref.address);
  assert.equal(phone.find("a")[0]!.getAttribute("target"), "_blank");
  assert.equal(mac.find("button")[0]!.textContent, "acme/shop#7");
});

const existing = () => ({ ...goal("g8"), existing: true });

test("an issue that already has a goal opens it when the words are still the issue's", async () => {
  const view = await open(wire, [], existing());
  await pick(view);
  view.form.fire("submit");
  await page.settle();

  assert.deepEqual(view.submitted, ["g8"]);
  assert.equal(page.region.textContent, "This issue already has a goal.");
});

test("an issue that already has a goal keeps edited words on the form and links the goal", async () => {
  for (const [phone, href] of [[false, "#/goals/g8"], [true, "#/goal/g8"]] as const) {
    const view = await open(wire, [], existing(), phone);
    await pick(view);
    view.brief.value = "My edited words";
    view.form.fire("submit");
    await page.settle();

    assert.deepEqual(view.submitted, []);
    assert.equal(view.brief.value, "My edited words");
    const said = view.form.find("p").find((node) => node.getAttribute("role") === "alert")!;
    assert.equal(said.hidden, false);
    assert.ok(said.textContent.startsWith("This issue already has a goal."));
    assert.equal(said.find("a")[0]!.getAttribute("href"), href);
    assert.equal(button(view.form, "Submit goal").disabled, false);
  }
});

test("a row with a goal asks first when the owner has typed, and only then leaves", async () => {
  const view = await open();
  view.brief.value = "My own goal";
  view.fromIssue().fire("click");
  await page.settle();
  const location = (globalThis as unknown as { window: { location: { hash: string } } }).window.location;
  location.hash = "";
  const question = () => page.body.find("dialog")[1]!;

  assert.equal(rows()[1]!.fire("click").defaultPrevented, true);
  assert.ok(question().textContent.startsWith("Leave this goal unsent?"));
  button(question(), "Keep writing").fire("click");
  assert.equal(location.hash, "");
  assert.ok(dialog());

  rows()[1]!.fire("click");
  button(question(), "Open the goal").fire("click");
  assert.equal(location.hash, "#/goals/g3");
  assert.equal(dialog(), undefined);
  assert.equal(view.brief.value, "My own goal");
});

test("a row with a goal leaves at once when nothing was typed", async () => {
  const view = await open();
  view.fromIssue().fire("click");
  await page.settle();

  assert.equal(rows()[1]!.fire("click").defaultPrevented, false);
  assert.equal(page.body.find("dialog").length, 0);
});

test("a route change closes the question and the picker", async () => {
  const view = await open();
  view.brief.value = "My own goal";
  view.fromIssue().fire("click");
  await page.settle();
  rows()[0]!.fire("click");
  assert.equal(page.body.find("dialog").length, 2);
  page.fireWindow("hashchange");

  assert.equal(page.body.find("dialog").length, 0);
  assert.equal(view.brief.value, "My own goal");
});

const reads = () => page.calls.filter((call) => call.path.includes("/issues")).map((call) => call.path);

test("the form asks only for the repositories, and each picker opening reads the issues once", async () => {
  const view = await open();
  assert.deepEqual(reads(), ["/api/v1/snapshot/project/p/issues?repos=only"]);
  view.fromIssue().fire("click");
  await page.settle();
  view.store.setCapabilities(["goal.submit", "snapshot.project_issues"]);
  view.goalForm.refresh();
  find().fire("input");
  assert.deepEqual(reads().slice(1), ["/api/v1/snapshot/project/p/issues"]);
  button(dialog()!, "Cancel").fire("click");
  view.fromIssue().fire("click");
  await page.settle();
  assert.equal(reads().length, 3);
});

test("after Cancel the focus is back on From an issue", async () => {
  const view = await open();
  view.fromIssue().fire("click");
  await page.settle();
  button(dialog()!, "Cancel").fire("click");
  await page.settle();

  assert.equal(page.fake.activeElement, view.fromIssue());
});

test("on the phone the picker does not call the keyboard and a goal row goes to the phone's goal page", async () => {
  const view = await open(wire, [], goal("g1"), true);
  view.fromIssue().fire("click");
  await page.settle();

  assert.equal((page.fake.activeElement as TestElement).tag, "h2");
  assert.equal(rows()[1]!.getAttribute("href"), "#/goal/g3");
});

test("a failed first read is tried again at the next focus or project change, not at every redraw", async () => {
  let broken = true;
  const view = await open(() => {
    if (broken) throw new Error("offline");
    return wire();
  });
  assert.equal(view.fromIssue().hidden, true);
  view.goalForm.refresh();
  await page.settle();
  assert.equal(reads().length, 1);

  broken = false;
  view.form.fire("focusin");
  await page.settle();
  assert.equal(view.fromIssue().hidden, false);
  assert.equal(reads().length, 2);
});

test("a late answer for the project left behind shows nothing on the one chosen now", async () => {
  const view = await open();
  view.project.value = "plain";
  view.project.fire("change");
  await page.settle();
  const late = holdAnswer("/project/p2/issues");
  view.store.board!.projects!.push(projectAt("p2", "Two", rootAt("/s", "main")));
  view.goalForm.refresh();
  view.project.value = "p2";
  view.project.fire("change");
  view.project.value = "plain";
  view.project.fire("change");
  await late();

  assert.equal(view.fromIssue().hidden, true);
});

test("an answer that arrives after the picker is closed draws nothing and picks nothing", async () => {
  const view = await open();
  const late = holdAnswer("/issues");
  view.fromIssue().fire("click");
  await page.settle();
  const gone = dialog()!;
  button(gone, "Cancel").fire("click");
  await late();

  assert.equal(page.body.find("dialog").length, 0);
  assert.ok(!gone.textContent.includes("Issue 7"));
  assert.equal(view.brief.value, "");
});

test("a list cut at the limit says so at its end, and a list without the field says nothing", async () => {
  let answer = wire({ more: true });
  const view = await open(() => answer);
  view.fromIssue().fire("click");
  await page.settle();
  assert.ok(dialog()!.textContent.includes("Newest 100 shown"));
  button(dialog()!, "Cancel").fire("click");

  answer = wire();
  view.fromIssue().fire("click");
  await page.settle();
  assert.ok(!dialog()!.textContent.includes("Newest 100 shown"));
});

test("an issue with a goal wears that goal's own state", async () => {
  for (const [state, label, tone] of [["proposed", "Plan ready", "signal"], ["running", "Running", "live"]] as const) {
    const view = await open(wire, [goal("g3", { state })]);
    view.fromIssue().fire("click");
    await page.settle();
    const badge = rows()[1]!.find("span").find((node) => node.getAttribute("data-tone") !== null && node.textContent === label);
    assert.equal(badge?.getAttribute("data-tone"), tone, label);
    button(dialog()!, "Cancel").fire("click");
  }
});
