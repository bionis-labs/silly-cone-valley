import assert from "node:assert/strict";
import { test } from "node:test";

import type { IssueWire, ProjectIssuesWire } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, goal, projectAt, rootAt } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createGoalForm } from "./goalform.ts";
import { issueFact } from "./issuepicker.ts";

const page = installPage();
type Control = TestElement & { value: string };

const issue = (number: number, extra: Partial<IssueWire> = {}): IssueWire => ({ address: `https://github.com/acme/shop/issues/${number}`, repo: "acme/shop", number, title: `Issue ${number}`, body: "Steps", labels: ["bug"], author: "a", updated_at: "2026-12-24T10:00:00Z", goal_id: "", ...extra });
const wire = (extra: Partial<ProjectIssuesWire> = {}): ProjectIssuesWire => ({ repos: [{ root: "r", repo: "acme/shop" }], issues: [issue(7), issue(9, { title: "<b>Bold</b>", goal_id: "g3" })], failure: "", ...extra });

async function open(issues: () => ProjectIssuesWire = wire, goals = [goal("g1")], answered = goal("g1")) {
  const submitted: string[] = [];
  page.reset({
    "/api/v1/snapshot/project/plain/issues": () => ({ status: 200, body: wire({ repos: [], issues: [] }) }),
    "/api/v1/snapshot/project/": () => ({ status: 200, body: issues() }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: answered } }),
  });
  const store = new Store();
  store.setCapabilities(["goal.submit", "snapshot.project_issues"]);
  store.load(deskOf([]), null, { board: { ...boardOf([]), projects: [projectAt("p", "Shop", rootAt("/r", "main")), projectAt("plain", "Plain", rootAt("/q", "main"))] }, usage: {} as never, goals });
  const goalForm = createGoalForm(store, { prefix: "goal", onSubmitted: (made) => submitted.push(made.id), onCancel: () => {} });
  const form = goalForm.form as unknown as TestElement;
  page.body.append(form);
  const project = form.byId("goal-project") as Control;
  project.value = "p";
  goalForm.refresh();
  await page.settle();
  const brief = form.byId("goal-brief") as Control;
  const fromIssue = () => form.find("button").find((node) => node.textContent === "From an issue")!;
  return { store, form, project, brief, fromIssue, submitted };
}

const dialog = () => page.body.find("dialog")[0];
const button = (root: TestElement, text: string) => root.find("button").find((node) => node.textContent === text)!;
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
  const view = await open();
  await pick(view);

  assert.equal(view.brief.value, "Issue 7\n\nSteps");
  assert.equal(dialog(), undefined);
  assert.ok(view.form.textContent.includes("acme/shop#7"));
  view.form.fire("submit");
  await page.settle();
  assert.deepEqual(sent()[0]!.payload, { project_id: "p", brief: "Issue 7\n\nSteps", issue: "https://github.com/acme/shop/issues/7" });
  assert.deepEqual(view.submitted, ["g1"]);
  assert.equal(page.region.textContent, "This issue already has a goal.");
});

test("Remove drops the issue and keeps the words", async () => {
  const view = await open();
  await pick(view);
  button(view.form, "Remove").fire("click");
  view.form.fire("submit");
  await page.settle();

  assert.deepEqual(sent()[0]!.payload, { project_id: "p", brief: "Issue 7\n\nSteps" });
});

test("changing the project removes the chip", async () => {
  const view = await open();
  await pick(view);
  view.project.value = "plain";
  view.project.fire("change");

  assert.ok(!view.form.textContent.includes("acme/shop#7"));
  view.form.fire("submit");
  await page.settle();
  assert.equal(sent()[0]!.payload.issue, undefined);
});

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
  const find = dialog()!.find("input")[0] as Control;
  find.value = "zebra";
  find.fire("input");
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

test("an answer with another brief is an existing goal, and one with the sent brief is a new goal", async () => {
  const other = await open(wire, [], goal("g8", { brief: "Somebody's earlier words" }));
  await pick(other);
  other.form.fire("submit");
  await page.settle();
  assert.equal(page.region.textContent, "This issue already has a goal.");

  const fresh = await open(wire, [], goal("g9", { brief: "Issue 7\n\nSteps" }));
  await pick(fresh);
  fresh.form.fire("submit");
  await page.settle();
  assert.equal(page.region.textContent, "Goal submitted. The host is planning it.");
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
