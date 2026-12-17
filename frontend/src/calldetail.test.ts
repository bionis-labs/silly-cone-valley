import assert from "node:assert/strict";
import { test } from "node:test";

import { faceOf, toolName } from "./calldetail.ts";

test("a shell call shows its command, a file call its path, and the rest their arguments", () => {
  const shell = faceOf("Bash", JSON.stringify({ command: "cd /repo && git status\nls" }));
  assert.deepEqual(shell, { name: "Bash", target: "cd /repo && git status", body: "cd /repo && git status\nls", syntax: "shell" });
  const read = faceOf("Read", JSON.stringify({ file_path: "/repo/main.go", limit: 20 }));
  assert.equal(read.target, "/repo/main.go");
  assert.equal(read.body, JSON.stringify({ file_path: "/repo/main.go", limit: 20 }, null, 2));
  assert.deepEqual(faceOf("mcp__scv__memory_recall", "{}"), { name: "memory recall", target: "", body: "", syntax: "json" });
  assert.equal(faceOf("mcp__scv__memory_recall", JSON.stringify({ query: "alcance" })).target, '{"query":"alcance"}');
});

test("an input that is not JSON is shown as it is, and a tool name loses its server prefix", () => {
  assert.deepEqual(faceOf("Bash", "ls -la"), { name: "Bash", target: "ls -la", body: "ls -la", syntax: "text" });
  assert.equal(toolName("mcp__scv__owner_ask"), "owner ask");
  assert.equal(toolName("mcp__github__list_prs"), "github list prs");
});
