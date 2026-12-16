import assert from "node:assert/strict";
import { test } from "node:test";

import type { SkillReview } from "../skillsmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { detailOf, library, skillOf } from "../testing/skillskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountSkills } from "./skills.ts";

const page = installPage();
const { fake } = page;

type Control = TestElement & { value: string; checked: boolean };

const reviewed: SkillReview = { skill: detailOf(skillOf("fresh-skill", { source: "installed", hash: "f".repeat(64), origin: { kind: "text", detail: "", at: null } })), skipped: [], asked: "" };

function open() {
  page.reset({
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: library() }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: reviewed } }),
  });
  const store = new Store();
  store.setPersonas(team("dinesh\tDinesh\tbuilder"));
  store.setCapabilities(["skill.preview", "skill.install", "skill.remove", "persona.set_skill"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountSkills(host as unknown as HTMLElement, store);
  return { host, stop };
}

const part = (host: TestElement, id: string) => host.byId(id) as Control;

test("Install a skill in the page head opens a dialog around the install form, focuses its field and gives focus back on close", async () => {
  const { host, stop } = open();
  await page.settle();
  const jump = part(host, "skills-install-jump");

  assert.equal(jump.tag, "button");
  assert.equal(jump.textContent, "Install a skill");
  assert.equal(jump.getAttribute("aria-controls"), "skill-dialog");
  assert.equal(part(host, "skill-dialog").open, false);
  assert.equal(jump.parent!.className, "page-actions");

  jump.fire("click");

  assert.equal(part(host, "skill-dialog").open, true);
  assert.equal(fake.activeElement, part(host, "skill-value"));
  assert.equal(part(host, "skill-install-form").getAttribute("aria-labelledby"), "skill-dialog-title");

  part(host, "skill-dialog").close();
  await new Promise((resolve) => setTimeout(resolve, 5));
  assert.equal(fake.activeElement, jump);
  stop();
});

test("when the review appears it is scrolled into view and its heading takes the focus", async () => {
  const { host, stop } = open();
  await page.settle();
  part(host, "skill-source-text").checked = true;
  part(host, "skill-source-text").fire("change");
  part(host, "skill-value-text").value = "---\nname: fresh-skill\n---\nbody\n";
  part(host, "skill-value-text").fire("input");

  part(host, "skill-install-form").fire("submit");
  await page.settle();

  assert.equal(part(host, "skill-review-box").hidden, false);
  assert.equal(part(host, "skill-review-box").scrolled.length, 1);
  assert.equal(fake.activeElement, part(host, "skill-review-title"));
  stop();
});
