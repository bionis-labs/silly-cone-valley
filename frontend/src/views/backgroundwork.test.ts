import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createBackgroundList } from "./backgroundwork.ts";

const page = installPage();
const server = { id: "b1", description: "Start the dev server", started_at: "2026-12-26T14:30:00Z" };

function mounted(answer: { status: number; body: unknown }) {
  page.reset({ "/api/v1/commands": () => answer });
  const failures: unknown[] = [];
  const list = createBackgroundList((error) => failures.push(error), () => {});
  return { list, node: list.node as unknown as TestElement, failures };
}

test("each thing that runs has one line with its name, when it started and a Stop button that names it", async () => {
  const { list, node } = mounted({ status: 200, body: { accepted: true, result: {} } });
  list.render("r1", [server], true);
  assert.equal(node.hidden, false);
  assert.ok(node.textContent.includes("Start the dev server"));
  const stop = node.find("button")[0]!;
  assert.equal(stop.getAttribute("aria-label"), "Stop Start the dev server");
  stop.click();
  const busy = node.find("button")[0]!;
  assert.equal(busy.getAttribute("aria-disabled"), "true");
  busy.click();
  await page.settle();
  const sent = page.commands().map((call) => JSON.parse(call.body));
  assert.equal(sent.length, 1);
  assert.equal(sent[0].type, "run.stop_background");
  assert.deepEqual(sent[0].payload, { run_id: "r1", work_id: "b1" });
  list.render("r1", [], true);
  assert.equal(node.hidden, true);
});

test("a stop that is refused is reported and the button comes back", async () => {
  const { list, node, failures } = mounted({ status: 409, body: { error: { code: "conflict", message: "that is not running any more" } } });
  list.render("r1", [server], true);
  node.find("button")[0]!.click();
  await page.settle();
  assert.equal(failures.length, 1);
  assert.equal(node.find("button")[0]!.getAttribute("aria-disabled"), null);
});

test("an engine without the command shows the line and no button", () => {
  const { list, node } = mounted({ status: 200, body: {} });
  list.render("r1", [server], false);
  assert.equal(node.find("button").length, 0);
});
