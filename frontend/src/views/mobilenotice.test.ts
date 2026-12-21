import assert from "node:assert/strict";
import { test } from "node:test";

import type { ConnectionState } from "../connection.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileNotice } from "./mobilenotice.ts";

const page = installPage();

function setup(visibility: "visible" | "hidden" = "visible") {
  page.reset({});
  const store = { connection: "connecting" as ConnectionState, listeners: new Set<() => void>(), subscribe(listener: () => void) { this.listeners.add(listener); return () => this.listeners.delete(listener); } };
  const doc = { visibilityState: visibility as DocumentVisibilityState, handlers: new Set<() => void>(), addEventListener(_: string, run: () => void) { this.handlers.add(run); }, removeEventListener(_: string, run: () => void) { this.handlers.delete(run); } };
  const notice = createMobileNotice(store, doc as unknown as Document);
  const node = notice.node as unknown as TestElement;
  return {
    notice,
    node,
    open: () => node.getAttribute("data-open"),
    text: () => node.find("p")[0]!.textContent,
    connect(state: ConnectionState) { store.connection = state; for (const run of store.listeners) run(); },
    show(state: "visible" | "hidden") { doc.visibilityState = state; for (const run of doc.handlers) run(); },
  };
}

test("while connected or still connecting the notice takes no room", async () => {
  const view = setup();
  await page.settle();
  assert.notEqual(view.open(), "true");
  view.connect("live");
  await page.settle();
  assert.notEqual(view.open(), "true");
  view.notice.stop();
});

test("a failed connection in the foreground opens the notice after a short wait and the moment it is live again it closes", async () => {
  const view = setup();
  view.connect("reconnecting");
  assert.notEqual(view.open(), "true", "a quick recovery never flashes it");
  await page.settle();
  assert.equal(view.open(), "true");
  assert.match(view.text(), /isn't responding/);

  view.connect("live");
  assert.equal(view.open(), "false");
  assert.equal(view.node.find("div").find((part) => part.className === "mobile-notice-body")!.getAttribute("aria-hidden"), "true");
  view.notice.stop();
});

test("a recovery inside the wait leaves the notice shut", async () => {
  const view = setup();
  view.connect("reconnecting");
  view.connect("live");
  await page.settle();
  assert.notEqual(view.open(), "true");
  assert.notEqual(view.open(), "false");
  view.notice.stop();
});

test("while the app is in the background nothing opens, and coming to the front starts the wait again", async () => {
  const view = setup("hidden");
  view.connect("reconnecting");
  await page.settle();
  assert.notEqual(view.open(), "true");

  view.show("visible");
  assert.notEqual(view.open(), "true");
  await page.settle();
  assert.equal(view.open(), "true");

  view.show("hidden");
  assert.equal(view.open(), "false");
  view.notice.stop();
});

test("an ended session opens the notice at once", () => {
  const view = setup();
  view.connect("ended");
  assert.equal(view.open(), "true");
  assert.match(view.text(), /session ended/);
  view.notice.stop();
});
