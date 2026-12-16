import assert from "node:assert/strict";
import { test } from "node:test";

import type { Look } from "../api.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { chooseChip, chosenOf } from "../testing/lookkit.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountFigure } from "./figure.ts";

const page = installPage();
const { fake } = page;

function open() {
  page.reset({});
  const store = new Store();
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFigure(host as unknown as HTMLElement, store);
  return { host, store, stop };
}

test("the page has one heading, Your figure, and the look editor on the owner's look, from the plain look of the office until one is saved", () => {
  const { host, store, stop } = open();
  assert.deepEqual(host.find("h1").map((node) => node.textContent), ["Your figure"]);
  assert.equal(host.find("h1")[0].getAttribute("tabindex"), "-1", "main.ts focuses it on every visit");
  assert.match(host.textContent, /Kept by the engine, for every window\./);
  assert.equal(chosenOf(host, "style"), showPack.youLook.style);
  assert.equal(host.byId("look-status")!.textContent, "Using the plain look. Change a piece to make it yours.");

  const kept: Look = { ...showPack.youLook, style: "spiky" };
  store.ingest({ seq: 9, type: "owner.look_set", at: "2026-12-08T21:00:00Z", data: { look: kept } } as never);
  assert.equal(chosenOf(host, "style"), "spiky", "a look saved in another window shows here");
  stop();
});

test("saving sends owner.set_look and the store keeps the look the engine answered", async () => {
  const { host, store, stop } = open();
  const kept: Look = { ...showPack.youLook, style: "spiky" };
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { look: kept } } }) });
  chooseChip(host, "style", "spiky");

  host.byId("look-save")!.fire("click");
  await page.settle();

  const sent = page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: { look: Look } });
  assert.deepEqual(sent.map((command) => command.type), ["owner.set_look"]);
  assert.equal(sent[0].payload.look.style, "spiky");
  assert.deepEqual(store.ownerLook, kept);
  assert.equal(fake.activeElement, host.find("h2")[0], "focus goes back to the section heading after a save");
  stop();
});
