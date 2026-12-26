import assert from "node:assert/strict";
import { test } from "node:test";

import type { Thread } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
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

const thread: Thread = {
  persona_id: "dinesh", role: "builder", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false, background: [],
  context_tokens: 0, context_window: 0, suggestions: [], items: [],
};

async function open(onFloor: boolean) {
  page.reset({
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: "dinesh", notes: [], log: [] } }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { id: "dinesh", name: "Dinesh", role: "builder" } } }),
  });
  const store = new Store();
  store.setPersonas(onFloor ? [{ id: "dinesh", name: "Dinesh", role: "builder" }] : [{ id: "erlich", name: "Erlich", role: "host" }]);
  store.setHirable(onFloor ? [] : [{ id: "dinesh", name: "Dinesh", role: "builder", dismissed: true }]);
  store.setCapabilities(["persona.hire"]);
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "dinesh");
  await page.settle();
  return { host, stop, store };
}

const composer = (host: TestElement) => host.find("form").find((node) => node.className === "composer")!;

test("the conversation of someone sent home is read only: it carries their name, says they were sent home and has no message box", async () => {
  const { host, stop } = await open(false);

  assert.equal(host.find("h1")[0].textContent, "Dinesh");
  assert.equal(composer(host).hidden, true);
  assert.equal(host.find("div").find((node) => node.className === "persona-menu")!.hidden, true, "New conversation and Open a war room are not offered");
  assert.equal(host.find("p").find((node) => node.className === "empty")!.hidden, true, "nor is a prompt to say hello");
  const note = host.byId("away-hire")!.parent!.parent!;
  assert.equal(note.hidden, false);
  assert.ok(note.textContent.includes("Dinesh was sent home."));
  stop();
});

test("hiring them from their conversation puts the message box back and focus on the heading", async () => {
  const { host, stop } = await open(false);

  host.byId("away-hire")!.fire("click");
  await page.settle();

  assert.equal(page.fake.activeElement, host.find("h1")[0]);
  assert.equal(composer(host).hidden, false);
  assert.equal(host.byId("away-hire")!.parent!.parent!.hidden, true);
  stop();
});

test("someone on the floor has no note and keeps the message box", async () => {
  const { host, stop } = await open(true);

  assert.equal(composer(host).hidden, false);
  assert.equal(host.byId("away-hire")!.parent!.parent!.hidden, true);
  stop();
});
