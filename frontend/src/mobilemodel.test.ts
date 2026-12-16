import assert from "node:assert/strict";
import { test } from "node:test";

import { floorOf } from "./floormodel.ts";
import { currentTab, parseRoute, resolveRoute, rowsOf, routeHref, tabsOf } from "./mobilemodel.ts";
import { approval, inputOf, run, team } from "./testing/floorkit.ts";

test("the route is the first part of the hash and anything else is the needs screen", () => {
  assert.deepEqual(parseRoute("#/needs"), { screen: "needs", persona: null });
  assert.deepEqual(parseRoute("#/people"), { screen: "people", persona: null });
  assert.deepEqual(parseRoute("#/talk/dinesh"), { screen: "talk", persona: "dinesh" });
  assert.deepEqual(parseRoute("#/talk/big%20head"), { screen: "talk", persona: "big head" });
  assert.deepEqual(parseRoute(""), { screen: "needs", persona: null });
  assert.deepEqual(parseRoute("#/floor"), { screen: "needs", persona: null });
  assert.deepEqual(parseRoute("#/people/extra"), { screen: "people", persona: null });
  assert.deepEqual(parseRoute("#/talk"), { screen: "people", persona: null });
  assert.deepEqual(parseRoute("#/talk/"), { screen: "people", persona: null });
  assert.deepEqual(parseRoute("#/talk/%E0%A4%A"), { screen: "people", persona: null });
});

test("a link names its screen and encodes the persona", () => {
  assert.equal(routeHref("needs"), "#/needs");
  assert.equal(routeHref("people"), "#/people");
  assert.equal(routeHref("talk", "dinesh"), "#/talk/dinesh");
  assert.equal(routeHref("talk", "big head"), "#/talk/big%20head");
  assert.equal(routeHref("talk"), "#/people");
  assert.deepEqual(parseRoute(routeHref("talk", "a/b")), { screen: "talk", persona: "a/b" });
});

test("a talk route for a persona who is not on the floor falls back to the people list once the roster is known", () => {
  const route = parseRoute("#/talk/ghost");
  assert.deepEqual(resolveRoute(route, new Set(["erlich"])), { screen: "people", persona: null });
  assert.deepEqual(resolveRoute(route, null), route);
  assert.deepEqual(resolveRoute(parseRoute("#/talk/erlich"), new Set(["erlich"])), { screen: "talk", persona: "erlich" });
  assert.deepEqual(resolveRoute(parseRoute("#/needs"), new Set()), { screen: "needs", persona: null });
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

test("the tab bar has Needs you and People, and a Host tab only when a host is on the floor", () => {
  assert.deepEqual(tabsOf("erlich", 3).map((tab) => [tab.id, tab.label, tab.href, tab.count]), [["needs", "Needs you", "#/needs", 3], ["people", "People", "#/people", 0], ["host", "Host", "#/talk/erlich", 0]]);
  assert.deepEqual(tabsOf("", 0).map((tab) => tab.id), ["needs", "people"]);
});

test("the current tab follows the screen and the host's own talk screen is the Host tab", () => {
  assert.equal(currentTab({ screen: "needs", persona: null }, "erlich"), "needs");
  assert.equal(currentTab({ screen: "people", persona: null }, "erlich"), "people");
  assert.equal(currentTab({ screen: "talk", persona: "erlich" }, "erlich"), "host");
  assert.equal(currentTab({ screen: "talk", persona: "dinesh" }, "erlich"), "people");
  assert.equal(currentTab({ screen: "talk", persona: "erlich" }, ""), "people");
});

test("a talk route keeps everything after the first slash as the persona, a query suffix stays in it, and a trailing slash is part of it", () => {
  assert.deepEqual(parseRoute("#/talk/a/b"), { screen: "talk", persona: "a/b" });
  assert.deepEqual(parseRoute("#/talk/dinesh?x"), { screen: "talk", persona: "dinesh?x" });
  assert.deepEqual(parseRoute("#/talk/dinesh/"), { screen: "talk", persona: "dinesh/" });
  assert.deepEqual(parseRoute("#/people?x"), { screen: "needs", persona: null });
  assert.deepEqual(parseRoute("#/needs/"), { screen: "needs", persona: null });
});
