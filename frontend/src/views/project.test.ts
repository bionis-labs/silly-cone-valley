import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { boardOf, projectAt, rootAt } from "../testing/floorkit.ts";
import { confirmationWire, parked } from "../testing/confirmkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountProject } from "./project.ts";

const page = installPage();

test("a save that turns the switch off says how many holds the engine ended, from the engine's answer", async () => {
  const board = boardOf([]);
  const off = { ...board.projects[0], auto_approval: { ...board.projects[0].auto_approval, on: false } };
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { result: { ...off, ended_holds: 2 } } }),
    "/api/v1/snapshot/board": () => ({ status: 200, body: { ...board, projects: [off] } }),
  });
  const store = new Store();
  store.board = board;
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const stop = mountProject(host as unknown as HTMLElement, store, "p");
  const field = (id: string) => host.byId(id) as unknown as { checked: boolean; value: string };
  field("auto-on").checked = false;
  for (const kind of ["code", "document"]) Object.assign(field(`auto-kind-${kind}`), { value: kind, checked: true });

  host.find("form").at(-1)!.fire("submit");
  await page.settle();
  await new Promise((resolve) => setTimeout(resolve, 60));

  assert.deepEqual(JSON.parse(page.commands()[0].body).payload.on, false);
  assert.equal(page.region.textContent, "Saved. Off. Every plan waits for you. The 2 plans that were about to start wait for you too.");
  stop();
});

test("the hold field shows the project's hold, sends the owner's seconds and names a bad value in place", async () => {
  const board = boardOf([]);
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { result: { ...board.projects[0], ended_holds: 0 } } }),
    "/api/v1/snapshot/board": () => ({ status: 200, body: board }),
  });
  const store = new Store();
  store.board = board;
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const stop = mountProject(host as unknown as HTMLElement, store, "p");
  const hold = host.byId("auto-hold") as unknown as { value: string; getAttribute(name: string): string | null };
  assert.equal(hold.value, "30");
  for (const kind of ["code", "document"]) Object.assign(host.byId(`auto-kind-${kind}`)!, { value: kind, checked: true });

  hold.value = "4000";
  host.find("form").at(-1)!.fire("submit");
  await page.settle();
  assert.equal(page.commands().length, 0);
  assert.equal(host.byId("auto-problem")!.textContent, "Enter a whole number of seconds from 0 to 3600.");
  assert.equal(hold.getAttribute("aria-invalid"), "true");

  hold.value = "0";
  host.find("form").at(-1)!.fire("submit");
  await page.settle();
  await new Promise((resolve) => setTimeout(resolve, 60));
  assert.equal(JSON.parse(page.commands()[0].body).payload.hold_seconds, 0);
  stop();
});

test("a project whose home is a folder neither lists nor offers research for auto-approval, and its save leaves research out", async () => {
  const board = boardOf([]);
  const notes = { ...board.projects[0], roots: [{ ...rootAt("/home/me/notes", "", "notes"), kind: "folder" as const }] };
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { result: { ...notes, ended_holds: 0 } } }),
    "/api/v1/snapshot/board": () => ({ status: 200, body: { ...board, projects: [notes] } }),
  });
  const store = new Store();
  store.board = { ...board, projects: [notes] };
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const stop = mountProject(host as unknown as HTMLElement, store, "p");
  const box = (kind: string) => host.byId(`auto-kind-${kind}`)!;

  assert.ok(!host.byId("auto-summary")!.textContent.includes("research"));
  assert.equal(host.find("label").find((label) => label.getAttribute("for") === "auto-kind-research")!.hidden, true);
  for (const kind of ["code", "document", "research"]) Object.assign(box(kind), { value: kind, checked: true });
  host.find("form").at(-1)!.fire("submit");
  await page.settle();
  await new Promise((resolve) => setTimeout(resolve, 60));
  assert.deepEqual(JSON.parse(page.commands()[0].body).payload.kinds, ["code", "document"]);
  stop();
});

type Answer = () => { status: number; body: unknown };

const lastSent = () => JSON.parse(page.commands().at(-1)!.body) as { type: string; payload: Record<string, unknown> };
const later = () => new Promise((resolve) => setTimeout(resolve, 40));

const twoRoots = () => projectAt("p", "Demo", rootAt("/r", "main", "r"), rootAt("/w", "main", "web"));

function openRoots(project = twoRoots(), commands: Answer = () => ({ status: 200, body: { accepted: true, result: project } })) {
  const board = { ...boardOf([]), projects: [project] };
  page.reset({
    "/api/v1/snapshot/board": () => ({ status: 200, body: board }),
    "/api/v1/commands": commands,
  });
  const store = new Store();
  store.setCapabilities(["project.set_auto_approval", "project.root_add", "project.root_remove", "project.root_set"]);
  store.board = board;
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const stop = mountProject(host as unknown as HTMLElement, store, "p");
  return { host, stop };
}

const refused = (message: string): Answer => () => ({ status: 409, body: { error: { code: "conflict", message } } });
const started = "tasks of this project have started; wait until they are done or cancelled.";

test("the Repositories section lists every root under its name, marks the home one, and gives each its own branch and remove", () => {
  const { host, stop } = openRoots();
  const items = host.find("li").filter((node) => node.className === "root-item");
  assert.deepEqual(items.map((item) => item.find("h3")[0].textContent), ["r", "web"]);
  assert.deepEqual(items.map((item) => item.find("span").find((node) => node.textContent === "Home")!.hidden), [false, true]);
  assert.equal(host.byId("root-r-remove")!.hidden, true, "the home repository cannot be removed");
  assert.equal(host.byId("root-web-remove")!.hidden, false);
  assert.equal(host.byId("root-web-remove")!.getAttribute("aria-label"), "Remove the repository web");
  assert.deepEqual(["r", "web"].map((id) => host.byId(`root-${id}-branch`)!.value), ["main", "main"]);
  assert.deepEqual([host.byId("project-home")!.textContent, host.byId("project-branch")!.textContent, host.byId("project-roots-count")!.textContent], ["/r", "main", "2"]);
  assert.equal(host.byId("project-roots-count")!.parent!.find("dt")[0].textContent, "Repositories");
  assert.equal(host.byId("project-auto-status")!.textContent, "On");
  assert.equal(host.find("h1")[0].getAttribute("title"), "Demo");
  assert.equal(host.find("aside")[0].getAttribute("aria-label"), "About this project");
  stop();
});

test("a folder root shows a Folder chip and no branch", () => {
  const notes = { ...rootAt("/home/me/notes", "", "notes"), kind: "folder" as const };
  const { host, stop } = openRoots(projectAt("p", "Demo", rootAt("/r", "main", "r"), notes));
  const item = host.find("li").filter((node) => node.className === "root-item")[1];
  assert.equal(host.byId("roots-title")!.textContent, "Repositories and folders");
  assert.equal(item.find("span").find((node) => node.textContent === "Folder")!.hidden, false);
  assert.notEqual(host.byId("root-notes-branch")!.closest("[hidden]"), null, "a folder has no branch to change");
  assert.equal(host.byId("root-notes-remove")!.getAttribute("aria-label"), "Remove the folder notes");
  assert.equal(host.byId("project-roots-count")!.parent!.find("dt")[0].textContent, "Repositories and folders");
  assert.equal(host.byId("project-roots-count")!.textContent, "2");
  stop();
});

test("Change branch sends project.root_set for that root and says so, and a refusal stays beside the field", async () => {
  const { host, stop } = openRoots();
  const branch = host.byId("root-web-branch")!;
  const form = host.find("form").find((node) => node.className === "root-branch" && node.find("input").includes(branch))!;
  branch.value = " dev ";
  form.fire("submit");
  await page.settle();
  assert.deepEqual(lastSent(), { type: "project.root_set", payload: { project_id: "p", root: "web", branch: "dev" } });
  assert.equal(page.region.textContent, "The repository web now starts tasks from dev.");

  page.answers["/api/v1/commands"] = refused(started);
  branch.value = "next";
  form.fire("submit");
  await page.settle();
  const problem = host.byId("root-web-branch-problem")!;
  assert.equal(problem.hidden, false);
  assert.equal(problem.textContent, started);
  assert.ok((branch.getAttribute("aria-describedby") ?? "").includes(problem.id));
  stop();
});

test("Remove sends project.root_remove, says so and moves focus to the section's heading, and a refusal stays beside the button", async () => {
  const { host, stop } = openRoots(twoRoots(), refused(started));
  host.byId("root-web-remove")!.fire("click");
  await page.settle();
  assert.deepEqual(lastSent(), { type: "project.root_remove", payload: { project_id: "p", root: "web" } });
  const problem = host.byId("root-web-remove-problem")!;
  assert.equal(problem.hidden, false);
  assert.equal(problem.textContent, started);

  const one = projectAt("p", "Demo", rootAt("/r", "main", "r"));
  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { accepted: true, result: one } });
  page.answers["/api/v1/snapshot/board"] = () => ({ status: 200, body: { ...boardOf([]), projects: [one] } });
  host.byId("root-web-remove")!.fire("click");
  await page.settle();
  await later();
  assert.equal(page.region.textContent, "Removed the repository web from the project.");
  assert.equal(page.fake.activeElement, host.byId("roots-title"));
  assert.equal(host.byId("root-web-remove"), null, "the removed root is gone from the list");
  stop();
});

test("Add repository sends project.root_add with the folder, the branch and the name, and announces the new root", async () => {
  const three = projectAt("p", "Demo", ...twoRoots().roots, rootAt("/d", "main", "docs"));
  const { host, stop } = openRoots(twoRoots(), () => ({ status: 200, body: { accepted: true, result: three } }));
  const add = host.find("form").find((node) => node.className === "root-add")!;
  const [repository, branch, name] = add.find("input").filter((node) => node.getAttribute("type") !== "radio");
  repository.value = "/d";
  branch.value = "main";
  name.value = "docs";

  add.fire("submit");
  await page.settle();

  assert.deepEqual(lastSent(), { type: "project.root_add", payload: { project_id: "p", root: "docs", repository: "/d", branch: "main" } });
  assert.equal(page.region.textContent, "Added the repository docs.");
  assert.equal(repository.value, "", "the form is cleared for the next one");
  stop();
});

test("the project page links its tasks on the Tasks page, filtered to the project", () => {
  const board = boardOf([]);
  page.reset({});
  const store = new Store();
  store.board = board;
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const stop = mountProject(host as unknown as HTMLElement, store, "p");

  assert.ok(host.find("a").some((link) => link.textContent === "Tasks" && link.getAttribute("href") === "#/tasks?project=p"));
  stop();
});
