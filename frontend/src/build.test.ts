import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

const root = new URL("../", import.meta.url).pathname;
const vite = join(root, "node_modules", "vite", "bin", "vite.js");

test("the production build bundles the look model and the busts, and asks for nothing outside the engine", { skip: !existsSync(vite) }, () => {
  const out = mkdtempSync(join(tmpdir(), "scv-build-"));
  try {
    execFileSync(process.execPath, [vite, "build", "--mode", "production"], { cwd: root, env: { ...process.env, SCV_FRONTEND_OUT: out }, stdio: "pipe" });
    const assets = readdirSync(join(out, "assets")).filter((file) => file.endsWith(".js"));
    assert.ok(assets.length > 0);
    const bundle = assets.map((file) => readFileSync(join(out, "assets", file), "utf8")).join("\n");
    for (const marker of ["Slicked back", "ziphoodie", "work0", "toDataURL", "#e2b494"]) assert.ok(bundle.includes(marker), marker);
    assert.doesNotMatch(bundle, /https?:\/\/(?!www\.w3\.org)[a-z0-9]/i);
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
});
