import assert from "node:assert/strict";
import { test } from "node:test";

import { floorOf } from "./floormodel.ts";
import { arrowTarget } from "./views/mini.ts";
import { earliest, gridOf, MAX_HEIGHT, messageText, quietNote, tilesOf } from "./minimodel.ts";
import { approval, inputOf, run, team } from "./testing/floorkit.ts";

test("a message to the shell is plain text the shell parses back", () => {
  assert.equal(messageText({ kind: "hide" }), "scv:hide");
  assert.equal(messageText({ kind: "open", href: "#/team/erlich" }), "scv:open #/team/erlich");
  assert.equal(messageText({ kind: "size", width: 412, height: 240 }), "scv:size 412 240");
});

test("tiles list who needs you first, then who works, then the rest, each with the List's words", () => {
  const view = floorOf(inputOf({ roster: team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\njared\tJared\tbuilder"), runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] }));
  const tiles = tilesOf(view);
  assert.deepEqual(tiles.map((tile) => [tile.name, tile.state, tile.word]), [["Dinesh", "needs_you", "Needs you"], ["Erlich", "idle", "Idle"], ["Jared", "idle", "Idle"]]);
  assert.equal(tiles[0]!.href, "#/team/dinesh");
});

test("an empty roster has no tiles and the host alone has one", () => {
  assert.deepEqual(tilesOf(floorOf(inputOf({ roster: [] }))), []);
  assert.equal(tilesOf(floorOf(inputOf({ roster: team("erlich\tErlich\thost") }))).length, 1);
});

test("the grid has three or four columns, grows by rows and stops growing at the maximum height", () => {
  assert.deepEqual([1, 2, 6, 7, 9, 10, 16].map((count) => gridOf(count).columns), [3, 3, 3, 3, 3, 4, 4]);
  assert.equal(gridOf(1).rows, 1);
  assert.equal(gridOf(16).rows, 4);
  assert.ok(gridOf(1).height < gridOf(6).height);
  assert.equal(gridOf(16).height, MAX_HEIGHT);
  assert.equal(gridOf(16).scrolls, true);
  assert.equal(gridOf(6).scrolls, false);
  assert.ok(gridOf(10).width > gridOf(9).width);
});

test("arrows rove through the tiles by row and column and stop at the ends", () => {
  assert.equal(arrowTarget("ArrowRight", 0, 5, 2), 1);
  assert.equal(arrowTarget("ArrowRight", 4, 5, 2), 4);
  assert.equal(arrowTarget("ArrowDown", 1, 5, 2), 3);
  assert.equal(arrowTarget("ArrowDown", 3, 5, 2), 4);
  assert.equal(arrowTarget("ArrowUp", 1, 5, 2), 0);
  assert.equal(arrowTarget("ArrowLeft", 0, 5, 2), 0);
  assert.equal(arrowTarget("End", 0, 5, 2), 4);
  assert.equal(arrowTarget("Home", 3, 5, 2), 0);
  assert.equal(arrowTarget("a", 3, 5, 2), null);
});

test("a quiet note appears only while the team cannot be shown", () => {
  assert.equal(quietNote("live", true), "");
  assert.equal(quietNote("connecting", false), "Loading the team…");
  assert.equal(quietNote("reconnecting", true), "The team can't be shown until the engine answers.");
});

test("the next wake is the earliest time that is set", () => {
  assert.equal(earliest([null, null]), null);
  assert.equal(earliest([null, 900, 400]), 400);
});
