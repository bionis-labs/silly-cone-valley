import assert from "node:assert/strict";
import { test } from "node:test";

import { installDocument, TestElement } from "../testing/testdom.ts";
import { noteParts } from "../format.ts";
import { pushedPanel } from "./shared.ts";

installDocument();

const pushed = [{ root: "r", branch: "scv/goal-1", pushed: true, pull_request: "", compare: "https://github.com/o/r/compare/main...scv/goal-1" }];
const open = async () => undefined;

test("a note with a detail splits at the first blank line, and a plain note has none", () => {
  assert.deepEqual(noteParts("The branch is pushed. The draft pull request could not be opened.\n\ngh pr create --draft: exit status 1"), {
    headline: "The branch is pushed. The draft pull request could not be opened.",
    detail: "gh pr create --draft: exit status 1",
  });
  assert.deepEqual(noteParts("the branch is pushed; gh is not installed, so no pull request was opened"), { headline: "the branch is pushed; gh is not installed, so no pull request was opened", detail: "" });
  assert.deepEqual(noteParts(""), { headline: "", detail: "" });
});

test("a failed pull request shows one plain sentence and the Compare link, and the raw error only behind Details as text", () => {
  const raw = "gh pr create --title <img src=x onerror=alert(1)> exit status 1";
  const panel = pushedPanel(pushed, `The branch is pushed. The draft pull request could not be opened.\n\n${raw}`, open) as unknown as TestElement;

  assert.ok(panel.textContent.includes("Compare the branch on GitHub"));
  assert.ok(panel.textContent.includes("The branch is pushed. The draft pull request could not be opened."));
  const details = panel.find("details");
  assert.equal(details.length, 1);
  assert.equal(details[0].find("summary")[0].textContent, "Details");
  assert.equal(details[0].attributes.has("open"), false);
  assert.equal(details[0].find("pre")[0].textContent, raw);
  assert.equal(panel.find("img").length, 0);
  const visibleOutside = panel.children.filter((child) => child instanceof TestElement && child.tag !== "details").map((child) => (child as TestElement).textContent).join(" ");
  assert.ok(!visibleOutside.includes("gh pr create"), visibleOutside);
});

test("a note without a detail has no Details disclosure", () => {
  const panel = pushedPanel(pushed, "the branch is pushed; gh is not installed, so no pull request was opened", open) as unknown as TestElement;

  assert.equal(panel.find("details").length, 0);
  assert.ok(panel.textContent.includes("gh is not installed"));
});

test("with two repositories each one has its own line and its own links, and a click opens the link of that repository", () => {
  const opened: string[] = [];
  const landings = [
    { root: "api", branch: "scv/goal-1", pushed: true, pull_request: "https://github.com/o/api/pull/4", compare: "https://github.com/o/api/compare/x" },
    { root: "web", branch: "scv/goal-1", pushed: true, pull_request: "", compare: "https://github.com/o/web/compare/x" },
  ];
  const panel = pushedPanel(landings, "", async (root, link) => void opened.push(`${root} ${link}`)) as unknown as TestElement;

  const items = panel.find("li");
  assert.deepEqual(items.map((item) => item.find("p")[0].textContent), ["api: branch scv/goal-1 is on origin.", "web: branch scv/goal-1 is on origin."]);
  const links = panel.find("a");
  assert.deepEqual(links.map((link) => link.textContent), ["Open the pull request for api", "Compare the branch in web on GitHub"]);
  for (const link of links) link.fire("click");
  assert.deepEqual(opened, ["api pull_request", "web compare"]);
});

test("a repository whose pull request has its own buttons has no second link to it", () => {
  const landings = [
    { root: "api", branch: "scv/goal-1", pushed: true, pull_request: "https://github.com/o/api/pull/4", compare: "" },
    { root: "web", branch: "scv/goal-1", pushed: true, pull_request: "https://github.com/o/web/pull/5", compare: "" },
  ];
  const panel = pushedPanel(landings, "", open, new Set(["api"])) as unknown as TestElement;
  assert.deepEqual(panel.find("a").map((link) => link.textContent), ["Open the pull request for web"]);
});
