import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { digitsOf, iconPath, pixelIcons, pixelPath, type PixelIcon } from "./pixelart.ts";

test("every icon is a 12 by 12 grid of filled and empty cells and draws something", () => {
  for (const [name, rows] of Object.entries(pixelIcons)) {
    assert.equal(rows.length, 12, name);
    for (const row of rows) assert.match(row, /^[#.]{12}$/, name);
    assert.notEqual(iconPath(name as PixelIcon), "", name);
  }
});

test("a row of cells becomes one rectangle per run", () => {
  assert.equal(pixelPath(["##.#"]), "M0 0h2v1h-2zM3 0h1v1h-1z");
  assert.equal(pixelPath(["#"], 4), "M4 0h1v1h-1z");
  assert.equal(pixelPath(["...."]), "");
});

test("a count draws one 3 by 5 glyph per digit, a column apart", () => {
  assert.equal(digitsOf(7).width, 3);
  assert.equal(digitsOf(42).width, 7);
  assert.equal(digitsOf(100).width, 11);
  assert.ok(digitsOf(1).path.startsWith("M1 0h1v1h-1z"));
  assert.equal(digitsOf(-3).width, 3, "a negative count shows 0");
  assert.equal(digitsOf(-3).path, digitsOf(0).path);
});

test("zero and eight are rings, zero with one hole and eight with two", () => {
  assert.equal(digitsOf(0).path, pixelPath(["###", "#.#", "#.#", "#.#", "###"]));
  assert.equal(digitsOf(8).path, pixelPath(["###", "#.#", "###", "#.#", "###"]));
});

test("the rail in index.html draws each page's icon from the same grids", () => {
  const html = readFileSync(new URL("../index.html", import.meta.url), "utf8");
  const icons: Record<string, PixelIcon> = { floor: "floor", inbox: "inbox", goals: "goals", tasks: "tasks", projects: "projects", records: "records", knowledge: "knowledge", runs: "activity", skills: "skills", usage: "usage", schedules: "hourglass", team: "team", footprint: "footprint", settings: "settings", welcome: "welcome" };
  for (const [route, icon] of Object.entries(icons)) {
    const item = html.match(new RegExp(`<a href="#/${route}" data-route="${route}"><svg class="px-icon" viewBox="0 0 12 12" aria-hidden="true" focusable="false" shape-rendering="crispEdges"><path d="([^"]+)"/></svg><span class="nav-label">`));
    assert.ok(item, route);
    assert.equal(item[1], iconPath(icon), route);
  }
});
