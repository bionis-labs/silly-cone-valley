import assert from "node:assert/strict";
import { test } from "node:test";

import type { Memory, Persona, Usage } from "../api.ts";
import { routeHref } from "../mobilemodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { engineSettings } from "../testing/settingskit.ts";
import { library } from "../testing/skillskit.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobilePerson } from "./mobileperson.ts";

const page = installPage();
const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder");

const usage: Usage = {
  as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, windows: [],
  personas: [{ persona_id: "dinesh", runs: 4, turns: 12, input_tokens: 1500, output_tokens: 90000, cache_read_tokens: 5, cache_write_tokens: 6, context_tokens: 42000 }],
  rooms: { opened: 0, decided: 0, to_you: 0, closed: 0, runs: 0, turns: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0 },
};

const memory: Memory = {
  persona_id: "dinesh",
  notes: [{ id: "personas/dinesh/notes/n1", title: "Cache keys", text: "Keys hash the whole request.", saved_at: "2026-11-27T10:00:00Z" }],
  log: [],
};

function open(personaId: string, people: Persona[] = roster) {
  page.reset({
    "/api/v1/snapshot/settings": () => ({ status: 200, body: engineSettings }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: memory }),
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: library() }),
    "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: [], next: 0 } }),
    "/api/v1/snapshot/usage": () => ({ status: 200, body: usage }),
    "/api/v1/snapshot/persona/": () => ({ status: 200, body: { id: personaId, name: "Dinesh", role: "builder", custom: false, brief: "Plain words.", model_tier: null, model: { effective: "sonnet", source: "default", setting: "model_builder" }, notes_enabled: true } }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { id: personaId, name: "Dinesh R", role: "builder" } } }),
  });
  const store = new Store();
  store.setPersonas(people);
  store.setCapabilities(["persona.rename"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage, goals: [] });
  const screen = createMobilePerson(store, personaId);
  screen.render();
  return { screen, store, node: screen.node as unknown as TestElement };
}

test("the person screen shows who they are, what they do, how much they have run, and their brief", async () => {
  const { screen, node } = open("dinesh");
  await page.settle();
  screen.render();
  assert.equal(node.find("h1")[0]!.textContent, "Dinesh");
  assert.ok(node.textContent.includes("Builder"));
  assert.ok(node.textContent.includes("task's own git worktree"));
  assert.ok(node.textContent.includes("Runs"));
  assert.ok(node.textContent.includes("12") || node.textContent.includes("4"));
  assert.equal(node.find("textarea")[0]!.value, "Plain words.");
  assert.ok(node.find("a").some((link) => link.getAttribute("href") === routeHref("talk", "dinesh")));
  screen.stop();
});

test("renaming sends persona.rename and the new name replaces the old one on the screen", async () => {
  const { screen, node, store } = open("dinesh");
  await page.settle();
  const input = node.find("input").find((field) => field.getAttribute("id") === "field-person-dinesh")!;
  input.value = "Dinesh R";
  const form = node.find("form").find((candidate) => candidate.className === "rename")!;
  form.fire("submit");
  await page.settle();
  assert.ok(page.commands().some((call) => String(call.body).includes("persona.rename")));
  assert.equal(store.nameOf("dinesh"), "Dinesh R");
  screen.render();
  assert.equal(node.find("h1")[0]!.textContent, "Dinesh R");
  screen.stop();
});

test("a person who is not on the floor gets a plain note instead of the settings", () => {
  const { screen, node } = open("nobody");
  assert.equal(node.find("h1")[0]!.textContent, "Person not found");
  assert.deepEqual(node.find("textarea"), []);
  screen.stop();
});
