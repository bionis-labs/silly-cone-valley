import assert from "node:assert/strict";
import { test } from "node:test";

import { floorOf } from "./floormodel.ts";
import { currentTab, parseRoute, phoneHrefOf, resolveRoute, rowsOf, routeHref, tabsOf } from "./mobilemodel.ts";
import { approval, inputOf, run, team } from "./testing/floorkit.ts";

test("the route is the first part of the hash and anything else is the inbox", () => {
  assert.deepEqual(parseRoute("#/inbox"), { screen: "inbox", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/floor"), { screen: "floor", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/talk/dinesh"), { screen: "talk", persona: "dinesh", part: null, item: null });
  assert.deepEqual(parseRoute("#/talk/big%20head"), { screen: "talk", persona: "big head", part: null, item: null });
  assert.deepEqual(parseRoute(""), { screen: "inbox", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/nowhere"), { screen: "inbox", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/floor/extra"), { screen: "floor", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/more"), { screen: "more", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/work"), { screen: "work", persona: null, part: "goals", item: null });
  assert.deepEqual(parseRoute("#/work/tasks"), { screen: "work", persona: null, part: "tasks", item: null });
  assert.deepEqual(parseRoute("#/goal/g1"), { screen: "goal", persona: null, part: null, item: "g1" });
  assert.deepEqual(parseRoute("#/goal"), { screen: "work", persona: null, part: "goals", item: null });
  assert.deepEqual(parseRoute("#/task/t1"), { screen: "task", persona: null, part: null, item: "t1" });
  assert.deepEqual(parseRoute("#/task"), { screen: "work", persona: null, part: "tasks", item: null });
  assert.equal(routeHref("task", "t 1"), "#/task/t%201");
  assert.deepEqual(parseRoute("#/projects"), { screen: "projects", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/runs"), { screen: "runs", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/record/notes/a%20b"), { screen: "record", persona: null, part: null, item: "notes/a b" });
  assert.deepEqual(parseRoute("#/record"), { screen: "records", persona: null, part: null, item: null });
  assert.equal(routeHref("record", "notes/a b"), "#/record/notes/a%20b");
  assert.equal(routeHref("records"), "#/records");
  assert.deepEqual(parseRoute("#/rooms"), { screen: "rooms", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/room/r%201"), { screen: "room", persona: null, part: null, item: "r 1" });
  assert.deepEqual(parseRoute("#/room"), { screen: "rooms", persona: null, part: null, item: null });
  assert.equal(routeHref("room", "r 1"), "#/room/r%201");
  for (const screen of ["rooms", "room"] as const) assert.equal(currentTab({ screen, persona: null, part: null, item: null }, "erlich"), "more");
  assert.deepEqual(parseRoute("#/person/dinesh"), { screen: "person", persona: "dinesh", part: null, item: null });
  assert.deepEqual(parseRoute("#/person"), { screen: "floor", persona: null, part: null, item: null });
  assert.equal(routeHref("person", "big head"), "#/person/big%20head");
  assert.equal(currentTab({ screen: "person", persona: "erlich", part: null, item: null }, "erlich"), "host");
  assert.equal(currentTab({ screen: "person", persona: "dinesh", part: null, item: null }, "erlich"), "floor");
  assert.equal(resolveRoute({ screen: "person", persona: "gone", part: null, item: null }, new Set(["dinesh"])).screen, "floor");
  for (const screen of ["projects", "runs", "records", "record"] as const) assert.equal(currentTab({ screen, persona: null, part: null, item: null }, "erlich"), "more");
  assert.equal(routeHref("goal", "a b"), "#/goal/a%20b");
  assert.deepEqual(parseRoute("#/work/other"), { screen: "work", persona: null, part: "goals", item: null });
  assert.deepEqual(parseRoute("#/talk"), { screen: "floor", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/talk/"), { screen: "floor", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/talk/%E0%A4%A"), { screen: "floor", persona: null, part: null, item: null });
});

test("a link names its screen and encodes the persona", () => {
  assert.equal(routeHref("inbox"), "#/inbox");
  assert.equal(routeHref("floor"), "#/floor");
  assert.equal(routeHref("talk", "dinesh"), "#/talk/dinesh");
  assert.equal(routeHref("talk", "big head"), "#/talk/big%20head");
  assert.equal(routeHref("talk"), "#/floor");
  assert.deepEqual(parseRoute(routeHref("talk", "a/b")), { screen: "talk", persona: "a/b", part: null, item: null });
});

test("a talk route for a persona who is not on the floor falls back to the floor list once the roster is known", () => {
  const route = parseRoute("#/talk/ghost");
  assert.deepEqual(resolveRoute(route, new Set(["erlich"])), { screen: "floor", persona: null, part: null, item: null });
  assert.deepEqual(resolveRoute(route, null), route);
  assert.deepEqual(resolveRoute(parseRoute("#/talk/erlich"), new Set(["erlich"])), { screen: "talk", persona: "erlich", part: null, item: null });
  assert.deepEqual(resolveRoute(parseRoute("#/inbox"), new Set()), { screen: "inbox", persona: null, part: null, item: null });
});

test("rows list who needs you first with the List's words and a link to their talk screen", () => {
  const view = floorOf(inputOf({ roster: team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\njared\tJared\tbuilder"), runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] }));
  const rows = rowsOf(view);
  assert.deepEqual(rows.map((row) => [row.name, row.state, row.word, row.needsYou]), [["Dinesh", "needs_you", "Needs you", true], ["Erlich", "idle", "Idle", false], ["Jared", "idle", "Idle", false]]);
  assert.equal(rows[0]!.href, "#/talk/dinesh");
  assert.equal(rows[0]!.id, "dinesh");
  assert.ok(rows[0]!.look);
});

test("an empty roster has no rows", () => {
  assert.deepEqual(rowsOf(floorOf(inputOf({ roster: [] }))), []);
});

test("the tab bar has Inbox, Floor, the host in the middle, Work and More, and no host tab when nobody is host", () => {
  assert.deepEqual(tabsOf("erlich", 3, "Erlich").map((tab) => [tab.id, tab.label, tab.href, tab.count]), [["inbox", "Inbox", "#/inbox", 3], ["floor", "Floor", "#/floor", 0], ["host", "Erlich", "#/talk/erlich", 0], ["work", "Work", "#/work/goals", 0], ["more", "More", "#/more", 0]]);
  assert.deepEqual(tabsOf("", 0).map((tab) => tab.id), ["inbox", "floor", "work", "more"]);
  assert.deepEqual(tabsOf("", 0, "Host", false).map((tab) => [tab.id, tab.href, tab.icon]), [["inbox", "#/inbox", "inbox"], ["floor", "#/floor", "floor"], ["host", "#/floor", null], ["work", "#/work/goals", "tasks"], ["more", "#/more", "more"]], "before the roster arrives the host's place is held, so the other tabs keep their size");
  assert.deepEqual(tabsOf("erlich", 0).map((tab) => tab.icon), ["inbox", "floor", null, "tasks", "more"]);
});

test("the current tab follows the screen, the host's own talk screen is the host tab and anyone else's is the Floor", () => {
  assert.equal(currentTab({ screen: "inbox", persona: null, part: null, item: null }, "erlich"), "inbox");
  assert.equal(currentTab({ screen: "floor", persona: null, part: null, item: null }, "erlich"), "floor");
  assert.equal(currentTab({ screen: "work", persona: null, part: "tasks", item: null }, "erlich"), "work");
  assert.equal(currentTab({ screen: "more", persona: null, part: null, item: null }, "erlich"), "more");
  assert.equal(currentTab({ screen: "talk", persona: "erlich", part: null, item: null }, "erlich"), "host");
  assert.equal(currentTab({ screen: "talk", persona: "dinesh", part: null, item: null }, "erlich"), "floor");
  assert.equal(currentTab({ screen: "talk", persona: "erlich", part: null, item: null }, ""), "floor");
});

test("a talk route keeps everything after the first slash as the persona, a query suffix stays in it, and a trailing slash is part of it", () => {
  assert.deepEqual(parseRoute("#/talk/a/b"), { screen: "talk", persona: "a/b", part: null, item: null });
  assert.deepEqual(parseRoute("#/talk/dinesh?x"), { screen: "talk", persona: "dinesh?x", part: null, item: null });
  assert.deepEqual(parseRoute("#/talk/dinesh/"), { screen: "talk", persona: "dinesh/", part: null, item: null });
  assert.deepEqual(parseRoute("#/floor?x"), { screen: "inbox", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/needs/"), { screen: "inbox", persona: null, part: null, item: null });
});

test("the creation and edit routes parse, build back the same link, and fall back to the inbox when they name nothing", () => {
  for (const [hash, screen] of [["#/new/goal", "goalnew"], ["#/new/task", "tasknew"], ["#/new/room", "roomnew"]] as const) {
    assert.deepEqual(parseRoute(hash), { screen, persona: null, part: null, item: null });
    assert.equal(routeHref(screen), hash);
  }
  assert.deepEqual(parseRoute("#/edit/task/t%201"), { screen: "taskedit", persona: null, part: null, item: "t 1" });
  assert.equal(routeHref("taskedit", "t 1"), "#/edit/task/t%201");
  assert.deepEqual(parseRoute("#/edit/record/decisions/2026-11-28-a"), { screen: "recordedit", persona: null, part: null, item: "decisions/2026-11-28-a" });
  assert.equal(routeHref("recordedit", "decisions/2026-11-28-a"), "#/edit/record/decisions/2026-11-28-a");
  for (const hash of ["#/new", "#/new/team", "#/edit", "#/edit/task", "#/edit/task/", "#/edit/skill/x"]) assert.equal(parseRoute(hash).screen, "inbox", hash);
});

test("the creation and edit screens sit under Work, or under More for war rooms and records", () => {
  for (const screen of ["goalnew", "tasknew", "taskedit"] as const) assert.equal(currentTab({ screen, persona: null, part: null, item: null }, "erlich"), "work");
  for (const screen of ["roomnew", "recordedit"] as const) assert.equal(currentTab({ screen, persona: null, part: null, item: null }, "erlich"), "more");
});

test("the add-a-persona route parses, builds back and sits under the Floor tab", () => {
  assert.deepEqual(parseRoute("#/new/person"), { screen: "personnew", persona: null, part: null, item: null });
  assert.equal(routeHref("personnew"), "#/new/person");
  assert.equal(currentTab({ screen: "personnew", persona: null, part: null, item: null }, "erlich"), "floor");
});

test("the Knowledge and Skills routes parse, build back and sit under More", () => {
  assert.deepEqual(parseRoute("#/knowledge"), { screen: "knowledge", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/knowledge?author=jared&retired=1"), { screen: "knowledge", persona: null, part: null, item: "author=jared&retired=1" });
  assert.deepEqual(parseRoute("#/knowledge/knowledge/p1/api/pg"), { screen: "entry", persona: null, part: null, item: "knowledge/p1/api/pg" });
  assert.deepEqual(parseRoute("#/skills"), { screen: "skills", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/footprint"), { screen: "footprint", persona: null, part: null, item: null });
  assert.equal(routeHref("footprint"), "#/footprint");
  assert.deepEqual(parseRoute("#/new/entry"), { screen: "entrynew", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/new/skill"), { screen: "skillnew", persona: null, part: null, item: null });
  assert.deepEqual(parseRoute("#/edit/entry/knowledge/p1/api/pg"), { screen: "entryedit", persona: null, part: null, item: "knowledge/p1/api/pg" });
  assert.equal(routeHref("knowledge"), "#/knowledge");
  assert.equal(routeHref("skills"), "#/skills");
  assert.equal(routeHref("entrynew"), "#/new/entry");
  assert.equal(routeHref("skillnew"), "#/new/skill");
  assert.equal(routeHref("entry", "knowledge/p1/api/pg"), "#/knowledge/knowledge/p1/api/pg");
  assert.equal(routeHref("entryedit", "knowledge/p1/api/pg"), "#/edit/entry/knowledge/p1/api/pg");
  for (const screen of ["knowledge", "entry", "entrynew", "entryedit", "skills", "skillnew", "footprint"] as const) assert.equal(currentTab({ screen, persona: null, part: null, item: null }, "erlich"), "more", screen);
});

test("the phone reads the search screen and a talk screen opened at a message", () => {
  assert.equal(parseRoute("#/search?q=alpha").screen, "search");
  assert.equal(currentTab(parseRoute("#/search"), "erlich"), "more");
  assert.deepEqual(parseRoute("#/talk/dinesh?at=12"), { screen: "talk", persona: "dinesh", part: null, item: "12" });
  assert.deepEqual(parseRoute("#/talk/dinesh"), { screen: "talk", persona: "dinesh", part: null, item: null });
});

test("a talk route that opens at a message is kept for someone who is not on the floor", () => {
  const route = parseRoute("#/talk/gone?at=12");
  assert.deepEqual(resolveRoute(route, new Set(["dinesh"])), route);
});

test("the project routes parse, build back, sit under More, and a desktop project link opens the phone's page", () => {
  assert.deepEqual(parseRoute("#/new/project"), { screen: "projectnew", persona: null, part: null, item: null });
  assert.equal(routeHref("projectnew"), "#/new/project");
  assert.deepEqual(parseRoute("#/project/p%201"), { screen: "project", persona: null, part: null, item: "p 1" });
  assert.equal(routeHref("project", "p 1"), "#/project/p%201");
  assert.equal(parseRoute("#/project/").screen, "projects");
  assert.equal(phoneHrefOf("#/projects/p"), "#/project/p");
  for (const screen of ["project", "projectnew"] as const) assert.equal(currentTab({ screen, persona: null, part: null, item: null }, "erlich"), "more");
});
