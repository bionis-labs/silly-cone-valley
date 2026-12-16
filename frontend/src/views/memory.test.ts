import assert from "node:assert/strict";
import { test } from "node:test";

import type { Memory } from "../api.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { memoryPanel } from "./memory.ts";

const page = installPage();
const { fake, region } = page;

const memory: Memory = {
  persona_id: "dinesh",
  notes: [{ id: "personas/dinesh/notes/n1", title: "Cache keys", text: "Keys hash the whole request.", saved_at: "2026-11-27T10:00:00Z" }],
  log: [],
};

const server = { answer: (): { status: number; body: unknown } => ({ status: 200, body: memory }) };

function open() {
  page.reset({ "/api/v1/snapshot/memory/": () => server.answer() });
  const panel = memoryPanel("dinesh");
  const details = panel.node as unknown as TestElement;
  details.setAttribute("open", "");
  details.fire("toggle");
  return { details, panel };
}

const retry = (details: TestElement) => details.find("button").find((node) => node.textContent === "Try again");
const disabled = (node: TestElement) => (node as unknown as { disabled: boolean }).disabled === true;

test("an unreadable memory says so plainly and offers Try again", async () => {
  server.answer = () => ({ status: 500, body: { error: { code: "internal", message: "busy" } } });
  const { details, panel } = open();
  await page.settle();

  assert.match(details.textContent, /Memory could not be read right now\./);
  assert.ok(retry(details));
  panel.close();
});

test("Try again that works shows the memory, announces it and puts the focus on the panel's summary", async () => {
  server.answer = () => ({ status: 500, body: { error: { code: "internal", message: "busy" } } });
  const { details, panel } = open();
  await page.settle();

  server.answer = () => ({ status: 200, body: memory });
  retry(details)!.fire("click");
  await page.settle();

  assert.match(details.textContent, /Cache keys/);
  assert.equal(region.textContent, "Memory loaded.");
  assert.equal(fake.activeElement, details.find("summary")[0]);
  panel.close();
});

test("Try again that fails again keeps the button, enables it and gives it the focus back", async () => {
  server.answer = () => ({ status: 500, body: { error: { code: "internal", message: "busy" } } });
  const { details, panel } = open();
  await page.settle();
  const button = retry(details)!;

  button.fire("click");
  assert.equal(disabled(button), true);
  await page.settle();

  assert.equal(retry(details), button, "the same button");
  assert.equal(disabled(button), false);
  assert.equal(fake.activeElement, button);
  assert.equal(region.textContent, "");
  panel.close();
});

test("a poll that keeps failing leaves the button and its focus alone", async () => {
  server.answer = () => ({ status: 500, body: { error: { code: "internal", message: "busy" } } });
  const { details, panel } = open();
  await page.settle();
  const button = retry(details)!;
  button.focus();

  await page.refresh();

  assert.equal(retry(details), button);
  assert.equal(fake.activeElement, button);
  assert.equal(disabled(button), false);
  panel.close();
});

test("a poll that works after a failure shows the memory without stealing the focus", async () => {
  server.answer = () => ({ status: 500, body: { error: { code: "internal", message: "busy" } } });
  const { details, panel } = open();
  await page.settle();
  fake.activeElement = null;

  server.answer = () => ({ status: 200, body: memory });
  await page.refresh();

  assert.match(details.textContent, /Cache keys/);
  assert.equal(fake.activeElement, null);
  assert.equal(region.textContent, "");
  panel.close();
});
