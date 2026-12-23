import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountWrap, type WrapEnv } from "./wrap.ts";

const page = installPage();
const { fake } = page;
const wire = JSON.parse(readFileSync(new URL("../../../drivers/httpapi/testdata/wrap_wire.json", import.meta.url), "utf8")) as Record<string, unknown>;

type Saved = { name: string; html: string };

function open(body: unknown = wire, status = 200) {
  page.reset({ "/api/v1/snapshot/wrap": () => ({ status, body }) });
  const store = new Store();
  const saved: Saved[] = [];
  const env: WrapEnv = { save: (name, html) => void saved.push({ name, html }), token: () => "", face: () => null };
  const host = new TestElement("section", fake);
  const stop = mountWrap(host as unknown as HTMLElement, store, "2026-W50", env);
  return { host, stop, saved };
}

const textOf = (host: TestElement) => host.textContent.replace(/\s+/g, " ");

test("the page asks for the week in the address and shows its range, the three numbers and a bar for each day", async () => {
  const { host, stop } = open();
  await page.settle();

  assert.equal(page.calls[0]?.path, "/api/v1/snapshot/wrap?week=2026-W50");
  assert.equal(host.find("h1")[0]?.textContent, "Weekly wrap");
  assert.ok(textOf(host).includes("7 to 13 December 2026"));
  const numbers = host.find("dd").map((node) => node.textContent);
  assert.ok(numbers.some((text) => text.includes("1")));
  const bars = host.find("ul").find((list) => list.getAttribute("aria-label") === "Task runs started, by day")!;
  assert.equal(bars.find("li").length, 7);
  assert.ok(bars.textContent.includes("Wednesday 9 December: 2 task runs started, 1 task verified, 0 goals shipped."));
  stop();
});

test("a bar's height is set through the style object, never an inline style attribute that the page's policy drops", async () => {
  const { host, stop } = open();
  await page.settle();

  const fills = host.find("span").filter((node) => node.className === "wrap-bar-fill");
  assert.equal(fills.length, 7);
  assert.ok(fills.every((node) => node.getAttribute("style") === null));
  assert.ok(fills.some((node) => node.style.height === "100%"));
  stop();
});

test("the week nav links to the previous week and the next, and hides next on the current week", async () => {
  const first = open();
  await page.settle();
  assert.equal(first.host.byId("wrap-previous")!.getAttribute("href"), "#/wrap/2026-W49");
  assert.equal(first.host.byId("wrap-next")!.getAttribute("href"), "#/wrap/2026-W51");
  assert.equal(first.host.byId("wrap-next")!.hidden, false);
  first.stop();

  const second = open({ ...wire, current: true, next: "" });
  await page.settle();
  assert.equal(second.host.byId("wrap-next")!.hidden, true);
  assert.ok(textOf(second.host).includes("This week so far"));
  second.stop();
});

test("a quiet week says so in one plain sentence and draws no bars", async () => {
  const days = (wire.days as { date: string }[]).map((day) => ({ date: day.date, verified: 0, shipped: 0, starts: 0 }));
  const { host, stop } = open({ ...wire, days, verified: 0, shipments: [], rooms: [], decisions: [], busiest: { count: 0, personas: [] }, reviewers: { count: 0, personas: [] }, biggest_goal: "" });
  await page.settle();

  assert.ok(textOf(host).includes("A quiet week"));
  assert.ok(textOf(host).includes("Nothing was shipped, verified, argued out or decided from 7 to 13 December 2026."));
  assert.equal(host.find("ul").filter((list) => list.getAttribute("aria-label") === "Task runs started, by day").length, 0);
  stop();
});

test("the longest Always Blue game is labelled all time when it was not played this week", async () => {
  const { host, stop } = open({ ...wire, longest: { streak: 9, players: ["dinesh", "gilfoyle"], at: "2026-11-03T15:00:00Z", this_week: false } });
  await page.settle();

  assert.ok(textOf(host).includes("Longest game on the board, all time"));
  assert.ok(textOf(host).includes("9 blue throws"));
  stop();
});

test("rooms link to the room and decisions to the record", async () => {
  const { host, stop } = open({ ...wire, decisions: [{ id: "decisions/use-tabs", title: "Use tabs" }] });
  await page.settle();

  const hrefs = host.find("a").map((link) => link.getAttribute("href"));
  assert.ok(hrefs.includes("#/rooms/55555555-5555-4555-8555-555555555555"));
  assert.ok(hrefs.includes("#/records/decisions/use-tabs"));
  stop();
});

test("Save as page hands the whole document to the browser under the week's name and says so once", async () => {
  const { host, stop, saved } = open();
  assert.equal(host.byId("wrap-save")!.disabled, true);
  await page.settle();
  assert.equal(host.byId("wrap-save")!.disabled, false);

  host.byId("wrap-save")!.fire("click");

  assert.equal(saved.length, 1);
  assert.equal(saved[0]!.name, "silly-cone-valley-wrap-2026-W50.html");
  assert.ok(saved[0]!.html.startsWith("<!doctype html>"));
  assert.doesNotMatch(saved[0]!.html, /https?:|url\(/);
  stop();
});

test("a failed read shows the engine's trouble with a Try again that reads again", async () => {
  const { host, stop } = open({ error: { code: "internal", message: "the log is unreadable" }, }, 500);
  await page.settle();

  assert.ok(textOf(host).includes("The week could not be read"));
  assert.equal(host.byId("wrap-save")!.disabled, true);
  const calls = page.calls.length;
  host.find("button").find((button) => button.textContent === "Try again")!.fire("click");
  await page.settle();
  assert.equal(page.calls.length, calls + 1);
  stop();
});

test("an answer the page cannot read is not drawn as a week", async () => {
  const { host, stop } = open({ week: "2026-W50" });
  await page.settle();

  assert.ok(textOf(host).includes("The engine sent something this page does not understand."));
  stop();
});

test("a partial read says the counts may be low", async () => {
  const { host, stop } = open({ ...wire, partial: true });
  await page.settle();

  assert.ok(textOf(host).includes("Only part of this week was read"));
  stop();
});

test("a room row has its own cells for name, who and outcome, and the Always Blue block has no line break", async () => {
  const { host, stop } = open({ ...wire, longest: { streak: 9, players: ["dinesh", "gilfoyle"], at: "2026-11-03T15:00:00Z", this_week: true } });
  await page.settle();

  const row = host.find("li").find((item) => item.className === "row wrap-room")!;
  assert.deepEqual(row.children.map((node) => (node as TestElement).className.split(" ")[0]), ["row-title", "row-meta", "chip"]);
  assert.equal(row.find("a")[0].getAttribute("title"), row.find("a")[0].textContent);
  assert.equal(host.find("br").length, 0);
  const blue = host.find("p").find((node) => node.className === "wrap-blue")!;
  assert.deepEqual(blue.children.map((node) => (node as TestElement).tag), ["strong", "span"]);
  stop();
});
