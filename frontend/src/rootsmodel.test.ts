import assert from "node:assert/strict";
import { test } from "node:test";

import type { Root } from "./api.ts";
import {
  autoPushText, baseText, folderName, homeLabel, changedFilesOf, changedRoots, deliveryText, foldersText, headingOf, homeOf, inPlaceRoots, inPlaceText, inRoot, legendOf, planStartText, startPlaceText, pushedFeedText, pushedLinesOf, pushIntro, pushLines, rootFacts, rootLinesOf, shipPushText, taskPushLines, whereText,
} from "./rootsmodel.ts";
import { projectAt, rootAt } from "./testing/floorkit.ts";

const one = projectAt("p", "Demo", rootAt("/code/api", "main", "api"));
const three = projectAt("p", "Demo", rootAt("/code/api", "main", "api"), rootAt("/code/web", "dev", "web"), rootAt("/code/docs", "main", "docs"));
const landing = (root: string, pull_request: string, compare = "") => ({ root, branch: "scv/t1", pull_request, compare });

test("the home root is the first, and a project's place names it and counts the others", () => {
  assert.equal(homeOf(three)?.id, "api");
  assert.equal(whereText(one), "/code/api, branch main");
  assert.equal(whereText(projectAt("p", "Demo", ...three.roots.slice(0, 2))), "/code/api, branch main, and 1 more repository");
  assert.equal(whereText(three), "/code/api, branch main, and 2 more repositories");
  assert.equal(foldersText(one), "/code/api");
  assert.equal(foldersText(three), "/code/api and 2 more repositories");
  assert.equal(whereText(projectAt("p", "Empty")), "");
});

test("one root keeps the branch and folder facts, several list each root by name with the home one marked", () => {
  assert.deepEqual(rootFacts(one), [{ label: "Branch", value: "main", mono: false }, { label: "Folder", value: "/code/api", mono: true }]);
  assert.deepEqual(rootFacts(three).map((fact) => `${fact.label}: ${fact.value}`), ["api (home): /code/api, branch main", "web: /code/web, branch dev", "docs: /code/docs, branch main"]);
});

test("a form with one repository calls it Repository, and with more the first is the home one", () => {
  assert.equal(legendOf(0, 1), "Repository");
  assert.deepEqual([0, 1, 2].map((i) => legendOf(i, 3)), ["Home repository", "Repository 2", "Repository 3"]);
});

test("a task's roots read changed, unchanged or not handed in, each with its base and its landing", () => {
  const task = {
    bases: [{ root: "api", commit: "a0a0a0a0a0a0a0a0" }, { root: "web", commit: "w0" }, { root: "docs", commit: "d0" }],
    delivery: [{ root: "api", commit: "a1a1a1a1a1a1a1a1", tree: "t" }, { root: "web" }],
    landings: [landing("api", "https://github.com/o/api/pull/1")],
  };
  const lines = rootLinesOf(task);
  assert.deepEqual(lines.map((line) => [line.root, line.delivery, line.landing?.root ?? null]), [["api", "changed", "api"], ["web", "unchanged", null], ["docs", "pending", null]]);
  assert.deepEqual(lines.map(deliveryText), ["Changed, commit a1a1a1a1a1a1.", "Unchanged.", "Not handed in yet."]);
  assert.equal(baseText(lines[0]), "Started from a0a0a0a0a0a0.");
});

test("a label names its root only when there are several", () => {
  assert.equal(inRoot("Tests passed", "web", true), "Tests passed in web");
  assert.equal(inRoot("Tests passed", "web", false), "Tests passed");
  assert.equal(inRoot("Review", undefined, true), "Review");
  assert.equal(inRoot("Review", "", true), "Review");
});

test("the push card says which roots are pushed, and one root reads as before", () => {
  const single = { branch: "scv/t1", commit: "c1c1c1c1c1c1c1c1", delivery: [{ root: "api", commit: "c1", tree: "t" }] };
  assert.equal(pushIntro(single), "Every check passed on c1c1c1c1c1c1. Approving pushes scv/t1 to origin and opens a draft pull request that lists the contract and the check results.");
  const several = { ...single, delivery: [{ root: "api", commit: "a1", tree: "t" }, { root: "web" }, { root: "docs", commit: "d1", tree: "t" }] };
  assert.equal(pushIntro(several), "Every check passed. Approving pushes scv/t1 to origin in api and docs and opens a draft pull request in each that lists the contract and the check results.");
  assert.equal(shipPushText(["api"]), "Approving pushes this branch to origin and opens one draft pull request that lists every task and its checks.");
  assert.equal(shipPushText(["api", "web", "docs"]), "Approving pushes this branch to origin in api, web and docs and opens one draft pull request in each that lists every task and its checks.");
  assert.deepEqual(pushLines(three.roots, ["api", "docs"], "scv/goal-1").map((line) => `${line.root}: ${line.text}`), [
    "api: Pushes scv/goal-1 to the remote origin of /code/api, with a draft pull request into main.",
    "web: Unchanged. Nothing is pushed to the remote origin of /code/web.",
    "docs: Pushes scv/goal-1 to the remote origin of /code/docs, with a draft pull request into main.",
  ]);
});

test("a task's push lists every root it started on with its remote and branches, whatever the confirmation has room for", () => {
  const many = projectAt("p", "Demo", ...Array.from({ length: 12 }, (_, i) => rootAt(`/code/r${i}`, i === 0 ? "main" : "dev", `r${i}`)));
  const task = {
    branch: "scv/t1",
    bases: many.roots.slice(0, 11).map((root) => ({ root: root.id, commit: "b" })),
    delivery: many.roots.slice(0, 11).map((root, i) => (i % 2 === 0 ? { root: root.id, commit: "c", tree: "t" } : { root: root.id })),
  };
  const lines = taskPushLines(task, many.roots);
  assert.equal(lines.length, 11, "a root the task did not start on is not listed");
  assert.deepEqual(lines.slice(0, 2).map((line) => [line.root, line.changed, line.text]), [
    ["r0", true, "Pushes scv/t1 to the remote origin of /code/r0, with a draft pull request into main."],
    ["r1", false, "Unchanged. Nothing is pushed to the remote origin of /code/r1."],
  ]);
  assert.equal(lines.filter((line) => line.changed).length, 6);
  const hidden = pushLines([rootAt("/code/a\u202eb", "ma\u200bin", "a")], ["a"], "scv/t\u202e1");
  assert.equal(hidden[0].text, "Pushes scv/t<U+202E>1 to the remote origin of /code/a<U+202E>b, with a draft pull request into ma<U+200B>in.");
});

test("pushed lines name the root only when there are several, and a link that is not https is dropped", () => {
  assert.deepEqual(pushedLinesOf([landing("api", "https://github.com/o/api/pull/1")]), [
    { root: "api", text: "Branch scv/t1 is on origin.", pullRequest: "https://github.com/o/api/pull/1", pullLabel: "Open the draft pull request", compare: "", compareLabel: "Compare the branch on GitHub" },
  ]);
  const two = pushedLinesOf([landing("api", "javascript:alert(1)", "http://x"), landing("web", "", "https://github.com/o/web/compare/x")]);
  assert.deepEqual(two.map((line) => [line.text, line.pullRequest, line.compare, line.compareLabel]), [
    ["api: branch scv/t1 is on origin.", "", "", "Compare the branch in api on GitHub"],
    ["web: branch scv/t1 is on origin.", "", "https://github.com/o/web/compare/x", "Compare the branch in web on GitHub"],
  ]);
});

const folderAt = (path: string, id: string): Root => ({ ...rootAt(path, "", id), kind: "folder" });

test("a folder root has no branch, is named a folder everywhere, and the heading says what the roots are", () => {
  const notes = projectAt("p", "Notes", folderAt("/home/me/notes", "notes"));
  const mixed = projectAt("p", "Mixed", rootAt("/code/api", "main", "api"), folderAt("/home/me/notes", "notes"), folderAt("/home/me/plans", "plans"));
  assert.equal(whereText(notes), "/home/me/notes, a folder");
  assert.equal(whereText(mixed), "/code/api, branch main, and 2 more folders");
  assert.equal(foldersText(projectAt("p", "Mixed", folderAt("/n", "n"), rootAt("/a", "main", "a"), folderAt("/p", "p"))), "/n and 1 more repository and 1 folder");
  assert.deepEqual(rootFacts(notes), [{ label: "Folder", value: "/home/me/notes", mono: true }, { label: "Changes", value: "Made in place, never pushed", mono: false }]);
  assert.deepEqual(rootFacts(mixed).map((fact) => fact.value), ["/code/api, branch main", "/home/me/notes, a folder", "/home/me/plans, a folder"]);
  assert.deepEqual([legendOf(0, 1, "folder"), legendOf(0, 2, "folder"), legendOf(1, 2, "folder")], ["Folder", "Home folder", "Folder 2"]);
  assert.deepEqual([headingOf(one.roots), headingOf(notes.roots), headingOf(mixed.roots)], ["Repositories", "Folders", "Repositories and folders"]);
});

test("a folder root reads changed in place with what changed, never as a commit, and its push line says it is not pushed", () => {
  const task = {
    branch: "scv/t1",
    bases: [{ root: "api", commit: "a0" }, { root: "notes", commit: "m0m0m0m0m0m0" }],
    delivery: [{ root: "api", commit: "a1", tree: "t" }, { root: "notes", commit: "m1", tree: "t", changes: { added: ["a.md", "b.md"], changed: ["plan.md"], removed: [], left: 3 } }],
    landings: [],
  };
  const roots = [rootAt("/code/api", "main", "api"), folderAt("/home/me/notes", "notes")];
  const lines = rootLinesOf(task, roots);
  assert.deepEqual(lines.map((line) => [line.root, line.folder, line.delivery]), [["api", false, "changed"], ["notes", true, "in_place"]]);
  assert.equal(`${baseText(lines[1])} ${deliveryText(lines[1])}`, "Started from the folder as it was. Changed in place: 2 added, 1 changed, 3 more not listed.");
  assert.deepEqual(changedFilesOf(task.delivery[1].changes!), [{ path: "a.md", kind: "added" }, { path: "b.md", kind: "added" }, { path: "plan.md", kind: "changed" }]);
  assert.deepEqual(changedRoots(task), ["api"]);
  assert.deepEqual(inPlaceRoots(task), ["notes"]);
  assert.deepEqual(taskPushLines(task, roots).map((line) => [line.root, line.changed, line.text]), [
    ["api", true, "Pushes scv/t1 to the remote origin of /code/api, with a draft pull request into main."],
    ["notes", false, "Not pushed: a folder. Its files are changed in place in /home/me/notes."],
  ]);
  assert.equal(pushIntro({ ...task, commit: "" }), "Every check passed. Approving pushes scv/t1 to origin in api and opens a draft pull request in each that lists the contract and the check results.");
  assert.equal(inPlaceText(["notes"]), "The folder notes was changed in place. Nothing in it is pushed.");
  assert.equal(planStartText(roots.slice(1)), "Approving creates these tasks and starts every one that is ready. They change the files of the folder in place, several at a time, and nothing is pushed.");
  assert.equal(planStartText(roots.slice(0, 1)), "Approving creates these tasks and starts every one that is ready. Each runs in its own git worktree, so the team's work stays off your current branch.");
  assert.equal(startPlaceText(roots.slice(0, 1)), "The persona works in its own git worktree of the project, on its own branch, so its work stays off your current branch.");
  assert.equal(startPlaceText(roots.slice(1)), "The persona changes the folder's files in place. Other tasks of the project may work there at the same time.");
  assert.ok(startPlaceText(roots).endsWith("and changes the folders in place."));
  assert.equal(inPlaceText(["notes", "plans"]), "The folders notes and plans were changed in place. Nothing in them is pushed.");
  assert.equal(homeLabel(projectAt("p", "Notes", ...roots.slice(1))), "Folder");
  assert.equal(homeLabel(projectAt("p", "Demo", ...roots)), "main");
  assert.ok(autoPushText(roots).includes("The branch and the draft pull request always wait for your approval."));
  assert.equal(autoPushText(roots.slice(1)), "It never pushes: a folder has nothing to push. The first plan of a project and a plan made again after you send one back always wait for you.");
});

test("the feed line counts the draft pull requests that were opened", () => {
  assert.equal(pushedFeedText([]), "Finished in place, with nothing to push");
  assert.equal(pushedFeedText([landing("api", "")]), "Pushed");
  assert.equal(pushedFeedText([landing("api", "https://x/1"), landing("web", "")]), "Pushed with a draft pull request");
  assert.equal(pushedFeedText([landing("api", "https://x/1"), landing("web", "https://x/2")]), "Pushed with 2 draft pull requests");
});

test("a folder's name is the last part of its path, whatever the separators", () => {
  assert.equal(folderName("/Users/me/notes-app/"), "notes-app");
  assert.equal(folderName("C:\\code\\demo"), "demo");
  assert.equal(folderName("  demo  "), "demo");
  assert.equal(folderName("/"), "");
  assert.equal(folderName(""), "");
});
