import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import type { Look } from "../voxel.js";
import { createLookPreview, turnWord } from "./lookpreview.ts";

installPage();

const look: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", outfit: "ziphoodie", acc: ["headset"] };

test("a turn is named by how far it is from the front, and a full circle is the front again", () => {
  assert.equal(turnWord(0), "Front");
  assert.equal(turnWord(1), "Turned 90 degrees");
  assert.equal(turnWord(2), "Turned 180 degrees");
  assert.equal(turnWord(-1), "Turned 270 degrees");
  assert.equal(turnWord(4), "Front");
});

test("the turn buttons rotate the figure a quarter at a time and say where it faces", () => {
  const preview = createLookPreview();
  preview.set(look);
  const root = preview.node as unknown as TestElement;
  const facing = root.byId("look-facing") as TestElement;
  assert.equal(facing.textContent, "Figure: front.");
  (root.byId("look-turn-right") as TestElement).fire("click");
  assert.equal(facing.textContent, "Figure: turned 90 degrees.");
  (root.byId("look-turn-left") as TestElement).fire("click");
  (root.byId("look-turn-left") as TestElement).fire("click");
  assert.equal(facing.textContent, "Figure: turned 270 degrees.");
  preview.stop();
});
