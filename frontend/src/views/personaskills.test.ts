import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import type { GlobalSkill, SkillsSnapshot } from "../skillsmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { detailOf, dineshSkills, entryOf, globalOf, library, mine, skillOf, snapshotOf } from "../testing/skillskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { createPersonaSkills } from "./personaskills.ts";

const page = installPage();
const { region } = page;

type Control = TestElement & { disabled: boolean; checked: boolean };
type Answer = { status: number; body: unknown };

const dinesh: Persona = { id: "dinesh", name: "Dinesh", role: "builder" };
const server = { snapshot: library() as SkillsSnapshot, globals: [] as GlobalSkill[], command: (): Answer => ({ status: 200, body: { accepted: true, result: {} } }) };

function open(options: { globals?: GlobalSkill[]; snapshot?: SkillsSnapshot; capabilities?: string[]; skillsAnswer?: () => Answer; persona?: Persona } = {}) {
  server.snapshot = options.snapshot ?? library();
  server.globals = options.globals ?? [];
  server.command = () => ({ status: 200, body: { accepted: true, result: { ...dineshSkills, enabled: ["small-changes"] } } });
  page.reset({
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: server.globals ?? [] } }),
    "/api/v1/snapshot/skills": options.skillsAnswer ?? (() => ({ status: 200, body: server.snapshot })),
    "/api/v1/commands": () => server.command(),
  });
  const store = new Store();
  const persona = options.persona ?? dinesh;
  store.setPersonas([persona]);
  store.setCapabilities(options.capabilities ?? ["persona.set_skill"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const ended: unknown[] = [];
  const group = createPersonaSkills(store, persona.id, (error) => void ended.push(error));
  group.render(persona);
  return { group, store, root: group.node as unknown as TestElement, ended };
}

const part = (root: TestElement, id: string) => root.byId(id) as Control;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });
const rows = (root: TestElement) => root.find("li").filter((node) => node.className === "skill-switch-row");

test("every skill is a labelled switch for this persona, on where the role or the owner turned it on, with its one-line description", async () => {
  const { root, group } = open();
  await page.settle();

  assert.equal(root.find("h3")[0].textContent, "Recommended skills");
  assert.equal(root.getAttribute("role"), "group");
  assert.equal(root.getAttribute("aria-labelledby"), "skills-heading");
  assert.deepEqual(rows(root).map((row) => row.find("code")[0].textContent), ["small-changes", "test-first", "my-skill", "review-security"]);
  assert.deepEqual(["small-changes", "test-first", "review-security", "my-skill"].map((id) => part(root, `skill-switch-${id}`).checked), [true, true, false, false]);
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "skill-switch-small-changes")!.find("code")[0].textContent, "small-changes");
  assert.equal(part(root, "skill-switch-small-changes-text").textContent, "Use when small-changes applies.");
  assert.equal(part(root, "skill-switch-small-changes-hint").textContent, "On by default for their role.");
  assert.equal(part(root, "skill-switch-review-security-hint").textContent, "");
  assert.match(part(root, "skill-switch-small-changes").getAttribute("aria-describedby") ?? "", /skill-switch-small-changes-text skill-switch-small-changes-hint/);
  group.close();
});

test("switching a skill off sends exactly persona.set_skill, says so, announces it and keeps the focus on the switch", async () => {
  const { root, group } = open();
  await page.settle();

  const control = part(root, "skill-switch-test-first");
  control.checked = false;
  control.fire("change");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_skill", payload: { persona_id: "dinesh", skill_id: "test-first", enabled: false } }]);
  assert.equal(region.textContent, "Switched off: test-first. Dinesh gets this change from their next run.");
  assert.equal(part(root, "skills-switch-status").textContent, "");
  assert.equal(part(root, "skill-switch-test-first").checked, false, "the answer of the engine decides what shows");
  assert.equal(part(root, "skill-switch-test-first-hint").textContent, "Off. You switched it off, though it is on by default for their role.");
  group.close();
});

test("switching an installed skill on says it was the owner's choice", async () => {
  const { root, group } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: { ...dineshSkills, enabled: ["small-changes", "test-first", "my-skill"] } } });

  const control = part(root, "skill-switch-my-skill");
  control.checked = true;
  control.fire("change");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_skill", payload: { persona_id: "dinesh", skill_id: "my-skill", enabled: true } }]);
  assert.equal(part(root, "skill-switch-my-skill").checked, true);
  assert.equal(part(root, "skill-switch-my-skill-hint").textContent, "Switched on by you.");
  group.close();
});

test("a refused change puts the switch back and says why in plain words", async () => {
  const { root, group } = open();
  await page.settle();
  server.command = () => ({ status: 409, body: { error: { code: "conflict", message: "That skill is damaged, so it is not offered." } } });

  const control = part(root, "skill-switch-my-skill");
  control.checked = true;
  control.fire("change");
  await page.settle();

  assert.equal(part(root, "skills-switch-status").textContent, "Not changed.");
  assert.equal(part(root, "skills-switch-problem").hidden, false);
  assert.equal(part(root, "skills-switch-problem").textContent, "That skill is damaged, so it is not offered.");
  assert.equal(part(root, "skill-switch-my-skill").checked, false);
  group.close();
});

test("a skill that cannot be turned on says why and its switch is off", async () => {
  const tampered = skillOf("tampered", { source: "installed", modified: true });
  const { root, group } = open({ snapshot: snapshotOf([tampered], [dineshSkills]) });
  await page.settle();

  assert.equal(part(root, "skill-switch-tampered").disabled, true);
  assert.match(part(root, "skill-switch-tampered-hint").textContent, /^Changed outside the app since it was installed/);
  group.close();
});

test("with thirty on, a switch that is off can still be turned on", async () => {
  const many = Array.from({ length: 30 }, (_, i) => skillOf(`s-${i}`));
  const full = { ...dineshSkills, enabled: many.map((skill) => skill.id) };
  const { root, group } = open({ snapshot: snapshotOf([...many, mine], [full]) });
  await page.settle();

  assert.equal(part(root, "skill-switch-my-skill").disabled, false);
  assert.equal(part(root, "skill-switch-my-skill-hint").textContent, "");
  group.close();
});

test("without the capability every switch is disabled and the group says why", async () => {
  const { root, group } = open({ capabilities: [] });
  await page.settle();

  assert.ok(rows(root).every((row) => (row.find("input")[0] as Control).disabled));
  assert.equal(part(root, "skills-switch-block").hidden, false);
  assert.equal(part(root, "skills-switch-block").textContent, "This version of the engine cannot change skills.");
  group.close();
});

test("the note says every run is offered the recommended skills and the link opens the library", async () => {
  const { root, group } = open();
  await page.settle();

  assert.match(root.textContent, /Every run of a persona lists these: tasks, reviews, planning, research and your own conversation with them\./);
  assert.equal(root.find("a")[0].getAttribute("href"), "#/skills");
  group.close();
});

test("a library that cannot be read says so with Try again, and a second try fills the list", async () => {
  let fail = true;
  const { root, group } = open({ skillsAnswer: () => (fail ? { status: 500, body: { error: { code: "internal", message: "The engine is busy." } } } : { status: 200, body: server.snapshot }) });
  await page.settle();

  assert.equal(part(root, "skills-load-problem").hidden, false);
  assert.match(part(root, "skills-load-problem").textContent, /^Could not read the skills\./);
  fail = false;
  part(root, "skills-retry").fire("click");
  await page.settle();
  assert.equal(part(root, "skills-load-problem").hidden, true);
  assert.equal(rows(root).length, 4);
  group.close();
});

test("a role change reads the skills again, because the role decides what is on by default", async () => {
  const { root, group } = open();
  await page.settle();
  server.snapshot = snapshotOf(library().skills, [{ ...dineshSkills, role: "reviewer", enabled: ["review-security"] }]);

  group.render({ ...dinesh, role: "reviewer" });
  await page.settle();

  assert.equal(part(root, "skill-switch-review-security").checked, true);
  assert.equal(part(root, "skill-switch-small-changes").checked, false);
  group.close();
});

test("a session that ended is handed to the page instead of shown as a problem", async () => {
  const { ended, group } = open({ skillsAnswer: () => ({ status: 401, body: { error: { code: "unauthenticated", message: "Your session ended." } } }) });
  await page.settle();

  assert.equal(ended.length, 1);
  group.close();
});

test("a description with a hidden character shows it as <U+XXXX> and no markup is written", async () => {
  const hostile = skillOf("sneaky", { description: "Use <img src=x onerror=alert(1)> now\u202e" });
  const { root, group } = open({ snapshot: snapshotOf([hostile], [dineshSkills]) });
  await page.settle();

  assert.equal(part(root, "skill-switch-sneaky-text").textContent, "Use <img src=x onerror=alert(1)> now<U+202E>");
  assert.equal(root.find("img").length, 0);
  group.close();
});

const recommended = () =>
  snapshotOf(
    [skillOf("hand-in-your-work", { default_roles: ["builder"] }), skillOf("alpha", { source: "installed", default_roles: ["builder"] })],
    [{ ...dineshSkills, enabled: ["hand-in-your-work", "alpha"] }],
    [
      entryOf("alpha", { installed: true, roles: [{ role: "builder", tier: "core" }] }),
      entryOf("delta", { roles: [{ role: "builder", tier: "core" }] }),
      entryOf("local", { user_run: true, roles: [{ role: "builder", tier: "core" }] }),
      entryOf("epsilon", { roles: [{ role: "builder", tier: "also" }] }),
      entryOf("zeta", { roles: [{ role: "qa", tier: "core" }] }),
    ],
  );

const groupNames = (root: TestElement) => root.find("h4").map((node) => node.textContent);

test("the skills are grouped by the persona's role, say once why the list exists, and each missing recommendation has an Install button", async () => {
  const { root, group } = open({ snapshot: recommended(), globals: [globalOf("local")] });
  await page.settle();

  assert.match(root.textContent, /a persona that sees skills it was not recommended wastes context and picks the wrong one/);
  assert.equal(root.textContent.split("wastes context").length, 2, "the reason is said once");
  assert.deepEqual(groupNames(root), ["Platform skills (1)", "Recommended for their role (3)", "Also offered (1)"]);
  assert.ok(part(root, "skill-switch-alpha"), "an installed recommendation is a switch");
  assert.equal(part(root, "skill-available-delta-install").getAttribute("aria-label"), "Install delta");
  assert.match(part(root, "skill-available-delta").textContent, /Not installed/);
  assert.equal(root.byId("skill-available-zeta"), null, "another role's skill is not listed");
  group.close();
});

test("a skill the owner already has on this computer says so and has no Install, and a user-run skill says it is read by path", async () => {
  const { root, group } = open({ snapshot: recommended(), globals: [globalOf("local")] });
  await page.settle();

  const local = part(root, "skill-available-local");
  assert.match(local.textContent, /On this computer/);
  assert.match(local.textContent, /Nothing to install\./);
  assert.match(local.textContent, /Read by file path/);
  assert.equal(root.byId("skill-available-local-install"), null);
  assert.doesNotMatch(part(root, "skill-available-delta").textContent, /Read by file path/);
  group.close();
});

test("Install reads the skill first, shows the review in a dialog, installs with that fingerprint, and the list shows it as a switch", async () => {
  const { root, group } = open({ snapshot: recommended(), capabilities: ["persona.set_skill", "skill.preview", "skill.install"] });
  await page.settle();
  const review = { skill: { ...detailOf(skillOf("delta", { source: "installed", hash: "e".repeat(64) })) }, skipped: [], asked: "", commit: "", choose: [] };
  server.command = () => ({ status: 200, body: { accepted: true, result: review } });

  part(root, "skill-available-delta-install").fire("click");
  await page.settle();
  assert.deepEqual(sent()[0], { type: "skill.preview", payload: { catalogue: "delta" } });
  assert.equal(part(root, "persona-skill-dialog").open, true);

  server.command = () => ({ status: 200, body: { accepted: true, result: skillOf("delta", { source: "installed" }) } });
  server.snapshot = snapshotOf([...recommended().skills, skillOf("delta", { source: "installed", default_roles: ["builder"] })], [dineshSkills], recommended().catalogue.map((entry) => (entry.name === "delta" ? { ...entry, installed: true } : entry)));
  part(root, "persona-skill-dialog-install").fire("click");
  await page.settle();

  assert.deepEqual(sent()[1], { type: "skill.install", payload: { catalogue: "delta", hash: "e".repeat(64) } });
  assert.equal(part(root, "persona-skill-dialog").open, false);
  assert.match(region.textContent, /^Installed delta\. It is on for Dinesh from their next run\./);
  assert.ok(part(root, "skill-switch-delta"));
  group.close();
});

test("a failed read says why beside the skill's own button", async () => {
  const { root, group } = open({ snapshot: recommended(), capabilities: ["persona.set_skill", "skill.preview", "skill.install"] });
  await page.settle();
  server.command = () => ({ status: 502, body: { error: { code: "unavailable", message: "GitHub did not answer." } } });

  part(root, "skill-available-epsilon-install").fire("click");
  await page.settle();

  assert.match(part(root, "skill-available-epsilon").textContent, /GitHub did not answer\./);
  assert.equal(part(root, "skill-available-epsilon-install").disabled, false);
  group.close();
});

test("Install missing sits on the recommended group, counts what the library lacks and reviews the persona's role only", async () => {
  const { root, group } = open({ snapshot: recommended(), capabilities: ["persona.set_skill", "skill.preview_recommended", "skill.install_recommended"] });
  await page.settle();
  const button = part(root, "skill-group-core-missing");
  assert.equal(button.textContent, "Install missing (2)");
  server.command = () => ({ status: 200, body: { accepted: true, result: { items: [{ name: "delta", description: "d", source: "acme/skills", path: "delta", commit: "c".repeat(40), hash: "h", size: 1, skipped: [], roles: ["builder"] }], failed: [], left: [], size: 1 } } });

  button.fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "skill.preview_recommended", payload: { scope: "role", role: "builder" } }]);
  assert.match(part(root, "persona-bulk-dialog").textContent, /Review before you install/);
  assert.equal(root.byId("skill-group-also-missing"), null);
  group.close();
});

test("Install missing is off when the engine cannot read recommended skills", async () => {
  const { root, group } = open({ snapshot: recommended() });
  await page.settle();

  assert.equal(part(root, "skill-group-core-missing").disabled, true);
  group.close();
});
