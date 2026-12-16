import assert from "node:assert/strict";
import { test } from "node:test";
import { grabOf, markerOf, marksOf, scrollAt, ticksOf, MIN_MARKER_PX, type Placed, type Scroll } from "./threadminimap.ts";

const at = (kind: Placed["kind"], top: number, runId = "r1"): Placed => ({ kind, runId, top });

test("every kind of thread item gets the tick of its own colour", () => {
  const marks = marksOf([at("owner", 0), at("persona", 10), at("ask", 20), at("share", 30), at("room", 40), at("goal", 50), at("task", 60), at("compaction", 70), at("queued", 80)]);

  assert.deepEqual(
    marks.map((mark) => mark.kind),
    ["owner", "reply", "ask", "share", "room", "card", "card", "compaction", "owner"],
  );
});

test("a run boundary is marked where the run changes, never at the first run or for an item with no run", () => {
  const marks = marksOf([at("persona", 0, "a"), at("goal", 100, ""), at("persona", 200, "a"), at("persona", 300, "b"), at("owner", 400, "b")]);

  assert.deepEqual(
    marks.map((mark) => [mark.kind, mark.top]),
    [["reply", 0], ["card", 100], ["reply", 200], ["run", 300], ["reply", 300], ["owner", 400]],
  );
});

test("a tick sits at the item's share of the content, snapped to the 2 pixel grid", () => {
  const ticks = ticksOf([{ kind: "ask", top: 0 }, { kind: "ask", top: 500 }, { kind: "ask", top: 1000 }], 1000, 200);

  assert.deepEqual(
    ticks.map((tick) => tick.y),
    [0, 100, 198],
  );
});

test("items that share a pixel row merge into one tick of the strongest kind and the count", () => {
  const ticks = ticksOf([{ kind: "reply", top: 100 }, { kind: "ask", top: 101 }, { kind: "owner", top: 102 }, { kind: "reply", top: 900 }], 1000, 100);

  assert.deepEqual(ticks, [
    { kind: "ask", y: 10, count: 3 },
    { kind: "reply", y: 90, count: 1 },
  ]);
});

test("a hundred items in a short strip never draw more ticks than the strip has rows", () => {
  const marks = Array.from({ length: 100 }, (_, index) => ({ kind: "reply" as const, top: index * 10 }));

  assert.ok(ticksOf(marks, 1000, 40).length <= 20);
});

test("no ticks without content or a track", () => {
  assert.deepEqual(ticksOf([{ kind: "reply", top: 0 }], 0, 100), []);
  assert.deepEqual(ticksOf([{ kind: "reply", top: 0 }], 100, 0), []);
});

const scroll = (top: number, content = 4000, view = 1000): Scroll => ({ content, view, top });

test("the viewport marker is the visible share of the strip and follows the scroll", () => {
  assert.deepEqual(markerOf(scroll(0), 400), { top: 0, height: 100 });
  assert.deepEqual(markerOf(scroll(3000), 400), { top: 300, height: 100 });
  assert.deepEqual(markerOf(scroll(1500), 400), { top: 150, height: 100 });
});

test("the marker never gets smaller than a grabbable size and has nothing to show when all of it fits", () => {
  assert.equal(markerOf(scroll(0, 100000, 500), 400)?.height, MIN_MARKER_PX);
  assert.equal(markerOf(scroll(0, 800, 800), 400), null);
  assert.equal(markerOf(scroll(0, 500, 800), 400), null);
});

test("a click on the strip scrolls so the viewport is centred on the spot", () => {
  const view = scroll(0);
  const grab = grabOf(200, view, 400);

  assert.equal(grab, 50);
  assert.equal(scrollAt(200, grab, view, 400), 1500);
});

test("a click past either end scrolls to that end", () => {
  const view = scroll(1500);

  assert.equal(scrollAt(0, 50, view, 400), 0);
  assert.equal(scrollAt(400, 50, view, 400), 3000);
});

test("a drag keeps the point of the marker that was grabbed under the pointer", () => {
  const view = scroll(1500);
  const marker = markerOf(view, 400)!;
  const grab = grabOf(marker.top + 10, view, 400);

  assert.equal(grab, 10);
  assert.equal(scrollAt(marker.top + 10, grab, view, 400), 1500);
  assert.equal(scrollAt(marker.top + 10 + 100, grab, view, 400), 2500);
});

test("scrolling the whole way and dragging back agree", () => {
  const view = scroll(0);
  const bottom = scrollAt(400, 50, view, 400);

  assert.equal(markerOf(scroll(bottom), 400)?.top, 300);
});
