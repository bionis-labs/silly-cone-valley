import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { AlwaysBlueBoard } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;
const realFetch = globalThis.fetch;
const realWarn = console.warn;

type Call = { url: string; method: string; key: string; type: string };

let calls: Call[];
let board: AlwaysBlueBoard;
let status: number;
let warned: unknown[][];

const empty: AlwaysBlueBoard = { version: 1, office: { games: 0, blue: 0, yellow: 0, longest: null }, ranking: [] };
const played: AlwaysBlueBoard = {
  version: 1,
  office: { games: 3, blue: 7, yellow: 3, longest: { streak: 4, players: ["jianyang", "gone"], at: "2026-12-03T10:00:00Z" } },
  ranking: [
    { persona: "jianyang", best: 4, games: 2, blue: 5, yellow: 1 },
    { persona: "erlich", best: 2, games: 3, blue: 2, yellow: 1 },
    { persona: "gone", best: 1, games: 1, blue: 0, yellow: 1 },
  ],
};

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
  calls = [];
  warned = [];
  board = played;
  status = 200;
  console.warn = (...args: unknown[]) => void warned.push(args);
  globalThis.fetch = (async (input: string | URL | Request, init?: RequestInit) => {
    if (String(input).startsWith("/api/v1/snapshot/usage")) return new Response(JSON.stringify({ windows: [] }), { status: 200, headers: { "Content-Type": "application/json" } });
    if (String(input).startsWith("/api/v1/snapshot/runs")) return new Response(JSON.stringify({ runs: [], next: 0 }), { status: 200, headers: { "Content-Type": "application/json" } });
    const headers = (init?.headers ?? {}) as Record<string, string>;
    const method = init?.method ?? "GET";
    const type = typeof init?.body === "string" ? (JSON.parse(init.body) as { type: string }).type : "";
    calls.push({ url: String(input), method, key: headers["Idempotency-Key"] ?? "", type });
    if (status !== 200) return new Response(JSON.stringify({ error: { code: "internal", message: "The board file could not be written." } }), { status, headers: { "Content-Type": "application/json" } });
    return new Response(JSON.stringify(board), { status: 200, headers: { "Content-Type": "application/json" } });
  }) as typeof fetch;
});

afterEach(async () => {
  for (let i = 0; i < 8; i++) await new Promise((resolve) => setImmediate(resolve));
  (globalThis as { window?: unknown }).window = realWindow;
  globalThis.fetch = realFetch;
  console.warn = realWarn;
});

const settle = async () => {
  for (let i = 0; i < 8; i++) await new Promise((resolve) => setImmediate(resolve));
};

function open(capabilities: string[] = ["snapshot.always_blue", "always_blue.record", "always_blue.reset"], connection: "live" | "connecting" = "live") {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: true, narrow: false, visible: true, width: 1000, height: 760, time: 1000 }, { floorView: "automatic", motion: "system" });
  const store = new Store();
  store.setCapabilities(capabilities);
  store.setConnection(connection);
  store.setPersonas(roster);
  store.load({ ...deskOf([]), as_of_seq: 1 }, null, { board: boardOf([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: [] } });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, host, store, stop };
}

const panel = (host: TestElement) => host.find("section").find((node) => node.className.split(" ").includes("floor-board"));
const rows = (host: TestElement) => panel(host)!.find("tbody")[0]?.find("tr").map((row) => [...row.find("th"), ...row.find("td")].map((cell) => cell.textContent)) ?? [];
const noControls = (host: TestElement) => {
  const section = panel(host)!;
  assert.equal(section.find("button").length, 0, "no button in the panel");
  assert.equal(section.find("dialog").length, 0, "no dialog in the panel");
  assert.doesNotMatch(section.textContent, /Reset|older figures|Figures from before|before 4 December/);
};
const reads = () => calls.filter((call) => call.method === "GET");

test("an engine without the board hides the panel and reads nothing", async () => {
  const h = open(["persona.set_desk"]);
  await settle();
  assert.equal(panel(h.host)!.hidden, true);
  assert.equal(calls.length, 0);
});

test("the panel is a labelled section on the Floor that reads the board once the connection is live", async () => {
  const h = open();
  await settle();
  const section = panel(h.host)!;
  assert.equal(section.hidden, false);
  assert.equal(section.tag, "section");
  assert.equal(section.getAttribute("aria-labelledby"), "floor-board-title");
  assert.equal(h.host.find("h2").find((node) => node.id === "floor-board-title")!.textContent, "Always Blue");
  assert.deepEqual(reads().map((call) => call.url), ["/api/v1/snapshot/always-blue"]);
});

test("nothing is read while the connection is not live, and the board is read when it goes live and again after a reconnect", async () => {
  const h = open(undefined, "connecting");
  await settle();
  assert.equal(reads().length, 0);
  assert.match(panel(h.host)!.textContent, /Loading the board\./);
  h.store.setConnection("live");
  await settle();
  assert.equal(reads().length, 1);
  h.store.setConnection("reconnecting");
  h.store.setConnection("live");
  await settle();
  assert.equal(reads().length, 2);
  h.store.setPersonas(roster);
  await settle();
  assert.equal(reads().length, 2, "a roster change is not a reload");
});

test("an empty board says nobody has played, shows no table and nothing to reset", async () => {
  board = empty;
  const h = open();
  await settle();
  const section = panel(h.host)!;
  assert.match(section.textContent, /Nobody has played Always Blue yet\./);
  assert.equal(section.find("table").length, 0);
  noControls(h.host);
});

test("the ranking is a table with a caption and column headers, one row per player in the engine's order, with names, not ids", async () => {
  const h = open();
  await settle();
  const section = panel(h.host)!;
  noControls(h.host);
  assert.doesNotMatch(section.textContent, /Longest game|games, |in a game with/, "no totals and no longest-game sentence, only the ranking");
  const table = section.find("table")[0];
  assert.equal(table.find("caption")[0].textContent, "Always Blue, ranked by best game");
  assert.deepEqual(table.find("th").filter((cell) => cell.getAttribute("scope") === "col").map((cell) => cell.textContent), ["Name", "Best"]);
  assert.deepEqual(rows(h.host), [["1. Jian-Yang", "4"], ["2. Erlich", "2"], ["3. gone", "1"]]);
  assert.ok(table.find("th").filter((cell) => cell.getAttribute("scope") === "row").length === 3);
});

test("only the first ten are listed, and the panel says how many more there are", async () => {
  board = { ...played, ranking: Array.from({ length: 13 }, (_, i) => ({ persona: `p${i}`, best: 20 - i, games: 1, blue: 1, yellow: 0 })) };
  const h = open();
  await settle();
  assert.equal(rows(h.host).length, 10);
  assert.match(panel(h.host)!.textContent, /and 3 more players/);
});

test("the panel is only the ranking: no Reset button or dialog and no sentence about older figures, even when the engine offers the reset command", async () => {
  for (const capabilities of [["snapshot.always_blue"], ["snapshot.always_blue", "always_blue.record", "always_blue.reset"]]) {
    const h = open(capabilities);
    await settle();
    assert.equal(rows(h.host).length, 3);
    noControls(h.host);
  }
  assert.equal(calls.filter((call) => call.method === "POST").length, 0);
});

test("a board that changes is repainted in place and the panel still has no controls", async () => {
  const h = open();
  await settle();
  const table = panel(h.host)!.find("table")[0];
  board = { ...played, ranking: [played.ranking[0], { ...played.ranking[1], best: 3 }, played.ranking[2]] };
  h.store.setConnection("reconnecting");
  h.store.setConnection("live");
  await settle();
  assert.deepEqual(rows(h.host)[1], ["2. Erlich", "3"]);
  assert.ok(panel(h.host)!.find("table")[0] === table, "the same table");
  noControls(h.host);
});

test("a board that cannot be read is said plainly, with a log and no error banner", async () => {
  status = 500;
  const h = open();
  await settle();
  assert.match(panel(h.host)!.textContent, /The board could not be read\./);
  assert.equal(warned.length, 1);
  assert.equal(h.t.spoken.length, 0);
});

test("leaving the Floor stops the panel: a read that lands later paints nothing", async () => {
  const h = open();
  h.stop();
  await settle();
  const text = panel(h.host)!.textContent;
  assert.doesNotMatch(text, /Jian-Yang/);
});

const detailsOf = (host: TestElement) => host.find("section").find((node) => node.className.split(" ").includes("floor-details"))!;
const recordLine = (host: TestElement) => {
  const node = detailsOf(host).find("p").find((candidate) => candidate.className.includes("floor-details-record"));
  return node === undefined || node.hidden ? null : node.textContent;
};
const pick = (host: TestElement, id: string) => {
  const tag = host.find("button").find((node) => node.id === `tag-${id}`)!;
  tag.focus();
  tag.fire("click");
};

test("Details has one quiet line with the best game and the games of a person who is on the board, and none for anyone else", async () => {
  const h = open();
  await settle();
  assert.equal(recordLine(h.host), null, "nobody selected");
  pick(h.host, "erlich");
  assert.equal(recordLine(h.host), "Always Blue: best game 2 blue throws, 3 games");
  const line = detailsOf(h.host).find("p").find((node) => node.className.includes("floor-details-record"))!;
  assert.ok(line.getAttribute("role") === null);
  assert.ok(line.getAttribute("aria-live") === null, "no live region");
  pick(h.host, "erlich");
  pick(h.host, "dinesh");
  assert.equal(recordLine(h.host), null, "someone who never played has no line");
  pick(h.host, "dinesh");
  pick(h.host, "jianyang");
  assert.equal(recordLine(h.host), "Always Blue: best game 4 blue throws, 2 games");
});

test("the Details line is the way to see a score below the top ten, and says one game as one game", async () => {
  board = { ...played, ranking: [...Array.from({ length: 12 }, (_, i) => ({ persona: `p${i}`, best: 40 - i, games: 5, blue: 1, yellow: 1 })), { persona: "erlich", best: 1, games: 1, blue: 0, yellow: 1 }] };
  const h = open();
  await settle();
  assert.ok(!rows(h.host).some((row) => row[0].includes("Erlich")), "not in the table");
  pick(h.host, "erlich");
  assert.equal(recordLine(h.host), "Always Blue: best game 1 blue throw, 1 game");
});

test("the line follows the board: a read that lands while the person is selected changes it", async () => {
  const h = open();
  await settle();
  pick(h.host, "erlich");
  board = { ...played, ranking: [{ persona: "erlich", best: 9, games: 4, blue: 3, yellow: 1 }] };
  h.store.setConnection("reconnecting");
  h.store.setConnection("live");
  await settle();
  assert.equal(recordLine(h.host), "Always Blue: best game 9 blue throws, 4 games");
  board = empty;
  h.store.setConnection("reconnecting");
  h.store.setConnection("live");
  await settle();
  assert.equal(recordLine(h.host), null, "an empty board has no line");
});

test("while the first read is on its way the panel says it is loading, not that it failed", async () => {
  const h = open();
  assert.match(panel(h.host)!.textContent, /Loading the board\./);
  assert.doesNotMatch(panel(h.host)!.textContent, /could not be read/);
  await settle();
  assert.doesNotMatch(panel(h.host)!.textContent, /Loading the board/);
});
