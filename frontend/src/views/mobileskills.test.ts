import assert from "node:assert/strict";
import { test } from "node:test";

import type { GlobalSkill, SkillReview, SkillsSnapshot } from "../skillsmodel.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { detailOf, entryOf, globalOf, library, mine, skillOf, snapshotOf, dineshSkills } from "../testing/skillskit.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileSkillNew } from "./mobileskillnew.ts";
import { createMobileSkills } from "./mobileskills.ts";

const page = installPage();

type Control = TestElement & { value: string; checked: boolean };
type Answer = { status: number; body: unknown };

const all = ["skill.preview", "skill.install", "skill.copy_global", "skill.remove", "persona.set_skill"];
const server = { snapshot: library() as SkillsSnapshot, globals: [] as GlobalSkill[], command: (): Answer => ({ status: 200, body: { accepted: true, result: {} } }) };

const reviewOf = (): SkillReview => ({
  skill: detailOf(skillOf("fresh-skill", { source: "installed", hash: "f".repeat(64), origin: { kind: "text", detail: "", at: null } })),
  skipped: [],
});

const routes = () =>
  page.reset({
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: server.globals } }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: server.snapshot }),
    "/api/v1/snapshot/skill/": () => ({ status: 200, body: detailOf(mine) }),
    "/api/v1/commands": () => server.command(),
  });

const storeWith = (capabilities = all) => {
  const store = new Store();
  store.setCapabilities(capabilities);
  return store;
};

const el = (node: unknown) => node as TestElement;
const part = (node: unknown, id: string) => el(node).byId(id) as Control;
const hash = () => (globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

const openSkills = async (snapshot = library(), globals: GlobalSkill[] = [], capabilities = all) => {
  server.snapshot = snapshot;
  server.globals = globals;
  server.command = () => ({ status: 200, body: { accepted: true, result: {} } });
  routes();
  const screen = createMobileSkills(storeWith(capabilities));
  screen.render();
  await page.settle();
  return screen;
};

test("the Skills screen has a back link to More, the library as rows, and an Install a skill button that opens the install screen", async () => {
  const screen = await openSkills();
  const node = el(screen.node);
  assert.equal(node.find("h1")[0]!.textContent, "Skills");
  assert.equal(node.find("a").find((link) => link.textContent === "Back to More")!.getAttribute("href"), "#/more");
  assert.ok(part(screen.node, "skill-row-my-skill"));
  assert.ok(part(screen.node, "skill-row-small-changes"));
  part(screen.node, "mobile-skills-install").fire("click");
  assert.equal(hash(), "#/new/skill");
  screen.stop();
});

test("Install a skill is hidden when the Remote does not offer previews", async () => {
  const screen = await openSkills(library(), [], []);
  assert.equal(part(screen.node, "mobile-skills-install").hidden, true);
  screen.stop();
});

test("Remove asks first and Yes sends skill.remove", async () => {
  const screen = await openSkills();
  part(screen.node, "skill-remove-my-skill").fire("click");
  assert.match(part(screen.node, "skill-row-my-skill").textContent, /Remove my-skill\?/);
  part(screen.node, "skill-confirm-my-skill").fire("click");
  await page.settle();
  assert.equal(sent().filter((call) => call.type === "skill.remove").length, 1);
  screen.stop();
});

test("the catalogue lists recommended skills with Install, and the skills on the Remote can be copied", async () => {
  const snapshot = snapshotOf([skillOf("beta", { source: "installed" })], [dineshSkills], [entryOf("alpha"), entryOf("beta", { installed: true })]);
  const screen = await openSkills(snapshot, [globalOf("local-one")]);
  const node = el(screen.node);
  assert.ok(part(screen.node, "catalogue-alpha-install"));
  assert.equal(part(screen.node, "catalogue-beta-install"), null);
  assert.ok(node.find("h2").some((heading) => heading.textContent.startsWith("Copy from the Remote")));
  assert.ok(part(screen.node, "skill-copy-local-one"));
  screen.stop();
});

test("a library that fails to read says so and offers Try again", async () => {
  page.reset({
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }),
    "/api/v1/snapshot/skills": () => ({ status: 500, body: { error: { code: "internal", message: "down" } } }),
  });
  const screen = createMobileSkills(storeWith());
  screen.render();
  await page.settle();
  assert.equal(part(screen.node, "skills-load-problem").hidden, false);
  assert.ok(part(screen.node, "skills-retry"));
  screen.stop();
});

test("the install screen reviews a pasted skill, installs it with the reviewed fingerprint and returns to Skills", async () => {
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf() } });
  routes();
  const screen = createMobileSkillNew(storeWith());
  screen.render();
  const node = el(screen.node);
  assert.equal(node.find("h1")[0]!.textContent, "Install a skill");
  assert.equal(node.find("a").find((link) => link.textContent === "Back to Skills")!.getAttribute("href"), "#/skills");
  part(screen.node, "skill-source-text").checked = true;
  part(screen.node, "skill-source-text").fire("change");
  const input = part(screen.node, "skill-value-text");
  input.value = "the text";
  input.fire("input");
  part(screen.node, "skill-install-form").fire("submit");
  await page.settle();
  assert.equal(part(screen.node, "skill-review-box").hidden, false);
  assert.equal(sent().filter((call) => call.type === "skill.install").length, 0);

  server.command = () => ({ status: 200, body: { accepted: true, result: skillOf("fresh-skill", { source: "installed" }) } });
  part(screen.node, "skill-install").fire("click");
  await page.settle();
  assert.deepEqual(sent()[1], { type: "skill.install", payload: { source: "text", value: "the text", hash: "f".repeat(64) } });
  assert.equal(hash(), "#/skills");
  screen.stop();
});

test("the install screen refuses an empty source in the engine's words and sends nothing", async () => {
  routes();
  const screen = createMobileSkillNew(storeWith());
  screen.render();
  part(screen.node, "skill-install-form").fire("submit");
  await page.settle();
  assert.equal(part(screen.node, "skill-form-problem").hidden, false);
  assert.equal(page.commands().length, 0);
  screen.stop();
});
