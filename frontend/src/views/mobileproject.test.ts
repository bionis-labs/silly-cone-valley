import assert from "node:assert/strict";
import { test } from "node:test";

import type { Project } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, projectAt, rootAt, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileNewProject } from "./mobilenew.ts";
import { createMobileProject } from "./mobileproject.ts";
import { createMobileProjects } from "./mobileprojects.ts";

const page = installPage();
const place = () => (globalThis as unknown as { window: { location: { hash: string } } }).window.location;
const every = ["project.add", "project.root_add", "project.root_remove", "project.root_set", "project.set_auto_approval"];
const shop = projectAt("p", "Shop", rootAt("/r/shop-api", "main", "shop-api"), rootAt("/r/shop-web", "main", "shop-web"));

type World = { projects?: Project[]; can?: string[]; result?: unknown; refuse?: string; reason?: string };
type Control = TestElement & { value: string; disabled: boolean };

function storeWith({ projects = [shop], can = every, result = shop, refuse = "", reason = "" }: World = {}) {
  const board = { ...boardOf([]), projects };
  page.reset({
    "/api/v1/snapshot/board": () => ({ status: 200, body: board }),
    "/api/v1/commands": () => (sent().at(-1)!.type === refuse ? { status: 400, body: { error: { code: "invalid", message: `invalid: ${reason}` } } } : { status: 200, body: { accepted: true, result } }),
  });
  place().hash = "";
  const store = new Store();
  store.setCapabilities(can);
  store.setPersonas(team("erlich\tErlich\thost"));
  store.load(deskOf([]), null, { board, usage: {} as never, goals: [] });
  return store;
}

const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });
const nodeOf = (view: { node: HTMLElement }) => view.node as unknown as TestElement;
const ending = (node: TestElement, suffix: string) => node.find("input").filter((input) => input.id.endsWith(suffix)) as Control[];
const alerts = (node: TestElement) => node.find("p").filter((line) => line.getAttribute("role") === "alert" && !line.hidden).map((line) => line.textContent);

function newProject(world: World = {}) {
  const view = createMobileNewProject(storeWith(world));
  view.render();
  const node = nodeOf(view);
  ending(node, "-repository")[0]!.value = "/r/shop-api";
  ending(node, "-branch")[0]!.value = "main";
  return node;
}

function openProject(world: World = {}, id = "p") {
  const view = createMobileProject(storeWith(world), id);
  view.render();
  return nodeOf(view);
}

test("the Projects screen opens a project from its row and the add form from its button, which is off when the Remote does not offer it", () => {
  const screen = createMobileProjects(storeWith());
  screen.render();
  const node = nodeOf(screen);
  assert.deepEqual(node.find("a").filter((link) => link.className === "work-row").map((link) => link.getAttribute("href")), ["#/project/p"]);
  const add = node.byId("mobile-project-new") as Control;
  assert.equal(add.disabled, false);
  add.fire("click");
  assert.equal(place().hash, "#/new/project");
  const locked = createMobileProjects(storeWith({ can: [] }));
  locked.render();
  assert.equal((nodeOf(locked).byId("mobile-project-new") as Control).disabled, true);
});

test("adding a project from the phone sends it and opens the project", async () => {
  const node = newProject();
  assert.equal(node.find("h1")[0]!.textContent, "Add a project");
  node.find("form")[0]!.fire("submit");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "project.add", payload: { name: "shop-api", repository: "/r/shop-api", base_branch: "main" } }]);
  assert.equal(place().hash, "#/project/p");
});

test("a refused project stays on the form with the reason", async () => {
  const node = newProject({ refuse: "project.add", reason: "/r/shop-api is not a git repository." });
  node.find("form")[0]!.fire("submit");
  await page.settle();
  assert.deepEqual(alerts(node), ["/r/shop-api is not a git repository."]);
  assert.equal(place().hash, "");
});

test("a second repository the Remote refuses keeps the form open, with the reason and a link to the phone's page of the project", async () => {
  const node = newProject({ refuse: "project.root_add", reason: "/r/shop-web is not a git repository." });
  node.byId("project-root-another")!.fire("click");
  ending(node, "-repository")[1]!.value = "/r/shop-web";
  node.find("form")[0]!.fire("submit");
  await page.settle();
  assert.equal(place().hash, "");
  const note = node.byId("project-added-note")!;
  assert.ok(note.textContent.includes("/r/shop-web is not a git repository."));
  assert.equal(note.find("a")[0]!.getAttribute("href"), "#/project/p");
});

test("a project's page shows its name and repositories, and changes a branch, adds and removes a repository", async () => {
  const node = openProject();
  assert.equal(node.find("h1")[0]!.textContent, "Shop");
  assert.deepEqual(node.find("h3").map((title) => title.textContent).slice(0, 2), ["shop-api", "shop-web"]);
  const [, web] = node.find("form").filter((form) => form.className === "root-branch");
  (node.byId("root-shop-web-branch") as Control).value = "develop";
  web!.fire("submit");
  await page.settle();
  ending(node, "-repository")[0]!.value = "/r/shop-docs";
  node.find("form").find((form) => form.className === "root-add")!.fire("submit");
  await page.settle();
  node.byId("root-shop-web-remove")!.fire("click");
  await page.settle();
  assert.deepEqual(sent().map((call) => call.type), ["project.root_set", "project.root_add", "project.root_remove"]);
  assert.equal(sent()[0]!.payload.branch, "develop");
  assert.equal(sent()[1]!.payload.repository, "/r/shop-docs");
  assert.equal(node.byId("root-shop-api-remove")!.hidden, true);
});

test("the add form on a project's page is closed until its button opens it, Cancel empties and closes it, and an add closes it", async () => {
  const node = openProject();
  const open = node.byId("root-add-open")!;
  const form = node.find("form").find((item) => item.className === "root-add")!;
  const shown = () => ({ button: !open.hidden, form: !form.hidden });
  assert.deepEqual(shown(), { button: true, form: false });
  open.fire("click");
  assert.deepEqual(shown(), { button: false, form: true });
  ending(node, "-repository")[0]!.value = "/r/shop-docs";
  form.find("button").find((button) => button.textContent === "Cancel")!.fire("click");
  assert.deepEqual(shown(), { button: true, form: false });
  assert.equal(ending(node, "-repository")[0]!.value, "");
  assert.deepEqual(sent(), []);
  open.fire("click");
  ending(node, "-repository")[0]!.value = "/r/shop-docs";
  form.fire("submit");
  await page.settle();
  assert.deepEqual(sent().map((call) => call.type), ["project.root_add"]);
  assert.deepEqual(shown(), { button: true, form: false });
});

test("a refused repository keeps the add form open with the reason", async () => {
  const node = openProject({ refuse: "project.root_add", reason: "/r/shop-docs is not a git repository." });
  const form = node.find("form").find((item) => item.className === "root-add")!;
  node.byId("root-add-open")!.fire("click");
  ending(node, "-repository")[0]!.value = "/r/shop-docs";
  form.fire("submit");
  await page.settle();
  assert.equal(form.hidden, false);
  assert.deepEqual(alerts(node), ["/r/shop-docs is not a git repository."]);
});

test("a project's page saves the auto-approval limits, and its last check links to the phone's goal", async () => {
  const checked: Project = { ...shop, last_check: { goal_id: "g1", brief: "Add a cart", state: "running", qualified: true, reason: "", held: false, approved_by: "engine" } };
  const node = openProject({ projects: [checked], result: { ...checked, ended_holds: 0 } });
  for (const kind of ["code", "document", "research"]) Object.assign(node.byId(`auto-kind-${kind}`)!, { value: kind, checked: true });
  (node.byId("auto-max-items") as Control).value = "5";
  (node.byId("auto-hold") as Control).value = "0";
  node.find("form").find((form) => form.className.includes("auto-approval"))!.fire("submit");
  await page.settle();
  assert.equal(sent()[0]!.type, "project.set_auto_approval");
  assert.ok(JSON.stringify(sent()[0]!.payload).includes('"max_items":5'));
  assert.equal(node.byId("auto-last")!.find("a")[0]!.getAttribute("href"), "#/goal/g1");
});

test("a project that is not on the Remote says so", () => {
  const node = openProject({}, "other");
  assert.ok(node.textContent.includes("This project is gone."));
  assert.equal(node.find("div").find((part) => part.className === "mobile-project")!.hidden, true);
});
