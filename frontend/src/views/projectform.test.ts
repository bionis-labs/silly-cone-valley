import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { projectAt, rootAt } from "../testing/floorkit.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createProjectForm } from "./projectform.ts";

const page = installPage();

const board: Board = { as_of_seq: 1, projects: [], tasks: [] };
const added = projectAt("p1", "Demo", rootAt("/Users/me/demo", "main", "demo"));

type World = { result?: unknown; refusal?: string; rootRefusal?: string };

function open(world: World = {}) {
  page.reset({
    "/api/v1/snapshot/board": () => ({ status: 200, body: board }),
    "/api/v1/commands": () => {
      const refusal = JSON.parse(page.commands().at(-1)!.body).type === "project.root_add" ? world.rootRefusal : world.refusal;
      return refusal === undefined
        ? { status: 200, body: { accepted: true, result: world.result ?? added } }
        : { status: 400, body: { error: { code: "invalid", message: `invalid: ${refusal}` } } };
    },
  });
  const store = new Store();
  store.setCapabilities(["project.add", "project.root_add"]);
  const form = createProjectForm(store, () => {}, true);
  form.render();
  const host = form.form as unknown as TestElement;
  const name = host.find("input").find((node) => node.id === "project-name")!;
  const [repository] = field(host, "repository");
  const [branch] = field(host, "branch");
  branch.value = "main";
  return { form, host, name, repository, branch };
}

const sent = () => JSON.parse(page.commands().at(-1)!.body) as { type: string; payload: Record<string, unknown> };
const field = (host: TestElement, suffix: string) => host.find("input").filter((node) => node.id.endsWith(`-${suffix}`));
const blockLegends = (host: TestElement) => host.find("fieldset").filter((node) => node.className === "root-block").map((node) => node.find("legend")[0].textContent);
const button = (host: TestElement, label: string) => host.find("button").find((node) => node.textContent === label);
const alerts = (host: TestElement) => host.find("p").filter((node) => node.getAttribute("role") === "alert" && node.textContent !== "").map((node) => node.textContent);

function typed(world: World = {}, repo = "/Users/me/demo") {
  const form = open(world);
  form.name.value = "Demo";
  form.repository.value = repo;
  return form;
}

test("Add project sends the name, the folder and the branch, and nothing else", async () => {
  const { host } = typed();
  host.fire("submit");
  await page.settle();
  assert.deepEqual(sent(), { type: "project.add", payload: { name: "Demo", repository: "/Users/me/demo", base_branch: "main" } });
  assert.equal(page.region.textContent, "Added Demo.");
});

test("a project with no name takes the folder's name, which the field shows while it is empty", async () => {
  const form = open();
  form.repository.value = "/Users/me/notes-app/";
  form.repository.fire("input");
  assert.equal((form.name as unknown as { placeholder: string }).placeholder, "notes-app");
  assert.equal(form.name.getAttribute("required"), null, "the name is optional");
  form.host.fire("submit");
  await page.settle();
  assert.deepEqual(sent(), { type: "project.add", payload: { name: "notes-app", repository: "/Users/me/notes-app/", base_branch: "main" } });
});

test("Add project is the one primary action and Add another is quiet", () => {
  const { host } = open();
  assert.deepEqual(host.find("button").filter((node) => node.className.split(" ").includes("primary")).map((node) => node.textContent), ["Add project"]);
  assert.equal(button(host, "Add another repository or folder")!.className, "quiet");
  assert.equal(host.find("fieldset").find((node) => node.className === "choices seg")!.find("legend")[0].textContent, "What it is");
});

test("the engine's refusal after Add project still shows in the form's own alert", async () => {
  const sentence = "/Users/me/demo is not a git repository. Choose the top folder of a repository.";
  const { host } = typed({ refusal: sentence });
  host.fire("submit");
  await page.settle();
  assert.ok(alerts(host).includes(sentence));
  const add = button(host, "Add project")!;
  assert.equal(add.getAttribute("aria-describedby"), "project-problem");
});

async function secondRoot(host: TestElement, repo = "/Users/me/web") {
  button(host, "Add another repository or folder")!.fire("click");
  const repositories = field(host, "repository");
  field(host, "branch")[1].value = "main";
  repositories[1].value = repo;
  return repositories[1];
}

test("Add another repository or folder adds a second block with its own folder, branch and name, and focuses its folder", async () => {
  const { host } = typed();
  const added = await secondRoot(host);
  const legends = blockLegends(host);
  assert.deepEqual(legends, ["Home repository", "Repository 2"]);
  assert.equal(field(host, "repository").length, 2);
  assert.deepEqual(field(host, "root").map((node) => node.closest("[hidden]")), [null, null], "with two repositories each one can be named");
  assert.equal(added.id.endsWith("-repository"), true);
  const remove = host.find("button").find((node) => node.getAttribute("aria-label") === "Remove repository 2")!;
  remove.fire("click");
  assert.deepEqual(blockLegends(host), ["Repository"]);
  assert.equal(page.fake.activeElement, button(host, "Add another repository or folder"));
});

test("Add project sends project.add for the home repository and then project.root_add for each other one, with their names", async () => {
  const { host } = typed();
  await secondRoot(host);
  const names = field(host, "root");
  names[0].value = "api";
  names[1].value = "web";

  host.fire("submit");
  await page.settle();

  const bodies = page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });
  assert.deepEqual(bodies.map((body) => body.type), ["project.add", "project.root_add"]);
  assert.deepEqual(bodies[0].payload, { name: "Demo", root: "api", repository: "/Users/me/demo", base_branch: "main" });
  assert.deepEqual(bodies[1].payload, { project_id: "p1", root: "web", repository: "/Users/me/web", branch: "main" });
  assert.equal(page.region.textContent, "Added Demo.");
  assert.deepEqual(blockLegends(host), ["Repository"], "the form is back to one repository");
});

test("a folder root has no branch, and Add project sends it as a folder", async () => {
  const { host, name, repository, branch } = open();
  const folder = field(host, "folder-kind")[0];
  folder.checked = true;
  folder.fire("change");
  assert.notEqual(branch.closest("[hidden]"), null, "a folder has no branch");
  assert.deepEqual(host.find("label").filter((node) => node.getAttribute("for") === repository.id).map((node) => node.textContent), ["Folder"]);
  assert.deepEqual(blockLegends(host), ["Folder"]);
  name.value = "Notes";
  repository.value = "/Users/me/notes";

  host.fire("submit");
  await page.settle();

  assert.deepEqual(sent(), { type: "project.add", payload: { name: "Notes", kind: "folder", repository: "/Users/me/notes", base_branch: "" } });
});

test("a second block left empty is named and nothing is sent", async () => {
  const { host } = typed();
  button(host, "Add another repository or folder")!.fire("click");
  host.fire("submit");
  await page.settle();
  assert.equal(page.commands().length, 0);
  assert.ok(alerts(host).includes("Enter the repository folder, or remove this repository."));
  assert.equal(page.fake.activeElement, field(host, "repository")[1]);
});

test("a repository the engine refuses after the project was added keeps the project and says which one to add on the project's page", async () => {
  const refusal = "the project already has a root named demo. Give this one another name.";
  const { host } = typed({ rootRefusal: refusal });
  await secondRoot(host, "/Users/me/other/demo");

  host.fire("submit");
  await page.settle();

  const sentence = `The repository /Users/me/other/demo was not added: ${refusal}`;
  assert.equal(page.region.textContent, `Added Demo. ${sentence}`);
  const note = host.find("p").find((node) => node.id === "project-added-note")!;
  assert.equal(note.hidden, false);
  assert.ok(note.textContent.startsWith(sentence));
  assert.equal(note.find("a")[0].getAttribute("href"), "#/projects/p1");
  assert.equal(alerts(host).length, 0, "the project itself was added, so the form shows no error");
});

test("Add another repository or folder is off without the engine's root command", () => {
  page.reset({});
  const store = new Store();
  store.setCapabilities(["project.add"]);
  const only = createProjectForm(store, () => {}, true);
  only.render();
  assert.equal(button(only.form as unknown as TestElement, "Add another repository or folder")!.disabled, true);
});
