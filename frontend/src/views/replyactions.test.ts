import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, Thread, ThreadItem } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createGoalForm } from "./goalform.ts";
import { mountPersona } from "./persona.ts";

const page = installPage();

class QuietEventSource {
  static readonly CLOSED = 2;
  readyState = 1;
  addEventListener() {}
  close() {
    this.readyState = QuietEventSource.CLOSED;
  }
}
(globalThis as unknown as { EventSource: typeof QuietEventSource }).EventSource = QuietEventSource;

const said = (seq: number, text: string, kind: ThreadItem["kind"]) => ({ seq, at: "2026-12-03T10:00:00Z", run_id: "r1", message_id: `m${seq}`, text, kind, goal: null, task: null }) as ThreadItem;

const threadOf = (items: ThreadItem[]): Thread => ({
  persona_id: "dinesh", role: "builder", conversation: "c1", live: false, live_run_id: "", chat: false, takes_messages: true, turn_running: false,
  context_tokens: 0, context_window: 0, suggestions: [], items,
});

async function open(items: ThreadItem[], capabilities: string[], projects: { id: string; name: string }[]) {
  page.reset({ "/api/v1/snapshot/thread/": () => ({ status: 200, body: threadOf(items) }) });
  const store = new Store();
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.capabilities = capabilities;
  store.board = { projects, tasks: [] } as unknown as Board;
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();
  return { host, stop, store };
}

const actionButtons = (host: TestElement) => host.find("button").filter((node) => node.className.includes("reply-action"));
const rowOf = (host: TestElement, text: string) => host.find("li").find((node) => node.className.startsWith("msg") && node.textContent.includes(text))!;

test("a finished reply carries Keep this and Make it a goal, each named for whose reply it is", async () => {
  const { host, stop } = await open([said(1, "Retries live in the client.", "persona")], ["knowledge.save", "goal.submit"], [{ id: "p1", name: "Solaz" }]);

  assert.deepEqual(actionButtons(host).map((node) => [node.textContent, node.getAttribute("aria-label")]), [
    ["Keep this", "Keep this, reply from Dinesh"],
    ["Make it a goal", "Make it a goal, reply from Dinesh"],
  ]);
  stop();
});

test("your own messages and queued messages carry no actions", async () => {
  const { host, stop } = await open([said(1, "Please look at retries.", "owner"), said(2, "Also the cache.", "queued"), said(3, "Done.", "persona")], ["knowledge.save", "goal.submit"], [{ id: "p1", name: "Solaz" }]);

  assert.equal(actionButtons(rowOf(host, "Please look at retries.")).length, 0);
  assert.equal(actionButtons(rowOf(host, "Also the cache.")).length, 0);
  assert.equal(actionButtons(rowOf(host, "Done.")).length, 2);
  stop();
});

test("an action you cannot take is not offered, and a goal needs a project to go in", async () => {
  const keepOnly = await open([said(1, "Done.", "persona")], ["knowledge.save"], [{ id: "p1", name: "Solaz" }]);
  assert.deepEqual(actionButtons(keepOnly.host).map((node) => node.textContent), ["Keep this"]);
  keepOnly.stop();

  const noProject = await open([said(1, "Done.", "persona")], ["knowledge.save", "goal.submit"], []);
  assert.deepEqual(actionButtons(noProject.host).map((node) => node.textContent), ["Keep this"]);
  noProject.stop();

  const nothing = await open([said(1, "Done.", "persona")], [], [{ id: "p1", name: "Solaz" }]);
  assert.equal(actionButtons(nothing.host).length, 0);
  nothing.stop();
});

test("the goal form opens with the reply's raw text as the brief, and sends it with the picked project", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { id: "g9" } } }) });
  const store = new Store();
  store.capabilities = ["goal.submit"];
  store.board = { projects: [{ id: "p1", name: "Solaz" }, { id: "p2", name: "Centinela" }], tasks: [] } as unknown as Board;
  const reply = "## Plan\n\nMove retries into the client.\n\n- one\n- two";
  const submitted: string[] = [];
  const made = createGoalForm(store, { prefix: "reply-goal", brief: reply, onSubmitted: (goal) => submitted.push(goal.id), onCancel: () => {} });
  const project = made.form.find("select")[0]!;
  project.value = "p2";

  assert.equal(made.brief.value, reply);
  made.form.fire("submit");
  await page.settle();

  const sent = page.commands().at(-1)!;
  assert.equal(JSON.parse(String(sent.body)).type, "goal.submit");
  assert.deepEqual(JSON.parse(String(sent.body)).payload, { project_id: "p2", brief: reply });
  assert.deepEqual(submitted, ["g9"]);
});
