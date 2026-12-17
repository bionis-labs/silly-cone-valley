import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { approval, boardOf, deskOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";

const page = installPage();

function open() {
  page.reset({});
  const store = new Store();
  store.setPersonas(team("dinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer"));
  store.load(deskOf([run("r1", "dinesh", { approvals: [approval("a1")] }), run("r2", "gilfoyle", { approvals: [approval("a2")] })]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", page.fake);
  const stop = mountInbox(host as unknown as HTMLElement, store);
  return { host, stop, store };
}

const pane = (host: TestElement) => host.find("div").find((node) => node.className === "detail")!;

test("the detail pane is a labelled region that shows the selected request, and a pick moves it", () => {
  const { host, stop } = open();

  assert.equal(pane(host).getAttribute("role"), "region");
  assert.equal(pane(host).getAttribute("aria-label"), "The selected request");
  assert.equal(pane(host).find("article")[0].getAttribute("data-approval"), "a1");

  host.byId("pick-a2")!.fire("click");
  assert.equal(pane(host).find("article")[0].getAttribute("data-approval"), "a2");
  assert.equal(host.byId("pick-a2")!.getAttribute("aria-pressed"), "true");
  assert.equal(host.byId("pick-a1")!.getAttribute("aria-pressed"), "false");
  stop();
});

test("a store update that changes nothing about the requests keeps the selection and the pane's card", () => {
  const { host, stop, store } = open();
  host.byId("pick-a2")!.fire("click");
  const card = pane(host).find("article")[0];

  store.setCapabilities(["task.create"]);

  assert.equal(host.byId("pick-a2")!.getAttribute("aria-pressed"), "true");
  assert.equal(pane(host).find("article")[0], card, "the same card, so what was typed in it stays");
  stop();
});
