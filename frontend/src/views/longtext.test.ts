import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { longText } from "./longtext.ts";

installPage();
const drawn = (text: string) => longText("brief", text) as unknown as TestElement;

test("a short text is a plain paragraph", () => {
  const node = drawn("Ship it.");
  assert.equal(node.tag, "p");
  assert.equal(node.textContent, "Ship it.");
});

test("a long text, or one with many lines, opens on Show all and stays open when the page draws it again", () => {
  for (const text of ["word ".repeat(400), "line\n".repeat(30)]) {
    const node = drawn(text);
    const toggle = node.find("button")[0]!;
    assert.ok(node.textContent.includes(text));
    assert.equal(node.getAttribute("data-open"), "false");
    assert.equal(toggle.getAttribute("aria-expanded"), "false");
    toggle.click();
    assert.equal(node.getAttribute("data-open"), "true");
    assert.equal(toggle.textContent, "Show less");
    const again = drawn(text);
    assert.equal(again.getAttribute("data-open"), "true");
    again.find("button")[0]!.click();
    assert.equal(drawn(text).getAttribute("data-open"), "false");
  }
});
