import assert from "node:assert/strict";
import { test } from "node:test";

import { parsePush, pushRows } from "./pushmodel.ts";

const settings = { project_id: "demo-project", app_id: "1:1:android:a", api_key: "k", sender_id: "1" };

test("parsePush reads the snapshot and is ready only when it is on, has a key and has the app settings", () => {
  assert.deepEqual(parsePush({ enabled: true, project_id: "demo-project", has_key: true, phones: 2, settings }), { enabled: true, projectId: "demo-project", hasKey: true, phones: 2, ready: true });
  assert.equal(parsePush({ enabled: false, project_id: "demo-project", has_key: true, phones: 2, settings }).ready, false);
  assert.equal(parsePush({ enabled: true, project_id: "demo-project", has_key: false, phones: 2, settings }).ready, false);
  assert.equal(parsePush({ enabled: true, project_id: "demo-project", has_key: true, phones: 2, settings: null }).ready, false);
});

test("parsePush turns anything it cannot read into the off state", () => {
  const off = { enabled: false, projectId: "", hasKey: false, phones: 0, ready: false };
  for (const raw of [null, undefined, "x", 4, [], {}]) assert.deepEqual(parsePush(raw), off);
  assert.deepEqual(parsePush({ enabled: "yes", project_id: 3, has_key: 1, phones: -2, settings: "x" }), off);
  assert.equal(parsePush({ phones: 1.5 }).phones, 0);
});

test("the rows are label and number only", () => {
  const rows = pushRows({ enabled: true, projectId: "demo-project", hasKey: true, phones: 2, ready: true });
  assert.deepEqual(rows, [
    { label: "Project", value: "demo-project" },
    { label: "Key", value: "Saved" },
    { label: "Phones", value: "2" },
  ]);
  assert.deepEqual(pushRows({ enabled: false, projectId: "", hasKey: false, phones: 0, ready: false }), [
    { label: "Project", value: "None" },
    { label: "Key", value: "None" },
    { label: "Phones", value: "0" },
  ]);
  for (const { label, value } of rows) assert.ok(value.split(" ").length <= label.split(" ").length + 1 && !/[.!?]/.test(value));
});
