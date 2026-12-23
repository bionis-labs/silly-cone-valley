import assert from "node:assert/strict";
import { test } from "node:test";

import type { BulkResult, BulkReview } from "../skillsmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { library } from "../testing/skillskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountSkills } from "./skills.ts";

const page = installPage();
const { fake, region } = page;

type Control = TestElement & { value: string; disabled: boolean; max: number };
type Answer = { status: number; body: unknown };

const all = ["skill.preview", "skill.install", "skill.preview_recommended", "skill.install_recommended", "skill.remove", "persona.set_skill"];
const item = (name: string, extra: Record<string, unknown> = {}) => ({ name, description: `Use when ${name} applies.`, source: "acme/skills", path: name, commit: "c".repeat(40), hash: `${name}-hash`, size: 2048, skipped: [], roles: ["builder"], ...extra });
const review = (extra: Partial<BulkReview> = {}): BulkReview => ({ items: [item("ponytail"), item("tdd")], failed: [], left: [], size: 4096, ...extra });

const server = { command: (_body: { type: string; payload: Record<string, unknown> }): Answer => ({ status: 200, body: { accepted: true, result: {} } }), progress: { phase: "idle", done: 0, total: 0 } };

function open(capabilities = all) {
  server.command = () => ({ status: 200, body: { accepted: true, result: review() } });
  server.progress = { phase: "idle", done: 0, total: 0 };
  page.reset({
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }),
    "/api/v1/snapshot/skills/bulk": () => ({ status: 200, body: server.progress }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: library() }),
    "/api/v1/commands": () => server.command(JSON.parse(page.commands().at(-1)!.body)),
  });
  const store = new Store();
  store.setPersonas(team("dinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer"));
  store.setCapabilities(capabilities);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountSkills(host as unknown as HTMLElement, store);
  return { host, stop };
}

const part = (host: TestElement, id: string) => host.byId(id) as Control;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });
const buttonOf = (node: TestElement, text: string) => node.find("button").find((button) => button.textContent === text);

test("one control offers the roles on the floor now and all 11 roles", async () => {
  const { host, stop } = open();
  await page.settle();

  const options = part(host, "skills-bulk-scope").find("option").map((node) => node.textContent);
  assert.deepEqual(options, ["Roles on the floor now (2)", "All 11 roles"]);
  assert.equal(part(host, "skills-bulk-start").textContent, "Install all recommended");
  stop();
});

test("the roles to install for and the Library heading stand while the skills load", async () => {
  const { host, stop } = open();

  assert.deepEqual(part(host, "skills-bulk-scope").find("option").map((node) => node.textContent), ["Roles on the floor now (2)", "All 11 roles"]);
  assert.equal(part(host, "skills-library-title").parentElement?.hidden, false);
  await page.settle();
  stop();
});

test("the control is off when the engine cannot preview recommended skills", async () => {
  const { host, stop } = open(["skill.preview"]);
  await page.settle();

  assert.equal(part(host, "skills-bulk-start").disabled, true);
  stop();
});

test("Install all recommended reads first, shows one combined review and installs nothing", async () => {
  const { host, stop } = open();
  await page.settle();

  part(host, "skills-bulk-start").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "skill.preview_recommended", payload: { scope: "floor" } }]);
  const dialog = part(host, "skill-bulk-dialog");
  assert.match(dialog.textContent, /Review before you install/);
  assert.match(dialog.textContent, /2 skills from 1 repository, 4\.0 KB|2 skills from 1 repository, 4 KB in all\./);
  assert.match(part(host, "skill-bulk-dialog-item-ponytail").textContent, /acme\/skills@ccccccc/);
  assert.equal(buttonOf(dialog, "Install 2 skills")?.disabled, false);
  assert.match(region.textContent, /Nothing is installed yet/);
  stop();
});

test("the all scope and the failures of the review are sent and shown", async () => {
  const { host, stop } = open();
  server.command = () => ({ status: 200, body: { accepted: true, result: review({ failed: [{ name: "grilling", reason: "GitHub has no acme/skills at that commit." }], left: [{ name: "x", reason: "already in the library" }] }) } });
  await page.settle();
  const scope = part(host, "skills-bulk-scope");
  scope.value = "all";
  scope.fire("change");

  part(host, "skills-bulk-start").fire("click");
  await page.settle();

  assert.deepEqual(sent()[0].payload, { scope: "all" });
  const dialog = part(host, "skill-bulk-dialog");
  assert.match(part(host, "skill-bulk-dialog-failed").textContent, /grilling[\s\S]*GitHub has no acme\/skills at that commit\./);
  assert.match(dialog.textContent, /Not part of this install \(1\)/);
  stop();
});

test("Install sends exactly the reviewed hashes once and summarises installed, already there and failed", async () => {
  const { host, stop } = open();
  await page.settle();
  part(host, "skills-bulk-start").fire("click");
  await page.settle();
  const done: BulkResult = { installed: ["ponytail"], already: [], failed: [{ name: "tdd", reason: "what is at that source is not what you reviewed, so nothing was installed. Review it again" }] };
  server.command = () => ({ status: 200, body: { accepted: true, result: done } });

  part(host, "skill-bulk-dialog-install").fire("click");
  await page.settle();

  assert.deepEqual(sent().at(-1), { type: "skill.install_recommended", payload: { scope: "floor", hashes: { ponytail: "ponytail-hash", tdd: "tdd-hash" } } });
  const dialog = part(host, "skill-bulk-dialog");
  assert.match(dialog.textContent, /Installed 1, 1 failed\./);
  assert.match(part(host, "skill-bulk-dialog-failed").textContent, /not what you reviewed/);
  assert.equal(region.textContent, "Installed 1, 1 failed.");
  stop();
});

test("Install the whole catalogue reads the catalogue, names it, and installs the reviewed hashes", async () => {
  const { host, stop } = open();
  await page.settle();
  assert.equal(part(host, "skills-bulk-catalogue").textContent, "Install the whole catalogue");

  part(host, "skills-bulk-catalogue").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "skill.preview_recommended", payload: { scope: "catalogue" } }]);
  const dialog = part(host, "skill-bulk-dialog");
  assert.match(dialog.textContent, /Review before you install/);
  assert.match(region.textContent, /Nothing is installed yet/);
  server.command = () => ({ status: 200, body: { accepted: true, result: { installed: ["ponytail", "tdd"], already: [], failed: [] } } });

  part(host, "skill-bulk-dialog-install").fire("click");
  await page.settle();

  assert.deepEqual(sent().at(-1), { type: "skill.install_recommended", payload: { scope: "catalogue", hashes: { ponytail: "ponytail-hash", tdd: "tdd-hash" } } });
  assert.match(dialog.textContent, /Installed 2\./);
  stop();
});

test("the catalogue dialog says catalogue, not recommended, when nothing can be read or installed", async () => {
  const { host, stop } = open();
  server.command = () => ({ status: 200, body: { accepted: true, result: review({ items: [], size: 0, failed: [{ name: "design-taste-frontend", reason: "too big" }] }) } });
  await page.settle();

  part(host, "skills-bulk-catalogue").fire("click");
  await page.settle();

  assert.match(part(host, "skill-bulk-dialog").textContent, /None of the catalogue skills could be read\./);
  assert.doesNotMatch(part(host, "skill-bulk-dialog").textContent, /recommended/);
  stop();
});

test("both install buttons are off when the engine cannot preview", async () => {
  const { host, stop } = open(["skill.preview"]);
  await page.settle();

  assert.equal(part(host, "skills-bulk-catalogue").disabled, true);
  stop();
});

test("a review with nothing to install says so and offers no Install", async () => {
  const { host, stop } = open();
  server.command = () => ({ status: 200, body: { accepted: true, result: review({ items: [], size: 0, left: [{ name: "ponytail", reason: "already in the library" }] }) } });
  await page.settle();

  part(host, "skills-bulk-start").fire("click");
  await page.settle();

  const dialog = part(host, "skill-bulk-dialog");
  assert.match(dialog.textContent, /Nothing to install/);
  assert.equal(buttonOf(dialog, "Install 0 skills"), undefined);
  stop();
});

test("a refused review shows the engine's sentence", async () => {
  const { host, stop } = open();
  server.command = () => ({ status: 409, body: { error: { code: "conflict", message: "another bulk install is already running. Wait for it to finish" } } });
  await page.settle();

  part(host, "skills-bulk-start").fire("click");
  await page.settle();

  assert.match(part(host, "skill-bulk-dialog").textContent, /another bulk install is already running/);
  stop();
});

test("while the engine reads, the dialog shows its progress and stops asking when it is done", async () => {
  const { host, stop } = open();
  await page.settle();
  let release: () => void = () => {};
  page.gate = new Promise<void>((resolve) => void (release = resolve));
  server.progress = { phase: "previewing", done: 3, total: 12 };

  part(host, "skills-bulk-start").fire("click");
  await page.refresh();

  assert.match(part(host, "skill-bulk-dialog-progress").textContent, /Reading 3 of 12\./);
  assert.equal((host.find("progress")[0] as Control).max, 12);
  release();
  await page.settle();
  assert.match(part(host, "skill-bulk-dialog").textContent, /Review before you install/);
  stop();
});
