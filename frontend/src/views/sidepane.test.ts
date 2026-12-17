import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createSidePane } from "./sidepane.ts";

const page = installPage();

function open() {
  const chat = new TestElement("div", page.fake);
  const asks = new TestElement("div", page.fake);
  const files = new TestElement("div", page.fake);
  const closed: string[] = [];
  const side = createSidePane("Side");
  side.define({ id: "chat", label: "Chat", node: chat as unknown as HTMLElement });
  side.define({ id: "asks", label: "Waiting for you", node: asks as unknown as HTMLElement, onClose: () => closed.push("asks") });
  side.define({ id: "files", label: "Report", node: files as unknown as HTMLElement, onClose: () => closed.push("files") });
  const root = side.element as unknown as TestElement;
  const panelOf = (node: TestElement) => node.parentElement!;
  const tab = (label: string) => root.find("button").find((button) => button.className === "side-tab" && button.textContent === label)!;
  return { side, root, chat, asks, files, closed, panelOf, tab };
}

test("with no tab present the pane is hidden, and with one present there is no tab strip", () => {
  const { side, root, panelOf, chat } = open();
  assert.equal(root.hidden, true);
  side.present("chat", true);
  assert.equal(root.hidden, false);
  assert.equal(root.find("div").find((node) => node.className === "side-tabs")!.hidden, true);
  assert.equal(panelOf(chat).hidden, false);
});

test("a second tab shows the strip, keeps the first one in front, and a click switches", () => {
  const { side, root, panelOf, chat, asks, tab } = open();
  side.present("chat", true);
  side.present("asks", true);
  assert.equal(root.find("div").find((node) => node.className === "side-tabs")!.hidden, false);
  assert.equal(side.shown(), "chat");
  tab("Waiting for you").fire("click");
  assert.equal(side.shown(), "asks");
  assert.equal(panelOf(asks).hidden, false);
  assert.equal(panelOf(chat).hidden, true);
  assert.equal(tab("Waiting for you").getAttribute("aria-selected"), "true");
  assert.equal(tab("Chat").getAttribute("aria-selected"), "false");
});

test("closing the tab in front brings back the one that was in front before it, not just the first", () => {
  const { side, panelOf, asks, files } = open();
  side.present("chat", true);
  side.present("asks", true);
  side.show("asks");
  side.present("files", true);
  side.show("files");
  side.present("files", false);
  assert.equal(side.shown(), "asks");
  assert.equal(panelOf(asks).hidden, false);
  assert.equal(panelOf(files).hidden, true);
  side.present("asks", false);
  assert.equal(side.shown(), "chat");
});

test("a tab that appears behind the one in front does not take over", () => {
  const { side } = open();
  side.present("chat", true);
  side.present("asks", true);
  assert.equal(side.shown(), "chat");
});

test("when the last tab goes the pane hides, and a tab that returns shows again", () => {
  const { side, root } = open();
  side.present("asks", true);
  side.present("asks", false);
  assert.equal(root.hidden, true);
  side.present("asks", true);
  assert.equal(root.hidden, false);
  assert.equal(side.shown(), "asks");
});

test("a tab with a close handler has a close button that calls it", () => {
  const { side, root, closed } = open();
  side.present("chat", true);
  side.present("asks", true);
  const shut = root.find("button").filter((button) => button.className === "side-tab-close");
  assert.equal(shut.length, 2);
  assert.equal(root.find("button").filter((button) => button.className === "side-tab-close" && button.getAttribute("aria-label") === "Close Waiting for you").length, 1);
  shut[0].fire("click");
  assert.deepEqual(closed, ["asks"]);
});

test("a new label shows on the tab and its close button, and attention marks the tab", () => {
  const { side, root, tab } = open();
  side.present("chat", true);
  side.present("asks", true);
  side.label("asks", "Waiting for you (2)", true);
  assert.equal(tab("Waiting for you (2)").parentElement!.getAttribute("data-attention"), "true");
  assert.equal(root.find("button").filter((button) => button.getAttribute("aria-label") === "Close Waiting for you (2)").length, 1);
});

test("the arrow keys move between the present tabs and wrap", () => {
  const { side, tab } = open();
  side.present("chat", true);
  side.present("asks", true);
  side.present("files", true);
  tab("Chat").fire("keydown", { key: "ArrowRight" });
  assert.equal(side.shown(), "asks");
  tab("Waiting for you").fire("keydown", { key: "ArrowRight" });
  tab("Report").fire("keydown", { key: "ArrowRight" });
  assert.equal(side.shown(), "chat");
  tab("Chat").fire("keydown", { key: "ArrowLeft" });
  assert.equal(side.shown(), "files");
});
