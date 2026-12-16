import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import {
  barsOf, biggestOf, busiestLine, fileNameOf, headNumbers, isQuiet, longestLine, pageHtml, parseWrap, rangeLabel, reviewerLine, roomsSummary, tokensFrom, weekTitle, type Wrap,
} from "./wrapmodel.ts";

const wire = JSON.parse(readFileSync(new URL("../../drivers/httpapi/testdata/wrap_wire.json", import.meta.url), "utf8")) as Record<string, unknown>;

const names = (id: string) => ({ dinesh: "Dinesh", gilfoyle: "Gilfoyle", jared: "Jared" })[id] ?? id;

function sample(change: Partial<Wrap> = {}): Wrap {
  return { ...parseWrap(wire)!, ...change };
}

test("the pinned wire sample from the engine parses", () => {
  const wrap = parseWrap(wire);

  assert.ok(wrap);
  assert.equal(wrap.week, "2026-W50");
  assert.equal(wrap.days.length, 7);
  assert.equal(wrap.verified, 1);
  assert.equal(wrap.rooms[0]?.ending, "agreed");
  assert.equal(wrap.longest, null);
});

test("a wire that lacks a part, has the wrong number of days or an unknown ending is refused", () => {
  assert.equal(parseWrap(null), null);
  assert.equal(parseWrap({ ...wire, days: (wire.days as unknown[]).slice(1) }), null);
  assert.equal(parseWrap({ ...wire, rooms: [{ ...(wire.rooms as object[])[0], ending: "won" }] }), null);
  assert.equal(parseWrap({ ...wire, busiest: { count: -1, personas: [] } }), null);
  assert.equal(parseWrap({ ...wire, longest: { streak: 3 } }), null);
  assert.equal(parseWrap({ ...wire, verified: undefined }), null);
});

test("a week reads as a range in words, across a month and across a year", () => {
  assert.equal(rangeLabel("2026-12-07", "2026-12-13"), "7 to 13 December 2026");
  assert.equal(rangeLabel("2026-11-30", "2026-12-06"), "30 November to 6 December 2026");
  assert.equal(rangeLabel("2026-12-28", "2027-01-03"), "28 December 2026 to 3 January 2027");
  assert.equal(weekTitle(sample({ current: true })), "This week so far, 7 to 13 December 2026");
});

test("the bar strip scales to the busiest day, keeps a sliver for any activity and says every number in words", () => {
  const bars = barsOf(sample().days);

  assert.equal(bars.length, 7);
  assert.equal(bars[2]?.percent, 100);
  assert.equal(bars[0]?.percent, 50);
  assert.equal(bars[1]?.percent, 0);
  assert.equal(bars[2]?.spoken, "Wednesday 9 December: 2 task runs started, 1 task verified, 0 goals shipped.");
  assert.equal(bars[0]?.label, "Mon 7");
  const lopsided = barsOf(sample().days.map((day, i) => ({ ...day, starts: i === 0 ? 1000 : i === 1 ? 1 : 0 })));
  assert.equal(lopsided[1]?.percent, 6);
});

test("the head numbers are goals shipped, tasks verified and war rooms", () => {
  assert.deepEqual(headNumbers(sample()), [{ label: "Goals shipped", value: 1 }, { label: "Tasks verified", value: 1 }, { label: "War rooms", value: 1 }]);
});

test("the busiest line names one person or all who tied, and says nothing for nobody", () => {
  assert.equal(busiestLine({ count: 12, personas: ["dinesh"] }, names), "Dinesh started the most: 12 task runs.");
  assert.equal(busiestLine({ count: 1, personas: ["dinesh", "gilfoyle", "jared"] }, names), "Dinesh, Gilfoyle and Jared tied for the most: 1 task run each.");
  assert.equal(busiestLine({ count: 0, personas: [] }, names), null);
  assert.equal(reviewerLine({ count: 3, personas: ["jared"] }, names), "Jared gave the most review verdicts: 3 reviews.");
});

test("the biggest goal is marked only when the engine named one", () => {
  const wrap = sample();

  assert.equal(biggestOf(wrap), null);
  assert.equal(biggestOf({ ...wrap, biggestGoal: wrap.shipments[0]!.goal })?.goal, wrap.shipments[0]!.goal);
});

test("a week is quiet only when nothing at all was counted", () => {
  assert.equal(isQuiet(sample()), false);
  assert.equal(isQuiet(sample({ verified: 0, shipments: [], rooms: [], decisions: [], busiest: { count: 0, personas: [] }, days: sample().days.map((day) => ({ ...day, starts: 0 })) })), true);
});

test("room endings are summed in words", () => {
  const room = (ending: "agreed" | "escalated") => ({ id: "r", kind: "owner", topic: "", parties: [], ending });

  assert.equal(roomsSummary([room("agreed"), room("agreed"), room("escalated")]), "3 war rooms opened: 2 agreed, 1 escalated to you.");
  assert.equal(roomsSummary([]), "");
});

test("the longest Always Blue game says whether it was played this week or is the board's all-time best", () => {
  const at = "2026-12-09T15:00:00Z";

  assert.equal(longestLine({ streak: 12, players: ["dinesh", "gilfoyle"], at, thisWeek: true }, names), "The longest game on the board was played this week: 12 blue throws, with Dinesh and Gilfoyle.");
  assert.match(longestLine({ streak: 1, players: ["jared"], at, thisWeek: false }, names), /^The board's longest game, from \d+ December 2026: 1 blue throw, with Jared\.$/);
});

const html = (wrap: Wrap) => pageHtml(wrap, { nameOf: names, bustOf: (id) => (id === "dinesh" ? "data:image/png;base64,AAAA" : null), tokens: tokensFrom(() => "") });

test("the saved page is one self-contained document with no address anywhere that a browser would fetch", () => {
  const full = sample({ longest: { streak: 4, players: ["dinesh"], at: "2026-12-09T15:00:00Z", thisWeek: true } });
  const text = html(full);

  assert.ok(text.startsWith("<!doctype html>"));
  assert.doesNotMatch(text, /https?:|\/\/|url\(|@import|<link|<script|<iframe|<img[^>]*src="(?!data:)/i);
  assert.match(text, /<img alt="" src="data:image\/png;base64,AAAA">/);
  assert.ok(text.includes("Weekly wrap"));
  assert.ok(text.includes("7 to 13 December 2026"));
  assert.ok(text.includes("Tabs or spaces"));
  assert.ok(text.includes("Dinesh started the most: 2 task runs."));
});

test("text from the engine and the persona names are escaped in the saved page", () => {
  const wrap = sample({ rooms: [{ id: "r", kind: "owner", topic: "<script>alert(1)</script>", parties: [], ending: "open" }] });
  const text = pageHtml(wrap, { nameOf: () => "<b>x</b>", bustOf: () => null, tokens: tokensFrom(() => "red; } body { background: url(http://evil)") });

  assert.ok(!text.includes("<script>alert"));
  assert.ok(text.includes("&lt;script&gt;alert(1)&lt;/script&gt;"));
  assert.doesNotMatch(text, /url\(/i);
  assert.ok(!text.includes("http://evil"));
});

test("a quiet week saves as a page that says so", () => {
  const quiet = sample({ verified: 0, shipments: [], rooms: [], decisions: [], busiest: { count: 0, personas: [] }, days: sample().days.map((day) => ({ ...day, starts: 0, verified: 0, shipped: 0 })) });

  assert.ok(html(quiet).includes("Nothing was shipped, verified, argued out or decided from 7 to 13 December 2026."));
});

test("the saved file is named after the week", () => {
  assert.equal(fileNameOf(sample()), "silly-cone-valley-wrap-2026-W50.html");
});

test("the page's colours come from the app's tokens and fall back to Blue where a token is empty", () => {
  const tokens = tokensFrom((name) => (name === "--primary" ? " #123456 " : ""));

  assert.equal(tokens["--primary"], "#123456");
  assert.equal(tokens["--bg"], "#f4f8fd");
  assert.ok(html(sample()).includes("--bg:#f4f8fd"));
});
