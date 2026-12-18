import assert from "node:assert/strict";
import { test } from "node:test";

import type { GithubWire } from "../api.ts";
import { eventText, githubStatus } from "./githubsettings.ts";

const wire = (edit: Partial<GithubWire>): GithubWire => ({ watch: true, host_acts: false, personas_act: false, login: "zhad", checked_at: null, failure: "", open: 2, events: [], ...edit });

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
