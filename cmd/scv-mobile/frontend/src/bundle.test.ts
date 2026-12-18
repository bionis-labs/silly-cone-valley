import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

const here = join(import.meta.dirname, "..");
const runtimeRoute = "/wails/runtime" + ".js";

const filesUnder = (dir: string): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory() ? filesUnder(join(dir, entry.name)) : [join(dir, entry.name)],
  );

test("the page never asks the Mac for the runtime script, which Android answers as JSON", () => {
  const dist = join(here, "dist");
  const files = [...filesUnder(join(here, "src")), join(here, "vite.config.mts"), ...(existsSync(dist) ? filesUnder(dist) : [])];
  const offenders = files.filter((file) => readFileSync(file, "utf8").includes(runtimeRoute));
  assert.deepEqual(offenders, []);
});

test("the runtime is bundled from the Wails source and called by its bound name", () => {
  const api = readFileSync(join(here, "src", "api.ts"), "utf8");
  const config = readFileSync(join(here, "vite.config.mts"), "utf8");
  assert.match(api, /import\("@wailsio\/runtime\/calls\.ts"\)/);
  assert.match(config, /alias: \{ "@wailsio\/runtime": runtimeSource\(\) \}/);
  assert.doesNotMatch(config, /external/);
});

test("the phone page owns only its bridge: no stylesheet, icon or component of its own, and it loads the Mac app's stylesheets", () => {
  const owned = readdirSync(join(here, "src")).sort();
  assert.deepEqual(owned, ["api.ts", "bundle.test.ts", "main.ts", "wails.d.ts"]);
  assert.ok(!owned.some((name) => name.endsWith(".css")));
  const page = readFileSync(join(here, "index.html"), "utf8");
  assert.match(page, /href="\.\.\/\.\.\/\.\.\/frontend\/public\/pixel-masks\.css"/);
  assert.match(page, /href="\.\.\/\.\.\/\.\.\/frontend\/public\/style\.css"/);
  const main = readFileSync(join(here, "src", "main.ts"), "utf8");
  assert.match(main, /frontend\/src\/views\/remoteconnections\.ts/);
});
