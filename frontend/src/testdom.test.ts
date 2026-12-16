import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "./testing/pageenv.ts";
import { TestElement } from "./testing/testdom.ts";

const page = installPage();

test("a failed assertion about one element prints that element, not the whole document it sits in", () => {
  const section = new TestElement("section", page.fake);
  for (let i = 0; i < 3000; i++) section.append(new TestElement("div", page.fake), `row ${i}`);
  const heading = new TestElement("h2", page.fake);
  heading.setAttribute("id", "settings-engine");
  section.append(heading);
  page.body.append(section);
  heading.focus();
  assert.throws(
    () => assert.equal(heading, null),
    (error: Error) => error.message.includes("settings-engine") && !error.message.includes("row 2999") && error.message.length < 2000,
  );
});
