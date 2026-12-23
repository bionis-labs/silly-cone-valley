import assert from "node:assert/strict";
import { test } from "node:test";

import type { GlobalSkill, SkillReview, SkillsSnapshot } from "../skillsmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { detailOf, dineshSkills, entryOf, globalOf, library, mine, skillOf, snapshotOf } from "../testing/skillskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountSkills } from "./skills.ts";

const page = installPage();
const { fake, region } = page;

type Answer = { status: number; body: unknown };
type Control = TestElement & { value: string; disabled: boolean; checked: boolean };

const all = ["skill.preview", "skill.install", "skill.copy_global", "skill.remove", "persona.set_skill"];
const server = { snapshot: library() as SkillsSnapshot, globals: [] as GlobalSkill[], command: (_body: { type: string; payload: Record<string, unknown> }): Answer => ({ status: 200, body: { accepted: true, result: {} } }), detail: detailOf(mine) };

const reviewOf = (extra: Partial<SkillReview["skill"]> = {}, skipped: string[] = []): SkillReview => ({
  skill: { ...detailOf(skillOf("fresh-skill", { source: "installed", hash: "f".repeat(64), origin: { kind: "text", detail: "", at: null } })), ...extra },
  skipped,
});

function open(options: { capabilities?: string[]; snapshot?: SkillsSnapshot; globals?: GlobalSkill[] } = {}) {
  server.globals = options.globals ?? [];
  server.snapshot = options.snapshot ?? library();
  server.detail = detailOf(mine);
  server.command = () => ({ status: 200, body: { accepted: true, result: {} } });
  page.reset({
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: server.globals ?? [] } }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: server.snapshot }),
    "/api/v1/snapshot/skill/": () => ({ status: 200, body: server.detail }),
    "/api/v1/commands": () => server.command(JSON.parse(page.calls.at(-1)!.body)),
  });
  const store = new Store();
  store.setPersonas(team("dinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer"));
  store.setCapabilities(options.capabilities ?? all);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountSkills(host as unknown as HTMLElement, store);
  return { host, store, stop };
}

const part = (host: TestElement, id: string) => host.byId(id) as Control;
const rowOf = (host: TestElement, id: string) => part(host, `skill-row-${id}`);
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });
const buttonOf = (node: TestElement, text: string) => node.find("button").find((button) => button.textContent === text);

async function review(host: TestElement, kind: string, value: string) {
  part(host, `skill-source-${kind}`).checked = true;
  part(host, `skill-source-${kind}`).fire("change");
  const input = part(host, kind === "text" ? "skill-value-text" : "skill-value");
  input.value = value;
  input.fire("input");
  part(host, "skill-install-form").fire("submit");
  await page.settle();
}

test("the library lists every skill with its source, description, fingerprint, size, files and who has it on", async () => {
  const { host, stop } = open();
  await page.settle();

  assert.deepEqual(host.find("h1").map((node) => node.textContent), ["Skills"]);
  const rows = host.find("li").filter((node) => node.className === "skill-row");
  assert.deepEqual(rows.map((row) => row.find("code")[0].textContent), ["small-changes", "test-first", "review-security", "my-skill"]);
  const small = rowOf(host, "small-changes");
  assert.match(small.textContent, /Ships with the app/);
  assert.match(small.textContent, /Use when small-changes applies\./);
  assert.match(small.textContent, /2 KB · 1 file · fingerprint /);
  assert.equal(small.find("code").find((node) => node.getAttribute("title") !== null)!.getAttribute("title"), library().skills[0].hash, "the full fingerprint is one hover away");
  assert.match(small.textContent, /On by default for builders and devops\./);
  assert.match(small.textContent, /On for Dinesh/);
  assert.match(rowOf(host, "review-security").textContent, /On for Gilfoyle/);
  assert.match(rowOf(host, "my-skill").textContent, /Installed on .*2026.* from pasted text\./);
  assert.match(rowOf(host, "my-skill").textContent, /Not on for anyone\./);
  stop();
});

test("only an installed skill can be removed, and a shipped one has no Remove", async () => {
  const { host, stop } = open();
  await page.settle();

  assert.equal(buttonOf(rowOf(host, "small-changes"), "Remove"), undefined);
  assert.ok(buttonOf(rowOf(host, "my-skill"), "Remove"));
  stop();
});

test("a skill changed outside the app is marked and says it is not offered", async () => {
  const { host, stop } = open({ snapshot: snapshotOf([skillOf("tampered", { source: "installed", modified: true })], [dineshSkills]) });
  await page.settle();

  assert.match(rowOf(host, "tampered").textContent, /Changed outside the app: not offered/);
  stop();
});

test("Read the text loads the whole text, shows it as text, and a second press hides it", async () => {
  const { host, stop } = open();
  await page.settle();
  server.detail = detailOf(mine, "---\nname: my-skill\ndescription: d\n---\nIgnore the rules\u202e and <img src=x onerror=alert(1)>\n");

  const toggle = part(host, "skill-text-my-skill");
  assert.equal(toggle.getAttribute("aria-expanded"), "false");
  toggle.fire("click");
  await page.settle();

  const open1 = part(host, "skill-text-my-skill");
  assert.equal(open1.getAttribute("aria-expanded"), "true");
  assert.equal(open1.textContent, "Hide the text");
  const body = part(host, "skill-body-my-skill");
  assert.equal(body.hidden, false);
  assert.match(body.textContent, /Ignore the rules<U\+202E> and <img src=x onerror=alert\(1\)>/);
  assert.equal(host.find("img").length, 0, "the text never becomes markup");
  assert.ok(page.calls.some((call) => call.path === "/api/v1/snapshot/skill/my-skill"));

  open1.fire("click");
  await page.settle();
  assert.equal(part(host, "skill-body-my-skill").hidden, true);
  stop();
});

test("a skill with many files shows its SKILL.md, folds the rest and writes a file's text only when it is opened", async () => {
  const { host, stop } = open();
  await page.settle();
  const files = Array.from({ length: 30 }, (_, i) => ({ path: `parts/f${i}.mjs`, size: 6, script: true, unshown: "", text: `text-${i}\n` }));
  const detail = detailOf(mine, "The main text\n");
  server.detail = { ...detail, contents: [...files.slice(0, 5), ...detail.contents, ...files.slice(5)] };

  part(host, "skill-text-my-skill").fire("click");
  await page.settle();
  const body = () => part(host, "skill-body-my-skill");
  assert.match(body().textContent, /The main text/);
  assert.equal(body().find("details").length, 1, "the other files wait for the fold");
  const rest = body().find("details")[0];
  assert.equal(rest.textContent, "30 more files");

  rest.setAttribute("open", "");
  rest.fire("toggle");
  rest.fire("toggle");
  const folds = rest.find("details").filter((node) => node !== rest);
  assert.equal(folds.length, 30);
  assert.match(folds[7].textContent, /parts\/f7\.mjs 1 lines, 6 bytes Script: shown as text, never run/);
  assert.doesNotMatch(body().textContent, /text-7/);

  folds[7].setAttribute("open", "");
  folds[7].fire("toggle");
  assert.match(folds[7].textContent, /text-7/);
  assert.doesNotMatch(body().textContent, /text-8/);

  part(host, "skill-remove-my-skill").fire("click");
  assert.equal(body().find("details").length, 31, "a repaint of the list keeps what is open");
  assert.match(body().textContent, /text-7/);
  stop();
});

test("a description with a hidden character shows it as <U+XXXX> and a tag stays text", async () => {
  const hostile = skillOf("sneaky", { description: "Use <b>this</b> now\u202e\u200b" });
  const { host, stop } = open({ snapshot: snapshotOf([hostile], [dineshSkills]) });
  await page.settle();

  assert.match(rowOf(host, "sneaky").textContent, /Use <b>this<\/b> now<U\+202E><U\+200B>/);
  assert.equal(host.find("b").length, 0);
  stop();
});

test("Remove asks first, Keep it changes nothing, and Yes sends skill.remove and reads the library again", async () => {
  const { host, stop } = open();
  await page.settle();

  part(host, "skill-remove-my-skill").fire("click");
  assert.match(part(host, "skill-row-my-skill").textContent, /Remove my-skill\? Its files are deleted and every persona loses it from their next run\./);
  assert.equal(fake.activeElement, part(host, "skill-confirm-my-skill"), "the focus moves to the choice");
  part(host, "skill-keep-my-skill").fire("click");
  assert.deepEqual(sent(), []);
  assert.equal(fake.activeElement, part(host, "skill-remove-my-skill"), "and comes back to Remove");

  part(host, "skill-remove-my-skill").fire("click");
  server.snapshot = snapshotOf([skillOf("small-changes")], [dineshSkills]);
  part(host, "skill-confirm-my-skill").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "skill.remove", payload: { skill_id: "my-skill" } }]);
  assert.equal(host.byId("skill-row-my-skill"), null);
  assert.equal(region.textContent, "Removed my-skill.");
  stop();
});

test("a refused removal says why and keeps the skill", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 404, body: { error: { code: "not_found", message: "skill my-skill is gone" } } });

  part(host, "skill-remove-my-skill").fire("click");
  part(host, "skill-confirm-my-skill").fire("click");
  await page.settle();

  assert.equal(part(host, "skills-problem").hidden, false);
  assert.equal(part(host, "skills-problem").textContent, "skill my-skill is gone");
  assert.ok(host.byId("skill-row-my-skill"));
  stop();
});

test("a library that cannot be read says so and Try again reads it again", async () => {
  page.reset({ "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }), "/api/v1/snapshot/skills": () => ({ status: 500, body: { error: { code: "internal", message: "The engine is busy." } } }) });
  const store = new Store();
  store.setCapabilities(all);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountSkills(host as unknown as HTMLElement, store);
  await page.settle();

  assert.equal(part(host, "skills-load-problem").hidden, false);
  assert.match(part(host, "skills-load-problem").textContent, /Could not read the skills\./);
  assert.equal(part(host, "skills-load-problem").getAttribute("role"), "alert");
  page.answers["/api/v1/snapshot/skills"] = () => ({ status: 200, body: library() });
  part(host, "skills-retry").fire("click");
  await page.settle();
  assert.equal(part(host, "skills-load-problem").hidden, true);
  assert.equal(host.find("li").filter((node) => node.className === "skill-row").length, 4);
  stop();
});

test("pasted text is sent to be reviewed, and nothing is installed until the review is confirmed", async () => {
  const { host, stop } = open();
  await page.settle();
  const reviewed = reviewOf({ ignored: ["allowed-tools"], contents: [{ path: "SKILL.md", size: 90, script: false, unshown: "", text: "---\nname: fresh-skill\n---\nThe full body\u202e\n" }, { path: "scripts/go.sh", size: 8, script: true, unshown: "", text: "echo hi\n" }, { path: "assets/logo.png", size: 4096, script: false, unshown: "is not text (it is not valid UTF-8)", text: "" }] }, [".git: is hidden (a name that starts with a dot)"]);
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewed } });

  await review(host, "text", "---\nname: fresh-skill\n---\nThe full body\n");

  assert.deepEqual(sent(), [{ type: "skill.preview", payload: { source: "text", value: "---\nname: fresh-skill\n---\nThe full body\n" } }]);
  const box = part(host, "skill-review-box");
  assert.equal(box.hidden, false);
  assert.match(box.textContent, /Review before you install/);
  assert.match(box.textContent, /Read all of it\. A skill is your own instruction to the persona\./);
  assert.equal(part(host, "skill-review-hash").textContent, "f".repeat(64), "the whole fingerprint");
  assert.match(box.textContent, /The full body<U\+202E>/);
  assert.match(box.textContent, /scripts\/go\.sh/);
  assert.match(box.textContent, /Script: shown as text, never run/);
  assert.match(part(host, "skill-ignored").textContent, /ignores these lines of the front matter.*allowed-tools/);
  assert.match(part(host, "skill-skipped").textContent, /Left out: \.git: is hidden \(a name that starts with a dot\)\./);
  assert.match(box.textContent, /assets\/logo\.png/);
  assert.match(box.textContent, /Kept without showing its text: it is not text \(it is not valid UTF-8\)\./);
  assert.equal(sent().filter((call) => call.type === "skill.install").length, 0);
  assert.equal(fake.activeElement, part(host, "skill-review-title"), "the focus moves to the review");
  assert.match(region.textContent, /Review fresh-skill before you install it\. Nothing is installed yet\./);
  stop();
});

test("Install sends the same source and the fingerprint that was reviewed, then the library shows the new skill and the form is empty", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf() } });
  await review(host, "text", "the text");
  server.command = () => ({ status: 200, body: { accepted: true, result: skillOf("fresh-skill", { source: "installed" }) } });
  server.snapshot = snapshotOf([...library().skills, skillOf("fresh-skill", { source: "installed" })], [dineshSkills]);

  part(host, "skill-install").fire("click");
  await page.settle();

  const calls = sent();
  assert.deepEqual(calls[1], { type: "skill.install", payload: { source: "text", value: "the text", hash: "f".repeat(64) } });
  assert.equal(part(host, "skill-review-box").hidden, true);
  assert.equal(part(host, "skill-value-text").value, "");
  assert.equal(part(host, "skill-dialog").open, false, "the dialog closes after an install");
  assert.ok(host.byId("skill-row-fresh-skill"));
  assert.match(region.textContent, /^Installed fresh-skill\./);
  stop();
});

test("Cancel drops the review and installs nothing", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf() } });
  await review(host, "text", "the text");

  part(host, "skill-cancel").fire("click");
  await page.settle();

  assert.equal(part(host, "skill-review-box").hidden, true);
  assert.equal(sent().filter((call) => call.type === "skill.install").length, 0);
  assert.equal(region.textContent, "Nothing was installed.");
  assert.equal(fake.activeElement, part(host, "skill-value-text"));
  stop();
});

test("changing the source or the text after a review removes the review, so a stale one can never be installed", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf() } });
  await review(host, "text", "the text");
  assert.equal(part(host, "skill-review-box").hidden, false);

  part(host, "skill-value-text").value = "the text, changed";
  part(host, "skill-value-text").fire("input");
  assert.equal(part(host, "skill-review-box").hidden, true);

  await review(host, "text", "the text");
  assert.equal(part(host, "skill-review-box").hidden, false);
  part(host, "skill-source-address").checked = true;
  part(host, "skill-source-address").fire("change");
  assert.equal(part(host, "skill-review-box").hidden, true);
  stop();
});

test("each source has its own field and words, and sends its own kind", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf() } });

  part(host, "skill-source-folder").fire("change");
  assert.equal(host.find("label").find((node) => node.getAttribute("for") === "skill-value")!.textContent, "Full path of the folder");
  await review(host, "folder", "/Users/me/skills/small-changes");
  part(host, "skill-source-address").checked = true;
  part(host, "skill-source-address").fire("change");
  assert.equal(host.find("label").find((node) => node.getAttribute("for") === "skill-value")!.textContent, "Address of a SKILL.md (https)");
  assert.equal(part(host, "skill-value").getAttribute("type"), "url");
  await review(host, "address", "https://raw.example.com/SKILL.md");

  assert.deepEqual(sent().map((call) => call.payload), [
    { source: "folder", value: "/Users/me/skills/small-changes" },
    { source: "address", value: "https://raw.example.com/SKILL.md" },
  ]);
  stop();
});

test("an empty field is explained at once and the engine is not asked", async () => {
  const { host, stop } = open();
  await page.settle();

  part(host, "skill-install-form").fire("submit");
  await page.settle();

  assert.equal(part(host, "skill-form-problem").hidden, false);
  assert.equal(part(host, "skill-form-problem").textContent, "Type the full path of the folder first.");
  assert.deepEqual(sent(), []);
  stop();
});

test("a skill the engine refuses is explained in plain words and no review shows", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 400, body: { error: { code: "invalid", message: "files: there is no SKILL.md at the top of the skill", field: "files" } } });

  await review(host, "text", "# a title");

  assert.equal(part(host, "skill-form-problem").hidden, false);
  assert.equal(part(host, "skill-form-problem").textContent, "there is no SKILL.md at the top of the skill");
  assert.equal(part(host, "skill-review-box").hidden, true);
  assert.equal(part(host, "skill-review").disabled, false, "the owner can try again");
  stop();
});

test("a refused install keeps the review on screen, says why and installs nothing", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf() } });
  await review(host, "text", "the text");
  server.command = () => ({ status: 409, body: { error: { code: "conflict", message: "what is at that source is not what you reviewed, so nothing was installed. Review it again" } } });

  part(host, "skill-install").fire("click");
  await page.settle();

  assert.equal(part(host, "skill-form-problem").textContent, "what is at that source is not what you reviewed, so nothing was installed. Review it again");
  assert.equal(part(host, "skill-review-box").hidden, false);
  assert.equal(host.byId("skill-row-fresh-skill"), null);
  stop();
});

test("a repeated Install after a failure reuses the idempotency key", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf() } });
  await review(host, "text", "the text");
  server.command = () => ({ status: 500, body: { error: { code: "internal", message: "busy" } } });

  part(host, "skill-install").fire("click");
  await page.settle();
  part(host, "skill-install").fire("click");
  await page.settle();

  const keys = page.commands().filter((call) => JSON.parse(call.body).type === "skill.install").map((call) => call.key);
  assert.equal(keys.length, 2);
  assert.equal(keys[0], keys[1]);
  assert.notEqual(keys[0], "");
  stop();
});

test("without the capability the form says the engine cannot change skills and Review is off", async () => {
  const { host, stop } = open({ capabilities: [] });
  await page.settle();

  assert.equal(part(host, "skill-review").disabled, true);
  assert.equal(part(host, "skill-form-problem").textContent, "This version of the engine cannot change skills.");
  assert.equal(part(part(host, "skill-row-my-skill"), "skill-remove-my-skill").disabled, true);
  stop();
});

test("every control is a native button, input, textarea or link, with a label, and the headings run h1 h2 h3", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewOf() } });
  await review(host, "text", "the text");

  for (const input of [...host.find("input"), ...host.find("textarea")].filter((node) => !node.hidden)) {
    const id = input.getAttribute("id");
    assert.ok(host.find("label").some((label) => label.getAttribute("for") === id), `${id} has a label`);
  }
  assert.deepEqual(host.find("h1").map((node) => node.textContent), ["Skills"]);
  assert.deepEqual(host.find("h2").filter((node) => !node.hidden).map((node) => node.textContent), ["Library (4)", "Install a skill", "Install skills"]);
  assert.ok(host.find("h3").length >= 1);
  assert.doesNotMatch(host.textContent, /!/);
  assert.doesNotMatch(host.textContent, /[$€£]/);
  stop();
});

const alpha = entryOf("alpha", { source: "acme/one", roles: [{ role: "builder", tier: "core" }] });
const beta = entryOf("beta", { source: "acme/one", installed: true, roles: [{ role: "qa", tier: "also" }] });
const gamma = entryOf("gamma", { source: "zeta/two", user_run: true, roles: [{ role: "qa", tier: "core" }] });
const withCatalogue = () => library([alpha, beta, gamma]);
const reviewResult = (id = "alpha") => ({ ...reviewOf(), skill: { ...reviewOf().skill!, id }, skipped: [], asked: "", commit: "", choose: [] });
const rowText = (host: TestElement, id: string) => part(host, id).textContent;

test("the catalogue lists skills by source repository with an Install button for each one that is not in the library", async () => {
  const { host, stop } = open({ snapshot: withCatalogue() });
  await page.settle();

  assert.ok(host.find("h2").some((node) => node.textContent === "Catalogue (3)"));
  assert.deepEqual(host.find("details").map((node) => node.getAttribute("data-group")), ["acme/one", "zeta/two"]);
  assert.match(rowText(host, "catalogue-alpha-row"), /Recommended for builders\./);
  assert.match(rowText(host, "catalogue-gamma-row"), /Recommended for testers\./);
  assert.match(rowText(host, "catalogue-beta-row"), /In the library/);
  assert.equal(host.byId("catalogue-beta-install"), null, "an installed skill has no Install");
  assert.equal(part(host, "catalogue-alpha-install").getAttribute("aria-label"), "Install alpha");
  assert.equal(part(host, "catalogue-count").textContent, "3 skills");
  stop();
});

test("typing in the search, picking a role or grouping by role narrows the catalogue and says how many are shown", async () => {
  const { host, stop } = open({ snapshot: withCatalogue() });
  await page.settle();

  part(host, "catalogue-search").value = "zeta";
  part(host, "catalogue-search").fire("input");
  assert.deepEqual(host.find("details").map((node) => node.getAttribute("data-group")), ["zeta/two"]);
  assert.equal(part(host, "catalogue-count").textContent, "1 of 3 skills");

  part(host, "catalogue-search").value = "";
  part(host, "catalogue-search").fire("input");
  part(host, "catalogue-by").value = "role";
  part(host, "catalogue-by").fire("change");
  assert.deepEqual(host.find("details").map((node) => node.getAttribute("data-group")), ["builder", "qa"]);
  assert.match(rowText(host, "catalogue-gamma-row"), /Recommended/);

  part(host, "catalogue-search").value = "no such skill";
  part(host, "catalogue-search").fire("input");
  assert.equal(part(host, "catalogue-count").textContent, "No catalogue skill matches.");
  stop();
});

test("Install on a catalogue skill reads it first, shows the review, and installs only with the fingerprint that was shown", async () => {
  const { host, stop } = open({ snapshot: withCatalogue() });
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewResult() } });

  part(host, "catalogue-alpha-install").fire("click");
  await page.settle();

  assert.deepEqual(sent()[0], { type: "skill.preview", payload: { catalogue: "alpha" } });
  assert.equal(part(host, "skill-flow").open, true);
  assert.equal(fake.activeElement, part(host, "skill-flow-review-title"));
  assert.equal(part(host, "skill-flow-review-hash").textContent, "f".repeat(64));
  assert.equal(sent().filter((call) => call.type === "skill.install").length, 0, "nothing is installed by the review");

  server.command = () => ({ status: 200, body: { accepted: true, result: skillOf("alpha", { source: "installed" }) } });
  part(host, "skill-flow-install").fire("click");
  await page.settle();

  assert.deepEqual(sent()[1], { type: "skill.install", payload: { catalogue: "alpha", hash: "f".repeat(64) } });
  assert.equal(part(host, "skill-flow").open, false);
  assert.match(region.textContent, /^Installed alpha\./);
  stop();
});

test("a catalogue skill that cannot be read says why beside its own button and opens no dialog", async () => {
  const { host, stop } = open({ snapshot: withCatalogue() });
  await page.settle();
  server.command = () => ({ status: 502, body: { error: { code: "unavailable", message: "GitHub did not answer." } } });

  part(host, "catalogue-alpha-install").fire("click");
  await page.settle();

  const row = part(host, "catalogue-alpha-row");
  assert.match(row.textContent, /GitHub did not answer\./);
  assert.ok(row.find("p").some((node) => node.getAttribute("role") === "alert"));
  assert.notEqual((host.byId("skill-flow") as unknown as { open: boolean } | null)?.open, true);
  assert.equal(part(host, "catalogue-alpha-install").disabled, false, "the owner can try again");
  stop();
});

test("Copy from this computer lists the folders, copies only one that is not in the library, and installs the copy with its reviewed fingerprint", async () => {
  const { host, stop } = open({ globals: [globalOf("local-one"), globalOf("in-lib", { in_library: true }), globalOf("bad", { damaged: "a link that goes nowhere" })] });
  await page.settle();

  assert.ok(host.find("h2").some((node) => node.textContent === "Copy from this computer (3)"));
  assert.ok(host.byId("skill-copy-local-one"));
  assert.equal(host.byId("skill-copy-in-lib"), null);
  assert.equal(host.byId("skill-copy-bad"), null);
  assert.match(rowText(host, "skill-global-bad"), /Cannot read|Cannot be read: a link that goes nowhere\./);
  assert.match(rowText(host, "skill-global-in-lib"), /Already in the library\./);

  server.command = () => ({ status: 200, body: { accepted: true, result: reviewResult("local-one") } });
  part(host, "skill-copy-local-one").fire("click");
  await page.settle();
  assert.deepEqual(sent()[0], { type: "skill.copy_global", payload: { name: "local-one" } });
  assert.equal(part(host, "skill-flow-install").textContent, "Copy this skill");

  server.command = () => ({ status: 200, body: { accepted: true, result: skillOf("local-one", { source: "installed" }) } });
  part(host, "skill-flow-install").fire("click");
  await page.settle();
  assert.deepEqual(sent()[1], { type: "skill.copy_global", payload: { name: "local-one", hash: "f".repeat(64) } });
  stop();
});

test("a repository with several skills lists the folders, and picking one reviews that folder", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: { skill: null, skipped: [], asked: "", commit: "", choose: ["skills/pdf", "skills/xlsx"] } } });

  part(host, "skill-source-github").checked = true;
  part(host, "skill-source-github").fire("change");
  part(host, "skill-value").value = "https://github.com/acme/skills";
  part(host, "skill-value").fire("input");
  part(host, "skill-install-form").fire("submit");
  await page.settle();

  assert.deepEqual(sent()[0], { type: "skill.preview", payload: { github: { source: "acme/skills", path: "", ref: "" } } });
  assert.equal(part(host, "skill-review-title").textContent, "Choose a skill");
  assert.equal(host.find("button").filter((node) => node.getAttribute("data-folder") !== null).length, 2);
  assert.equal(host.byId("skill-install"), null, "nothing can be installed before a skill is picked");

  server.command = () => ({ status: 200, body: { accepted: true, result: reviewResult("pdf") } });
  host.find("button").find((node) => node.getAttribute("data-folder") === "skills/pdf")!.fire("click");
  await page.settle();

  assert.deepEqual(sent()[1], { type: "skill.preview", payload: { github: { source: "acme/skills", path: "skills/pdf", ref: "" } } });
  assert.equal(part(host, "skill-review-title").textContent, "Review before you install");
  assert.ok(host.byId("skill-install"));
  stop();
});

test("a catalogue name typed in the form is reviewed by name, and a malformed repository is explained before the engine is asked", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: reviewResult() } });

  part(host, "skill-source-catalogue").checked = true;
  part(host, "skill-source-catalogue").fire("change");
  part(host, "skill-value").value = "alpha";
  part(host, "skill-value").fire("input");
  part(host, "skill-install-form").fire("submit");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "skill.preview", payload: { catalogue: "alpha" } }]);

  part(host, "skill-source-github").checked = true;
  part(host, "skill-source-github").fire("change");
  part(host, "skill-value").value = "alpha";
  part(host, "skill-value").fire("input");
  part(host, "skill-install-form").fire("submit");
  await page.settle();
  assert.match(part(host, "skill-form-problem").textContent, /^Type the repository as owner\/name/);
  assert.equal(sent().length, 1);
  stop();
});

test("a review that left files out names them", async () => {
  const { host, stop } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: { ...reviewResult(), skipped: ["assets/big.bin: larger than 256 KB"] } } });

  await review(host, "text", "the text");

  assert.match(part(host, "skill-skipped").textContent, /assets\/big\.bin: larger than 256 KB/);
  stop();
});

test("a skill's description is clamped to two lines with the full text on hover, and Remove is the last button, set apart from Read", async () => {
  const { host, stop } = open();
  await page.settle();

  const row = rowOf(host, "my-skill");
  const description = row.find("p").find((node) => node.className === "skill-description")!;
  assert.equal(description.getAttribute("title"), description.textContent);
  const buttons = row.find("div").find((node) => node.className === "skill-buttons")!;
  assert.deepEqual(buttons.children.map((node) => (node as TestElement).getAttribute("id")), ["skill-text-my-skill", "skill-remove-my-skill"]);
  assert.equal(part(host, "skill-remove-my-skill").className, "quiet-danger");
  stop();
});
