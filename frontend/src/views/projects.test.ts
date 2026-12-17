import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { boardOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountProjects } from "./projects.ts";

const page = installPage();
const { fake } = page;

function open(withProjects: boolean) {
  page.reset({});
  const store = new Store();
  store.setCapabilities(["project.add", "project.root_add"]);
  const board = boardOf([]);
  store.board = withProjects ? board : { ...board, projects: [] };
  store.goals = [];
  const host = new TestElement("section", fake);
  const stop = mountProjects(host as unknown as HTMLElement, store);
  return { host, stop };
}

const part = (host: TestElement, id: string) => host.byId(id)!;

test("the list comes first and Add a project is a button in the page head that opens the form in a dialog", () => {
  const { host, stop } = open(true);
  const order = host.children.filter((child): child is TestElement => child instanceof TestElement).map((child) => child.tag);

  assert.equal(order[0], "header");
  assert.equal(part(host, "projects-add").parent!.className, "page-actions");
  assert.ok(order.indexOf("ul") > 0 && order.indexOf("ul") < order.indexOf("dialog"));
  assert.equal(part(host, "project-dialog").open, false);
  assert.equal(part(host, "projects-add-empty")!.parent!.hidden, true);

  part(host, "projects-add").fire("click");

  assert.equal(part(host, "project-dialog").open, true);
  assert.equal(part(host, "project-dialog").getAttribute("aria-labelledby"), "project-dialog-title");
  assert.equal(host.find("h2").some((node) => node.textContent === "Add a project"), true);
  stop();
});

test("with no projects an empty state offers the same button, and the list stays hidden", () => {
  const { host, stop } = open(false);
  const empty = host.find("div").find((node) => node.className.includes("empty-state"))!;

  assert.equal(empty.hidden, false);
  assert.ok(empty.textContent.includes("No projects yet"));
  assert.equal(host.find("ul").find((node) => node.getAttribute("aria-label") === "Projects")!.hidden, true);

  part(host, "projects-add-empty").fire("click");
  assert.equal(part(host, "project-dialog").open, true);
  stop();
});

test("a project row sets only its path and its number in the monospace face, and the prose stays in the body face", () => {
  const { host, stop } = open(true);

  const meta = host.find("span").filter((node) => node.className === "row-meta");
  assert.equal(meta.length >= 2, true);
  assert.equal(meta.every((node) => !node.className.includes("mono")), true);
  const facts = meta[meta.length - 1]!;
  assert.deepEqual(facts.children.filter((node) => node instanceof TestElement && node.className === "mono").map((node) => (node as TestElement).tag), ["code", "span"]);
  assert.match(facts.textContent, / open (task|tasks)$/);
  stop();
});
