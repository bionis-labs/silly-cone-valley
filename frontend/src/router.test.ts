import assert from "node:assert/strict";
import { test } from "node:test";

import { noFilters } from "./board.ts";
import { hrefOf, isRouteHash, parse } from "./router.ts";

test("every address parses back to where it came from", () => {
  assert.deepEqual(parse(hrefOf.floor), { name: "floor" });
  assert.equal(hrefOf.floor, "#/floor");
  assert.deepEqual(parse(hrefOf.runs), { name: "runs" });
  assert.deepEqual(parse(hrefOf.inbox), { name: "inbox" });
  assert.deepEqual(parse(hrefOf.team), { name: "team" });
  assert.deepEqual(parse(hrefOf.persona("bighead")), { name: "persona", id: "bighead" });
  assert.deepEqual(parse(hrefOf.profile("big head")), { name: "profile", id: "big head" });
  assert.equal(hrefOf.profile("bighead"), "#/team/bighead/profile");
  assert.deepEqual(parse("#/team/bighead/other"), { name: "persona", id: "bighead" });
  assert.deepEqual(parse(hrefOf.footprint), { name: "footprint" });
  assert.deepEqual(parse(hrefOf.settings), { name: "settings" });
  assert.deepEqual(parse(hrefOf.figure), { name: "figure" });
  assert.deepEqual(parse("#/settings/elsewhere"), { name: "settings" });
  assert.equal(hrefOf.settings, "#/settings");
  assert.deepEqual(parse(hrefOf.run("a b")), { name: "run", id: "a b" });
  assert.deepEqual(parse(hrefOf.projects), { name: "projects" });
  assert.deepEqual(parse(hrefOf.project("p 1")), { name: "project", id: "p 1" });
  assert.deepEqual(parse(hrefOf.tasks), { name: "tasks", filters: noFilters, create: false });
  assert.deepEqual(parse(hrefOf.tasksOf("g 1")), { name: "tasks", filters: { ...noFilters, goal: "g 1" }, create: false });
  assert.deepEqual(parse("#/tasks?goal="), { name: "tasks", filters: noFilters, create: false });
  const several = { ...noFilters, project: "p 1", persona: "dinesh", kind: "research" as const, size: "XL" as const, needsYou: true, group: "project" as const, goals: "board" as const };
  assert.deepEqual(parse(hrefOf.tasksWhere(several)), { name: "tasks", filters: several, create: false });
  assert.equal(hrefOf.tasksWhere({ goals: "board" }), "#/tasks?goals=board");
  assert.deepEqual(parse("#/tasks?kind=nonsense&size=huge&type=odd"), { name: "tasks", filters: noFilters, create: false });
  assert.equal(hrefOf.tasksWhere({}), "#/tasks");
  assert.deepEqual(parse(hrefOf.tasksNew), { name: "tasks", filters: noFilters, create: true });
  assert.deepEqual(parse("#/tasksx"), { name: "floor" });
  assert.deepEqual(parse(hrefOf.task("t 1")), { name: "task", id: "t 1" });
  assert.deepEqual(parse(hrefOf.goals), { name: "goals" });
  assert.deepEqual(parse(hrefOf.goal("g 1")), { name: "goal", id: "g 1" });
  assert.deepEqual(parse(hrefOf.skills), { name: "skills" });
  assert.equal(hrefOf.skills, "#/skills");
  assert.deepEqual(parse(hrefOf.usage), { name: "usage" });
  assert.deepEqual(parse(hrefOf.records), { name: "records", author: "" });
  assert.deepEqual(parse(hrefOf.recordsOf("c eleste")), { name: "records", author: "c eleste" });
  assert.deepEqual(parse(hrefOf.welcome()), { name: "welcome", step: null });
  assert.equal(hrefOf.welcome(), "#/welcome");
  assert.deepEqual(parse(hrefOf.welcome("host")), { name: "welcome", step: "host" });
  assert.equal(hrefOf.welcome("runtime"), "#/welcome/runtime");
});

test("a setup address with a step the flow does not have is the start of the flow", () => {
  assert.deepEqual(parse("#/welcome/nope"), { name: "welcome", step: null });
  assert.deepEqual(parse("#/welcome/"), { name: "welcome", step: null });
});

test("a record address keeps every segment of the record id, which is its path in the vault", () => {
  const id = "personas/dinesh/notes/20261127-093000-cache-keys";

  assert.equal(hrefOf.record(id), `#/records/${id}`);
  assert.deepEqual(parse(hrefOf.record(id)), { name: "record", id });
  assert.deepEqual(parse("#/records/decisions/2026-11-27-add-a-rate-limit"), { name: "record", id: "decisions/2026-11-27-add-a-rate-limit" });
  assert.deepEqual(parse("#/records/"), { name: "records", author: "" });
  assert.deepEqual(parse(hrefOf.record("standups/a b")), { name: "record", id: "standups/a b" });
});

test("an empty or unknown address opens the floor, and the activity list is still at its own address", () => {
  assert.deepEqual(parse(""), { name: "floor" });
  assert.deepEqual(parse("#"), { name: "floor" });
  assert.deepEqual(parse("#/"), { name: "floor" });
  assert.deepEqual(parse("#/nowhere"), { name: "floor" });
  assert.deepEqual(parse("#t=abc123"), { name: "floor" });
  assert.deepEqual(parse("#/runs"), { name: "runs" });
  assert.deepEqual(parse("#/runs/"), { name: "runs" });
  assert.deepEqual(parse(hrefOf.run("r1")), { name: "run", id: "r1" });
});

test("a malformed percent sequence does not throw: the segment stays as written, so the page says it does not exist", () => {
  assert.deepEqual(parse("#/records/%E0%A4%A"), { name: "record", id: "%E0%A4%A" });
  assert.deepEqual(parse("#/records/decisions/%E0%A4%A"), { name: "record", id: "decisions/%E0%A4%A" });
  assert.deepEqual(parse("#/runs/%zz"), { name: "run", id: "%zz" });
  assert.deepEqual(parse("#/tasks/%"), { name: "task", id: "%" });
  assert.deepEqual(parse("#/goals/%E0"), { name: "goal", id: "%E0" });
  assert.deepEqual(parse("#/team/%E0%A4%A"), { name: "persona", id: "%E0%A4%A" });
});

test("only an empty hash or one that starts with #/ is a page address, so a skip link or an anchor leaves the page alone", () => {
  for (const route of ["", "#/", "#/floor", "#/welcome/runtime", "#/records/a/b"]) assert.equal(isRouteHash(route), true, route);
  for (const other of ["#main", "#t=abc", "#", "#floor", "#/".slice(0, 1) + "welcome"]) assert.equal(isRouteHash(other), false, other);
});

test("the knowledge routes carry their filter in the query and an entry id in the path", () => {
  assert.deepEqual(parse("#/knowledge"), { name: "knowledge", filter: { level: "", project: "", root: "", author: "", create: false } });
  assert.deepEqual(parse(hrefOf.knowledge({ level: "global" })), { name: "knowledge", filter: { level: "global", project: "", root: "", author: "", create: false } });
  assert.deepEqual(parse(hrefOf.knowledge({ project: "p 1", root: "api", author: "jared", create: true })), { name: "knowledge", filter: { level: "", project: "p 1", root: "api", author: "jared", create: true } });
  assert.deepEqual(parse("#/knowledge?level=nonsense"), { name: "knowledge", filter: { level: "", project: "", root: "", author: "", create: false } });
  assert.equal(hrefOf.knowledge(), "#/knowledge");
  assert.deepEqual(parse(hrefOf.knowledgeEntry("knowledge/p-1/api/a b")), { name: "knowledgeEntry", id: "knowledge/p-1/api/a b" });
  assert.deepEqual(parse("#/knowledgeable"), { name: "floor" });
});

test("the weekly wrap is addressed by an optional week", () => {
  assert.deepEqual(parse(hrefOf.wrap()), { name: "wrap", week: "" });
  assert.deepEqual(parse(hrefOf.wrap("2026-W50")), { name: "wrap", week: "2026-W50" });
  assert.equal(hrefOf.wrap(), "#/wrap");
});

test("the city page is addressed by project id", () => {
  assert.deepEqual(parse(hrefOf.city("my project")), { name: "city", id: "my project" });
});

test("the search address carries the words and the person, and a chat address can point at a message", () => {
  assert.deepEqual(parse("#/search"), { name: "search", q: "", persona: "" });
  assert.deepEqual(parse(hrefOf.search("a & b?", "dinesh")), { name: "search", q: "a & b?", persona: "dinesh" });
  assert.deepEqual(parse(hrefOf.persona("dinesh", 12)), { name: "persona", id: "dinesh", at: 12 });
  assert.deepEqual(parse(hrefOf.persona("dinesh")), { name: "persona", id: "dinesh" });
});
