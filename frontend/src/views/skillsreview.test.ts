import assert from "node:assert/strict";
import { test } from "node:test";

import { lineCount, reviewOriginText } from "../skillsmodel.ts";
import type { GlobalSkill, SkillReview, SkillsSnapshot } from "../skillsmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { detailOf, dineshSkills, library, skillOf, snapshotOf } from "../testing/skillskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { createPersonaSkills } from "./personaskills.ts";
import { mountSkills } from "./skills.ts";

const page = installPage();
const { fake } = page;

type Control = TestElement & { value: string; disabled: boolean; checked: boolean };
const server = { snapshot: library() as SkillsSnapshot, globals: [] as GlobalSkill[], command: (): { status: number; body: unknown } => ({ status: 200, body: { accepted: true, result: {} } }) };

function open(snapshot: SkillsSnapshot = library()) {
  server.snapshot = snapshot;
  server.command = () => ({ status: 200, body: { accepted: true, result: {} } });
  page.reset({
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: server.globals ?? [] } }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: server.snapshot }),
    "/api/v1/commands": () => server.command(),
  });
  const store = new Store();
  store.setPersonas(team("dinesh\tDinesh\tbuilder"));
  store.setCapabilities(["skill.preview", "skill.install", "skill.remove", "persona.set_skill"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountSkills(host as unknown as HTMLElement, store);
  return { host, store, stop };
}

const part = (host: TestElement, id: string) => host.byId(id) as Control;

const reviewOf = (origin: { kind: "folder" | "address" | "text"; detail: string }, asked = "", text = "line one\n\nline three\n"): SkillReview => ({
  skill: { ...detailOf(skillOf("fresh-skill", { source: "installed", hash: "f".repeat(64), origin: { ...origin, at: null } }), text) },
  skipped: [],
  asked,
});

async function review(host: TestElement, kind: string, value: string) {
  part(host, `skill-source-${kind}`).checked = true;
  part(host, `skill-source-${kind}`).fire("change");
  const input = part(host, kind === "text" ? "skill-value-text" : "skill-value");
  input.value = value;
  input.fire("input");
  part(host, "skill-install-form").fire("submit");
  await page.settle();
}

test("the review says where the skill comes from and does not say it was installed", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf({ kind: "folder", detail: "/Users/me/skills/x" }) } });

  await review(host, "folder", "/Users/me/skills/x");

  const text = part(host, "skill-review-box").textContent;
  assert.match(text, /From the folder \/Users\/me\/skills\/x\./);
  assert.doesNotMatch(text, /Installed on/);
  stop();
});

test("the origin words: pasted text, an address, and an address the site answered from elsewhere on its own host", () => {
  assert.equal(reviewOriginText({ kind: "text", detail: "", at: null }, ""), "From pasted text.");
  assert.equal(reviewOriginText({ kind: "address", detail: "https://a.example/x/SKILL.md", at: null }, "https://a.example/x/SKILL.md"), "From the address https://a.example/x/SKILL.md.");
  assert.equal(
    reviewOriginText({ kind: "address", detail: "https://a.example/raw/SKILL.md", at: null }, "https://a.example/blob/SKILL.md"),
    "From the address https://a.example/raw/SKILL.md. You typed https://a.example/blob/SKILL.md and the site answered from there, on the same site.",
  );
  assert.equal(reviewOriginText({ kind: "folder", detail: "/a/b\u202ec", at: null }, ""), "From the folder /a/b<U+202E>c.");
});

test("an address that redirected to another host names the final host and the one typed", () => {
  assert.equal(
    reviewOriginText({ kind: "address", detail: "https://raw.githubusercontent.com/me/x/main/SKILL.md", at: null }, "https://github.com/me/x/raw/main/SKILL.md"),
    "Fetched from raw.githubusercontent.com after a redirect from github.com. The address is https://raw.githubusercontent.com/me/x/main/SKILL.md.",
  );
  assert.equal(
    reviewOriginText({ kind: "address", detail: "https://xn--a-1ga.example/SKILL.md", at: null }, "https://a.example/SKILL.md"),
    "Fetched from xn--a-1ga.example after a redirect from a.example. The address is https://xn--a-1ga.example/SKILL.md.",
  );
});

test("each file in the review shows its line count and its byte count, and the whole text is in the box", async () => {
  const { host, stop } = open();
  await page.settle();
  const long = `${"a\n".repeat(200)}\n\n\nend marker\n`;
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf({ kind: "text", detail: "" }, "", long) } });

  await review(host, "text", "x");

  const box = part(host, "skill-review-box");
  assert.match(box.textContent, new RegExp(`${lineCount(long)} lines, ${long.length} bytes`));
  assert.ok(box.textContent.includes("end marker"), "the text after blank lines is there");
  stop();
});

test("lines are counted the way a reader counts them", () => {
  assert.equal(lineCount(""), 0);
  assert.equal(lineCount("one"), 1);
  assert.equal(lineCount("one\n"), 1);
  assert.equal(lineCount("one\n\nthree\n"), 3);
});

test("a refused review marks the field invalid, puts the focus there and clears both when the owner types again", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 400, body: { error: { code: "invalid", message: "there is no SKILL.md at the top of the skill", field: "files" } } });

  await review(host, "text", "# a title");

  assert.equal(part(host, "skill-value-text").getAttribute("aria-invalid"), "true");
  assert.equal(fake.activeElement, part(host, "skill-value-text"));
  part(host, "skill-value-text").fire("input");
  assert.equal(part(host, "skill-value-text").getAttribute("aria-invalid"), null);
  assert.equal(part(host, "skill-form-problem").hidden, true);
  stop();
});

test("an empty field is marked invalid and focused too", async () => {
  const { host, stop } = open();
  await page.settle();

  part(host, "skill-install-form").fire("submit");
  await page.settle();

  assert.equal(part(host, "skill-value").getAttribute("aria-invalid"), "true");
  assert.equal(fake.activeElement, part(host, "skill-value"));
  stop();
});

test("the remove choices name the thing they act on", async () => {
  const { host, stop } = open();
  await page.settle();

  part(host, "skill-remove-my-skill").fire("click");

  assert.equal(part(host, "skill-confirm-my-skill").textContent, "Yes, remove skill");
  assert.equal(part(host, "skill-keep-my-skill").textContent, "Keep skill");
  stop();
});

test("a damaged skill is listed with its reason and only a Remove button, and Remove works on it", async () => {
  const broken = skillOf("broken-one", { source: "installed", damaged: "the record of where it came from is not usable", description: "", files: [], size: 0, hash: "" });
  const { host, stop } = open(snapshotOf([broken, skillOf("small-changes")], [dineshSkills]));
  await page.settle();

  const row = part(host, "skill-row-broken-one");
  assert.match(row.textContent, /Damaged: not offered/);
  assert.match(row.textContent, /the record of where it came from is not usable/);
  assert.deepEqual(row.find("button").map((b) => b.textContent), ["Remove"]);
  part(host, "skill-remove-broken-one").fire("click");
  server.snapshot = snapshotOf([skillOf("small-changes")], [dineshSkills]);
  part(host, "skill-confirm-broken-one").fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((c) => JSON.parse(c.body)), [{ type: "skill.remove", payload: { skill_id: "broken-one" } }]);
  assert.equal(host.byId("skill-row-broken-one"), null);
  stop();
});

test("a damaged skill has no switch in a persona's group", async () => {
  const broken = skillOf("broken-one", { source: "installed", damaged: "x" });
  server.snapshot = snapshotOf([broken, skillOf("small-changes", { default_roles: ["builder"] })], [dineshSkills]);
  page.reset({ "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }), "/api/v1/snapshot/skills": () => ({ status: 200, body: server.snapshot }) });
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.setCapabilities(["persona.set_skill"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const group = createPersonaSkills(store, "dinesh", () => {});
  group.render({ id: "dinesh", name: "Dinesh", role: "builder" });
  await page.settle();

  const root = group.node as unknown as TestElement;
  assert.equal(root.byId("skill-switch-broken-one"), null);
  assert.ok(root.byId("skill-switch-small-changes"));
  group.close();
});
