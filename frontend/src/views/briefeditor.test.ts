import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createBriefEditor } from "./briefeditor.ts";

const page = installPage();
const { fake, region } = page;

type Typed = TestElement & { value: string; disabled: boolean };
type Answer = { status: number; body: unknown };

async function open(brief = "Plain words.", save: () => Answer = () => ({ status: 200, body: { accepted: true, result: { id: "celeste", name: "Celeste", role: "pm", custom: true, brief: "Saved text." } } })) {
  page.reset({ "/api/v1/snapshot/persona/": () => ({ status: 200, body: { id: "celeste", name: "Celeste", role: "pm", custom: true, brief } }), "/api/v1/commands": save });
  let ended = 0;
  const editor = createBriefEditor("celeste", () => void ended++);
  editor.setName("Celeste");
  const root = editor.node as unknown as TestElement;
  await editor.load();
  return { editor, root, ended: () => ended };
}

const part = (root: TestElement, id: string) => root.byId(id) as Typed;
const type = (root: TestElement, text: string) => {
  part(root, "profile-brief-text").value = text;
  part(root, "profile-brief-text").fire("input");
};
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });

test("the editor loads the saved brief into a labelled text box and shows the count out of the limit", async () => {
  const { root } = await open("héllo");

  assert.equal(root.find("label")[0].getAttribute("for"), "profile-brief-text");
  assert.equal(root.find("label")[0].textContent, "Brief");
  assert.equal(part(root, "profile-brief-text").value, "héllo");
  assert.equal(part(root, "profile-brief-text").disabled, false);
  assert.equal(part(root, "profile-brief-count").textContent, "5 of 4,000 characters");
  assert.equal(part(root, "profile-brief-text").getAttribute("aria-describedby"), "profile-brief-hint profile-brief-count");
  assert.equal(part(root, "profile-brief-status").getAttribute("role"), "status");
  assert.equal(part(root, "profile-brief-status").textContent, "Saved.");
});

test("Save brief is off until the text changes, and the count follows every keystroke", async () => {
  const { root } = await open("old");
  assert.equal(part(root, "profile-brief-save").disabled, true);

  type(root, "old, then more");

  assert.equal(part(root, "profile-brief-save").disabled, false);
  assert.equal(part(root, "profile-brief-count").textContent, "14 of 4,000 characters");
  type(root, "old");
  assert.equal(part(root, "profile-brief-save").disabled, true);
});

test("saving sends the text, shows what the engine kept, announces it and keeps focus in the box", async () => {
  const { root } = await open("old");
  type(root, "  new text ");

  part(root, "profile-brief-save").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_brief", payload: { persona_id: "celeste", brief: "  new text " } }]);
  assert.equal(part(root, "profile-brief-text").value, "Saved text.");
  assert.equal(part(root, "profile-brief-status").textContent, "Saved.");
  assert.equal(region.textContent, "Saved the brief for Celeste.");
  assert.equal(part(root, "profile-brief-save").disabled, true);
  assert.equal(fake.activeElement, part(root, "profile-brief-text"));
});

test("clearing the brief is a change and is announced as a clear", async () => {
  const { root } = await open("old", () => ({ status: 200, body: { accepted: true, result: { id: "celeste", name: "Celeste", role: "pm", brief: "" } } }));
  type(root, "");

  assert.equal(part(root, "profile-brief-save").disabled, false);
  part(root, "profile-brief-save").fire("click");
  await page.settle();

  assert.equal(part(root, "profile-brief-status").textContent, "Cleared the brief.");
  assert.equal(region.textContent, "Cleared the brief for Celeste.");
});

test("a brief over the limit shows the problem in an alert, marks the box and cannot be saved", async () => {
  const { root } = await open("old");

  type(root, "x".repeat(4001));

  assert.equal(part(root, "profile-brief-count").textContent, "4,001 of 4,000 characters");
  assert.equal(part(root, "profile-brief-problem").getAttribute("role"), "alert");
  assert.equal(part(root, "profile-brief-problem").hidden, false);
  assert.equal(part(root, "profile-brief-problem").textContent, "The brief is 4,001 characters. The limit is 4,000.");
  assert.equal(part(root, "profile-brief-text").getAttribute("aria-invalid"), "true");
  assert.equal(part(root, "profile-brief-save").disabled, true);
  type(root, "x".repeat(4000));
  assert.equal(part(root, "profile-brief-problem").hidden, true);
  assert.equal(part(root, "profile-brief-text").getAttribute("aria-invalid"), null);
  assert.equal(part(root, "profile-brief-save").disabled, false);
});

test("a refused save shows the engine's sentence and keeps the typed text", async () => {
  const { root } = await open("old", () => ({ status: 409, body: { error: { code: "conflict", message: "That persona has been sent home." } } }));
  type(root, "new");

  part(root, "profile-brief-save").fire("click");
  await page.settle();

  assert.equal(part(root, "profile-brief-problem").textContent, "That persona has been sent home.");
  assert.equal(part(root, "profile-brief-status").textContent, "Not saved.");
  assert.equal(part(root, "profile-brief-text").value, "new");
  assert.equal(part(root, "profile-brief-save").disabled, false);
});

test("a brief that cannot be read says so and offers Try again, and the box stays off until it loads", async () => {
  page.reset({ "/api/v1/snapshot/persona/": () => ({ status: 500, body: { error: { code: "internal", message: "Something went wrong, see the engine log" } } }) });
  const editor = createBriefEditor("celeste", () => {});
  const root = editor.node as unknown as TestElement;
  await editor.load();

  assert.match(part(root, "profile-brief-problem").textContent, /^Could not read the brief\./);
  assert.equal(part(root, "profile-brief-retry").hidden, false);
  assert.equal(part(root, "profile-brief-text").disabled, true);

  page.answers["/api/v1/snapshot/persona/"] = () => ({ status: 200, body: { id: "celeste", name: "Celeste", role: "pm", brief: "Back." } });
  part(root, "profile-brief-retry").fire("click");
  await page.settle();

  assert.equal(part(root, "profile-brief-text").value, "Back.");
  assert.equal(part(root, "profile-brief-retry").hidden, true);
  assert.equal(part(root, "profile-brief-problem").hidden, true);
});

test("a session that ended while saving is handed to the page", async () => {
  const { root, ended } = await open("old", () => ({ status: 401, body: { error: { code: "unauthenticated", message: "Your session ended." } } }));
  type(root, "new");

  part(root, "profile-brief-save").fire("click");
  await page.settle();

  assert.equal(ended(), 1);
});
