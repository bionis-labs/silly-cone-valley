import assert from "node:assert/strict";
import { test } from "node:test";

import type { GithubWire } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createGithubSection, eventText, githubStatus } from "./githubsettings.ts";

const page = installPage();

const wire = (edit: Partial<GithubWire>): GithubWire => ({ watch: true, host_acts: false, personas_act: false, delivery: "draft_pr", login: "zhad", checked_at: null, failure: "", open: 2, events: [], ...edit });

test("the GitHub line says off, who is watched, or why the look failed", () => {
  assert.equal(githubStatus(null), "Off.");
  assert.equal(githubStatus(wire({ watch: false })), "Off.");
  assert.equal(githubStatus(wire({ login: "" })), "Looking at GitHub.");
  assert.equal(githubStatus(wire({})), "Watching as zhad, 2 open pull requests.");
  assert.equal(githubStatus(wire({ open: 1 })), "Watching as zhad, 1 open pull request.");
  assert.equal(githubStatus(wire({ failure: "gh is not installed" })), "Could not look at GitHub: gh is not installed");
});

test("an event reads without the address the link already carries", () => {
  assert.equal(eventText('dani asked you to review a/b#7 "Add it" (https://github.com/a/b/pull/7)'), 'dani asked you to review a/b#7 "Add it"');
  assert.equal(eventText("no address here"), "no address here");
});

test("the delivery dropdown lists the four stops, shows the stored one and saves the choice with the other switches", async () => {
  const store = new Store();
  store.github = wire({ delivery: "open_pr", personas_act: true });
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: null } }), "/api/v1/snapshot/github": () => ({ status: 200, body: wire({ delivery: "local" }) }) });
  const section = createGithubSection(store);
  section.render();
  const node = section.node as unknown as TestElement;
  const select = node.find("select").find((input) => input.id === "settings-github-delivery")!;

  assert.deepEqual(select.find("option").map((option) => option.textContent), ["Commit locally", "Push to remote", "Draft pull request", "Open pull request"]);
  assert.equal(node.find("label").find((label) => label.getAttribute("for") === "settings-github-delivery")!.textContent, "Deliver finished work");
  assert.equal(select.value, "open_pr");
  select.value = "local";
  select.fire("change");
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(String(call.body))), [{ type: "github.set", payload: { watch: true, host_acts: false, personas_act: true, delivery: "local" } }]);
});
