import assert from "node:assert/strict";
import { test } from "node:test";

import type { ConnectionState } from "../connection.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileNotice } from "./mobilenotice.ts";

const page = installPage();

function setup(visibility: "visible" | "hidden" = "visible") {
  page.reset({});
  const store = { connection: "connecting" as ConnectionState, connectionFailures: 0, listeners: new Set<() => void>(), subscribe(listener: () => void) { this.listeners.add(listener); return () => this.listeners.delete(listener); } };
  const doc = { visibilityState: visibility as DocumentVisibilityState, handlers: new Set<() => void>(), addEventListener(_: string, run: () => void) { this.handlers.add(run); }, removeEventListener(_: string, run: () => void) { this.handlers.delete(run); } };
  const notice = createMobileNotice(store, doc as unknown as Document);
  const node = notice.node as unknown as TestElement;
  return {
    notice,
    node,
    open: () => node.getAttribute("data-open"),
    text: () => node.find("p")[0]!.textContent,
    body: () => node.find("div").find((part) => part.className === "mobile-notice-body")!,
    connect(state: ConnectionState, failures = 0) { store.connection = state; store.connectionFailures = failures; for (const run of store.listeners) run(); },
    show(state: "visible" | "hidden") { doc.visibilityState = state; for (const run of doc.handlers) run(); },
  };
}

test("while connected or still connecting the notice takes no room", () => {
  const view = setup();
  assert.notEqual(view.open(), "true");
  view.connect("live");
  assert.notEqual(view.open(), "true");
  view.notice.stop();
});

test("the first failed reconnect stays quiet, the second opens the notice, and the moment the stream is live again it closes", () => {
  const view = setup();
  view.connect("reconnecting", 1);
  assert.notEqual(view.open(), "true");

  view.connect("reconnecting", 2);
  assert.equal(view.open(), "true");
  assert.equal(view.text(), "Reconnecting…");
  assert.equal(view.body().getAttribute("aria-hidden"), null);

  view.connect("live");
  assert.equal(view.open(), "false");
  assert.equal(view.body().getAttribute("aria-hidden"), "true");
  view.notice.stop();
});

test("a recovery after one failure leaves the notice shut for good", () => {
  const view = setup();
  view.connect("reconnecting", 1);
  view.connect("live");
  assert.notEqual(view.open(), "true");
  assert.notEqual(view.open(), "false");
  view.notice.stop();
});

test("while the app is in the background nothing opens, and coming to the front shows it only if the stream is still failing", () => {
  const view = setup("hidden");
  view.connect("reconnecting", 3);
  assert.notEqual(view.open(), "true");

  view.show("visible");
  assert.equal(view.open(), "true");

  view.show("hidden");
  assert.equal(view.open(), "false");

  view.show("visible");
  view.connect("reconnecting", 0);
  assert.equal(view.open(), "false", "the retry on return clears the count, so the notice goes at once");
  view.notice.stop();
});

test("an ended session opens the notice at once", () => {
  const view = setup();
  view.connect("ended");
  assert.equal(view.open(), "true");
  assert.equal(view.text(), "Session ended.");
  view.notice.stop();
});
