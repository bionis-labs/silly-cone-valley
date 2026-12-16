import assert from "node:assert/strict";
import { test } from "node:test";

import { ApiError, messageOf } from "./api.ts";
import {
  bulkPayload,
  bulkProgressText,
  bulkResultText,
  bulkScopeOptions,
  bulkSummaryText,
  hashesOf,
  catalogueCountText,
  catalogueGroups,
  catalogueRoles,
  globalSkillState,
  installedToast,
  parseGithub,
  payloadOf,
  recommendedGroups,
  requestOf,
  reviewOriginText,
  defaultNote,
  notRefreshedText,
  enabledNames,
  fileCountText,
  originText,
  rolesText,
  sizeText,
  skillProblem,
  switchHint,
  switchState,
} from "./skillsmodel.ts";
import { dineshSkills, entryOf, globalOf, library, mine, skillOf, smallChanges, snapshotOf, testFirst } from "./testing/skillskit.ts";

test("sizes are rounded to a kilobyte and a tiny file is under one", () => {
  assert.equal(sizeText(0), "under 1 KB");
  assert.equal(sizeText(1023), "under 1 KB");
  assert.equal(sizeText(1536), "2 KB");
  assert.equal(sizeText(51200), "50 KB");
  assert.equal(fileCountText(1), "1 file");
  assert.equal(fileCountText(3), "3 files");
});

test("roles are named in plain plural words", () => {
  assert.equal(rolesText(["reviewer"]), "reviewers");
  assert.equal(rolesText(["builder", "devops"]), "builders and devops");
  assert.equal(rolesText(["researcher", "legal", "growth"]), "researchers, legal and growth");
  assert.equal(rolesText(["host"]), "the host");
  assert.equal(rolesText(["something-new"]), "something-new");
});

test("a shipped skill says who has it on by default and an installed one says it is off", () => {
  assert.equal(defaultNote(smallChanges), "On by default for builders and devops.");
  assert.equal(defaultNote(mine), "Off for every persona until you switch it on.");
  assert.equal(defaultNote(skillOf("x", { default_roles: [] })), "Off for every persona until you switch it on.");
});

test("the source of a skill is told in words, with the date for what was installed", () => {
  assert.equal(originText(smallChanges.origin), "Ships with the app and is updated with it.");
  assert.match(originText({ kind: "text", detail: "", at: "2026-12-03T10:00:00Z" }), /^Installed on .*2026.* from pasted text\.$/);
  assert.equal(originText({ kind: "address", detail: "https://x.example/SKILL.md", at: null }), "Installed from https://x.example/SKILL.md.");
  assert.equal(originText({ kind: "folder", detail: "/Users/me/a\u202eb", at: null }), "Installed from the folder /Users/me/a<U+202E>b.");
});

test("a switch is on when the persona has it, and says whether that is the role's default or the owner's choice", () => {
  const on = switchState(smallChanges, dineshSkills);
  assert.deepEqual(on, { on: true, byDefault: true, reason: "" });
  assert.equal(switchHint(smallChanges, on), "On by default for their role.");

  const chosen = switchState(mine, { ...dineshSkills, enabled: ["my-skill"] });
  assert.equal(switchHint(mine, chosen), "Switched on by you.");

  const off = switchState(testFirst, { ...dineshSkills, enabled: [] });
  assert.equal(switchHint(testFirst, off), "Off. You switched it off, though it is on by default for their role.");
  assert.equal(switchHint(mine, switchState(mine, { ...dineshSkills, enabled: [] })), "");
});

test("a switch that cannot be turned on says why, and there is no cap on how many are on", () => {
  const modified = skillOf("tampered", { source: "installed", modified: true });
  assert.match(switchState(modified, { ...dineshSkills, enabled: [] }).reason, /^Changed outside the app since it was installed/);
  assert.equal(switchState(modified, { ...dineshSkills, enabled: ["tampered"] }).reason, "", "one that is already on can always be switched off");

  const many = { ...dineshSkills, enabled: Array.from({ length: 30 }, (_, i) => `s-${i}`) };
  assert.equal(switchState(mine, many).reason, "", "a thirty-first can be switched on");
});

test("a problem from the engine loses its field name and its invalid prefix", () => {
  assert.equal(skillProblem(new ApiError(400, "invalid", "files: there is no SKILL.md at the top of the skill", "files"), messageOf), "there is no SKILL.md at the top of the skill");
  assert.equal(skillProblem(new ApiError(400, "invalid", "invalid: name the folder by its full path", undefined), messageOf), "name the folder by its full path");
  assert.equal(skillProblem(new ApiError(409, "conflict", "a skill called x is already installed."), messageOf), "a skill called x is already installed.");
  assert.equal(skillProblem(new TypeError("boom"), messageOf), "Can't reach the engine. Try again.");
});

test("the names of the personas that have a skill on come from the snapshot and fall back to the id", () => {
  const skill = skillOf("x", { enabled_for: ["dinesh", "ghost"] });
  assert.deepEqual(enabledNames(skill, [dineshSkills]), ["Dinesh", "ghost"]);
});

test("a GitHub repository is read from owner/name or from a github.com address, with a folder and a ref when the address has them", () => {
  assert.deepEqual(parseGithub("anthropics/skills"), { source: "anthropics/skills", path: "", ref: "" });
  assert.deepEqual(parseGithub(" https://github.com/anthropics/skills.git/ "), { source: "anthropics/skills", path: "", ref: "" });
  assert.deepEqual(parseGithub("https://github.com/anthropics/skills/tree/main/skills/pdf"), { source: "anthropics/skills", ref: "main", path: "skills/pdf" });
  assert.equal(parseGithub("skills"), null);
  assert.equal(parseGithub("anthropics/skills/pdf"), null);
  assert.equal(parseGithub("https://example.com/a/b"), null);
  assert.equal(parseGithub("a b/c"), null);
});

test("each source becomes one request, and an empty or malformed one says what to type", () => {
  assert.deepEqual(requestOf("folder", { value: "/a/b", path: "", ref: "" }), { kind: "folder", value: "/a/b" });
  assert.deepEqual(requestOf("catalogue", { value: " test-first ", path: "", ref: "" }), { kind: "catalogue", name: "test-first" });
  assert.deepEqual(requestOf("github", { value: "a/b", path: " x/y ", ref: "v1" }), { kind: "github", source: "a/b", path: "x/y", ref: "v1" });
  assert.equal(requestOf("github", { value: "nope", path: "", ref: "" }), "Type the repository as owner/name, like anthropics/skills, or paste its github.com address.");
  assert.equal(requestOf("catalogue", { value: " ", path: "", ref: "" }), "Type the name of a catalogue skill first.");
  assert.equal(requestOf("text", { value: "  ", path: "", ref: "" }), "Paste the text of SKILL.md first.");
  assert.equal(requestOf("folder", { value: "", path: "", ref: "" }), "Type the full path of the folder first.");
  assert.equal(requestOf("address", { value: "", path: "", ref: "" }), "Type the address first.");
  assert.equal(requestOf("github", { value: "", path: "", ref: "" }), "Type the repository first, like anthropics/skills.");
});

test("a request is sent in the shape the engine reads", () => {
  assert.deepEqual(payloadOf({ kind: "text", value: "t" }), { source: "text", value: "t" });
  assert.deepEqual(payloadOf({ kind: "catalogue", name: "x" }), { catalogue: "x" });
  assert.deepEqual(payloadOf({ kind: "global", name: "x" }), { name: "x" });
  assert.deepEqual(payloadOf({ kind: "github", source: "a/b", path: "", ref: "" }), { github: { source: "a/b", path: "", ref: "" } });
});

test("a review names the repository, folder and commit of a catalogue skill and says the computer's folder is only read", () => {
  const origin = { kind: "catalogue" as const, detail: "", at: null, source: "acme/skills", path: "pdf", commit: "0123456789abcdef0123" };
  assert.equal(reviewOriginText(origin, ""), "From acme/skills, the folder pdf, commit 0123456789ab.");
  assert.equal(reviewOriginText({ ...origin, kind: "github", path: "." }, ""), "From acme/skills, commit 0123456789ab.");
  assert.match(reviewOriginText({ ...origin, kind: "global" }, ""), /never changes it/);
});

const entries = [
  entryOf("alpha", { source: "acme/one", roles: [{ role: "builder", tier: "core" }, { role: "qa", tier: "also" }] }),
  entryOf("beta", { source: "acme/one", installed: true, roles: [{ role: "builder", tier: "also" }] }),
  entryOf("gamma", { source: "zeta/two", user_run: true, roles: [{ role: "qa", tier: "core" }] }),
];

test("the catalogue groups by source repository or by role, core first, and a search or a role narrows it", () => {
  const bySource = catalogueGroups(entries, { by: "source", role: "", text: "" });
  assert.deepEqual(bySource.map((g) => [g.title, g.entries.map((e) => e.entry.name), g.installed]), [["acme/one", ["alpha", "beta"], 1], ["zeta/two", ["gamma"], 0]]);
  const byRole = catalogueGroups(entries, { by: "role", role: "", text: "" });
  assert.deepEqual(byRole.map((g) => [g.title, g.entries.map((e) => `${e.entry.name}:${e.tier}`)]), [["Builders", ["alpha:core", "beta:also"]], ["Testers", ["gamma:core", "alpha:also"]]]);
  assert.deepEqual(catalogueGroups(entries, { by: "source", role: "qa", text: "" }).flatMap((g) => g.entries.map((e) => e.entry.name)), ["alpha", "gamma"]);
  assert.deepEqual(catalogueGroups(entries, { by: "source", role: "", text: " ZETA " }).flatMap((g) => g.entries.map((e) => e.entry.name)), ["gamma"]);
  assert.deepEqual(catalogueGroups(entries, { by: "source", role: "", text: "nothing" }), []);
  assert.deepEqual(catalogueRoles(entries), ["builder", "qa"]);
  assert.equal(catalogueCountText(3, 3), "3 skills");
  assert.equal(catalogueCountText(1, 3), "1 of 3 skills");
});

test("a persona's skills fall in four groups: platform, core, also, and the rest of the library; an installed one is a switch, a missing one is an install", () => {
  const platform = skillOf("hand-in-your-work", { default_roles: ["builder"] });
  const unrelated = skillOf("review-security", { default_roles: ["reviewer"] });
  const installedAlpha = skillOf("alpha", { source: "installed", default_roles: ["builder"] });
  const snapshot = snapshotOf([platform, unrelated, installedAlpha, mine], [dineshSkills], [
    entryOf("alpha", { installed: true, roles: [{ role: "builder", tier: "core" }] }),
    entryOf("delta", { roles: [{ role: "builder", tier: "core" }] }),
    entryOf("epsilon", { roles: [{ role: "builder", tier: "also" }] }),
    entryOf("zeta", { roles: [{ role: "qa", tier: "core" }] }),
  ]);
  const groups = recommendedGroups(snapshot, "builder", new Set(["delta"]));

  assert.deepEqual(groups.map((g) => g.tier), ["platform", "core", "also", "other"]);
  assert.deepEqual(groups[0].rows.map((r) => r.skill?.id), ["hand-in-your-work"]);
  assert.deepEqual(groups[1].rows.map((r) => [r.skill?.id ?? null, r.entry?.name, "onComputer" in r ? r.onComputer : null]), [["alpha", "alpha", null], [null, "delta", true]]);
  assert.deepEqual(groups[2].rows.map((r) => [r.skill?.id ?? null, r.entry?.name]), [[null, "epsilon"]]);
  assert.deepEqual(groups[3].rows.map((r) => r.skill?.id), ["my-skill", "review-security"]);
  assert.deepEqual(recommendedGroups(snapshotOf([], [dineshSkills], []), "builder", new Set()), []);
});

test("an install toast says whether the skill is on or waits for a switch, and a global skill says what is wrong or where else it is", () => {
  assert.equal(installedToast("alpha", "core", "Dinesh"), "Installed alpha. It is on for Dinesh from their next run.");
  assert.equal(installedToast("alpha", "also", "Dinesh"), "Installed alpha. It is off for Dinesh until you switch it on.");
  assert.equal(globalSkillState(globalOf("x", { damaged: "a link that goes nowhere" })), "Cannot be read: a link that goes nowhere.");
  assert.equal(globalSkillState(globalOf("x", { in_library: true })), "Already in the library.");
  assert.equal(globalSkillState(globalOf("x", { in_catalogue: true })), "In the catalogue too, pinned to a commit.");
  assert.equal(globalSkillState(globalOf("x")), "");
  assert.equal(library().catalogue.length, 0);
});

test("the bulk scopes count the roles on the floor and all 11 roles", () => {
  const personas = [{ id: "a", name: "A", role: "builder", enabled: [] }, { id: "b", name: "B", role: "builder", enabled: [] }, { id: "c", name: "C", role: "qa", enabled: [] }];
  assert.deepEqual(bulkScopeOptions(personas), [{ value: "floor", label: "Roles on the floor now (2)" }, { value: "all", label: "All 11 roles" }]);
});

test("a bulk review is summarised by skills, repositories and size, and sends only its own hashes", () => {
  const item = (name: string, source: string, commit: string, size: number) => ({ name, description: "", source, path: name, commit, hash: `${name}-h`, size, skipped: [], roles: [] });
  const review = { items: [item("a", "o/r", "1", 1024 * 1024), item("b", "o/r", "1", 1024 * 1024), item("c", "o/s", "2", 0)], failed: [], left: [], size: 2 * 1024 * 1024 };
  assert.equal(bulkSummaryText(review), "3 skills from 2 repositories, 2.0 MB in all.");
  assert.deepEqual(hashesOf(review), { a: "a-h", b: "b-h", c: "c-h" });
  assert.equal(bulkSummaryText({ ...review, items: [item("a", "o/r", "1", 1)], size: 1 }), "1 skill from 1 repository, under 1 KB in all.");
});

test("progress and results read as short sentences", () => {
  assert.equal(bulkProgressText({ phase: "previewing", done: 3, total: 12 }, "Reading"), "Reading 3 of 12.");
  assert.equal(bulkProgressText({ phase: "previewing", done: 0, total: 0 }, "Reading"), "Reading.");
  assert.equal(bulkResultText({ installed: ["a", "b"], already: ["c"], failed: [] }), "Installed 2, 1 already there.");
  assert.equal(bulkResultText({ installed: [], already: [], failed: [{ name: "x", reason: "y" }] }), "Installed 0, 1 failed.");
  assert.deepEqual(bulkPayload({ scope: "role", role: "qa" }), { scope: "role", role: "qa" });
  assert.deepEqual(bulkPayload({ scope: "all" }), { scope: "all" });
});

test("a skill that could not be updated is named once, with how many and what happens next", () => {
  assert.equal(notRefreshedText(["ponytail"]), "One installed skill could not be updated from its source and may be missing files: ponytail. The app tries again each time it starts.");
  assert.equal(notRefreshedText(["a", "b"]), "2 installed skills could not be updated from their source and may be missing files: a, b. The app tries again each time it starts.");
});
