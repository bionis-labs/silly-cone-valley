import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { team } from "../testing/floorkit.ts";
import { TestElement } from "../testing/testdom.ts";
import { setupHelp } from "../personaeditmodel.ts";
import { createPersonaForm } from "./personaform.ts";

const page = installPage();
const { fake, region } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };

type Typed = TestElement & { value: string; selectedIndex: number; disabled: boolean };

function open(personas: Persona[] = roster, capabilities = ["persona.add"], answer: () => { status: number; body: unknown } = () => ({ status: 200, body: { accepted: true, result: celeste } })) {
  page.reset({ "/api/v1/commands": answer });
  const store = new Store();
  store.setCapabilities(capabilities);
  store.setPersonas(personas);
  let ended = 0;
  const form = createPersonaForm(store, { ended: () => void ended++ });
  const root = form.root as unknown as TestElement;
  (root.byId("add-role") as Typed).value = "builder";
  return { store, form, root, ended: () => ended };
}

const field = (root: TestElement, id: string) => root.byId(id) as Typed;
const type = (root: TestElement, id: string, text: string) => {
  const el = field(root, id);
  el.value = text;
  el.fire("input");
};
const submit = async (root: TestElement) => {
  const event = root.find("form")[0].fire("submit");
  await page.settle();
  return event;
};
const problem = (root: TestElement) => root.byId("add-problem")!;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("the form has a label for every field, a heading, and a role choice without the host", () => {
  const { root } = open();

  assert.equal(root.find("h2")[0].textContent, "Add a persona");
  for (const id of ["add-name", "add-id", "add-role", "add-brief"]) {
    const label = root.find("label").find((candidate) => candidate.getAttribute("for") === id);
    assert.ok(label, `${id} has a label`);
  }
  const roles = field(root, "add-role").find("option").map((option) => option.getAttribute("value"));
  assert.ok(!roles.includes("host"));
  assert.equal(roles.length, 10);
  assert.equal(field(root, "add-submit").textContent, "Add persona");
  assert.equal(field(root, "add-id").getAttribute("aria-describedby"), "add-id-hint");
  assert.ok(root.byId("add-id-hint"));
});

test("typing a name fills in the id until the owner edits the id, and the id stays editable", () => {
  const { root } = open();

  type(root, "add-name", "Big Head Two");
  assert.equal(field(root, "add-id").value, "big-head-two");
  type(root, "add-id", "bh2");
  type(root, "add-name", "Big Head Three");
  assert.equal(field(root, "add-id").value, "bh2");
  type(root, "add-id", "");
  type(root, "add-name", "Ada");
  assert.equal(field(root, "add-id").value, "ada");
});

test("the form sends the typed fields, announces the new persona and empties itself", async () => {
  const { root, store } = open();
  type(root, "add-name", "Celeste");
  type(root, "add-brief", "Plain words.");
  field(root, "add-role").value = "pm";

  await submit(root);

  assert.deepEqual(sent(), [{ type: "persona.add", payload: { id: "celeste", name: "Celeste", role: "pm", brief: "Plain words." } }]);
  assert.equal(region.textContent, "Added Celeste.");
  assert.equal(field(root, "add-name").value, "");
  assert.equal(field(root, "add-id").value, "");
  assert.equal(field(root, "add-brief").value, "");
  assert.equal(store.personaOf("celeste")?.custom, true);
  assert.equal(problem(root).hidden, true);
});

test("the Use my Claude setup switch is in the form, off, with the words of the profile", () => {
  const { root } = open(roster, ["persona.add", "persona.set_setup"]);
  const setup = root.byId("add-setup") as TestElement & { checked: boolean };
  const label = root.find("label").find((candidate) => candidate.getAttribute("for") === "add-setup");

  assert.equal(label?.textContent, "Use my Claude setup");
  assert.ok(!setup.checked);
  assert.equal(setup.getAttribute("aria-describedby"), "add-setup-help");
  type(root, "add-name", "Celeste");
  assert.equal(root.byId("add-setup-help")!.textContent, setupHelp("Celeste", false, true));
  setup.checked = true;
  setup.fire("change");
  assert.equal(root.byId("add-setup-help")!.textContent, setupHelp("Celeste", true, true));
});

test("with the switch on the form adds the persona and then turns their setup on; off it sends the add only", async () => {
  const { root, store } = open(roster, ["persona.add", "persona.set_setup"], () => ({ status: 200, body: { accepted: true, result: { ...celeste, own_setup: sent().at(-1)?.type === "persona.set_setup" } } }));
  type(root, "add-name", "Celeste");
  field(root, "add-role").value = "pm";
  (root.byId("add-setup") as TestElement & { checked: boolean }).checked = true;

  await submit(root);

  assert.deepEqual(sent().map((call) => call.type), ["persona.add", "persona.set_setup"]);
  assert.deepEqual(sent()[1].payload, { persona_id: "celeste", own_setup: true });
  assert.equal(store.personaOf("celeste")?.own_setup, true);
  assert.equal((root.byId("add-setup") as TestElement & { checked: boolean }).checked, false);
  assert.equal(problem(root).hidden, true);

  const off = open(roster, ["persona.add", "persona.set_setup"]);
  type(off.root, "add-name", "Ada");
  await submit(off.root);
  assert.deepEqual(sent().map((call) => call.type), ["persona.add"]);
});

test("a setup switch that could not be saved says the persona was added without it", async () => {
  const { root, store } = open(roster, ["persona.add", "persona.set_setup"], () =>
    sent().at(-1)?.type === "persona.set_setup" ? { status: 500, body: { error: { code: "internal", message: "Something went wrong." } } } : { status: 200, body: { accepted: true, result: celeste } },
  );
  type(root, "add-name", "Celeste");
  (root.byId("add-setup") as TestElement & { checked: boolean }).checked = true;

  await submit(root);

  assert.equal(store.personaOf("celeste")?.custom, true);
  assert.equal(problem(root).hidden, false);
  assert.match(problem(root).textContent, /^Celeste was added without your Claude setup\. .* Turn it on in Settings on their profile\.$/);
});

test("without the setup capability the switch is hidden and never sent", async () => {
  const { root } = open(roster, ["persona.add"]);
  assert.equal(root.byId("add-setup-help")!.hidden, true);
  (root.byId("add-setup") as TestElement & { checked: boolean }).checked = true;
  type(root, "add-name", "Celeste");

  await submit(root);

  assert.deepEqual(sent().map((call) => call.type), ["persona.add"]);
});

test("a form with a mistake is not sent: the problem is in an alert, the field is marked and focused", async () => {
  const { root } = open();
  type(root, "add-name", "Ada");
  type(root, "add-id", "erlich");

  await submit(root);

  assert.deepEqual(sent(), []);
  assert.equal(problem(root).getAttribute("role"), "alert");
  assert.equal(problem(root).textContent, "There is already a persona with that id.");
  assert.equal(field(root, "add-id").getAttribute("aria-invalid"), "true");
  assert.equal(fake.activeElement, field(root, "add-id"));
  type(root, "add-name", "");
  field(root, "add-id").value = "ada";
  await submit(root);
  assert.equal(problem(root).textContent, "Enter a name.");
  assert.equal(fake.activeElement, field(root, "add-name"));
  assert.equal(field(root, "add-id").getAttribute("aria-invalid"), null);
});

test("an id the engine reserves is refused with its sentence before anything is sent", async () => {
  const { root } = open();
  type(root, "add-name", "Owner");

  await submit(root);

  assert.deepEqual(sent(), []);
  assert.equal(problem(root).textContent, "That id is reserved.");
  assert.equal(field(root, "add-id").getAttribute("aria-invalid"), "true");
  assert.equal(fake.activeElement, field(root, "add-id"));
});

test("the counter follows the brief, and a brief over the limit is refused before it is sent", async () => {
  const { root } = open();
  type(root, "add-name", "Ada");
  type(root, "add-brief", "héllo");
  assert.equal(root.byId("add-brief-count")!.textContent, "5 of 4,000 characters");

  type(root, "add-brief", "x".repeat(4001));
  await submit(root);

  assert.equal(root.byId("add-brief-count")!.textContent, "4,001 of 4,000 characters");
  assert.equal(problem(root).textContent, "The brief is 4,001 characters. The limit is 4,000.");
  assert.deepEqual(sent(), []);
});

test("with every desk taken the form says so and sends nothing", async () => {
  const { root } = open([...roster, celeste]);
  type(root, "add-name", "Ada");

  await submit(root);

  assert.equal(root.byId("add-desk")!.hidden, false);
  assert.equal(root.byId("add-desk")!.textContent, "The office has no free desk.");
  assert.equal(field(root, "add-submit").getAttribute("aria-disabled"), "true");
  assert.equal(problem(root).textContent, "The office has no free desk.");
  assert.deepEqual(sent(), []);
});

test("an engine refusal is shown as the engine's sentence and the typed fields stay", async () => {
  const { root } = open(roster, ["persona.add"], () => ({ status: 409, body: { error: { code: "conflict", message: "The office has no free desk." } } }));
  type(root, "add-name", "Ada");

  await submit(root);

  assert.equal(problem(root).textContent, "The office has no free desk.");
  assert.equal(problem(root).hidden, false);
  assert.equal(field(root, "add-name").value, "Ada");
  assert.equal(sent().length, 1);
});

test("an engine field error reads as a sentence", async () => {
  const { root } = open(roster, ["persona.add"], () => ({ status: 400, body: { error: { code: "invalid", message: "name: is too long", field: "name" } } }));
  type(root, "add-name", "Ada");

  await submit(root);

  assert.equal(problem(root).textContent, "Name is too long.");
});

test("the same form sent twice reuses its idempotency key, and a new one after a success gets a new key", async () => {
  let fail = true;
  const { root } = open(roster, ["persona.add"], () => (fail ? { status: 500, body: { error: { code: "internal", message: "Something went wrong." } } } : { status: 200, body: { accepted: true, result: celeste } }));
  type(root, "add-name", "Celeste");

  await submit(root);
  fail = false;
  await submit(root);
  type(root, "add-name", "Celeste");
  await submit(root);

  const keys = page.commands().map((call) => call.key);
  assert.equal(keys[0], keys[1]);
  assert.notEqual(keys[1], keys[2]);
});

test("without the capability the form is hidden and a session that ended is handed to the page", async () => {
  const hidden = open(roster, []);
  assert.equal(hidden.root.hidden, true);

  const { root, ended } = open(roster, ["persona.add"], () => ({ status: 401, body: { error: { code: "unauthenticated", message: "Your session ended." } } }));
  type(root, "add-name", "Ada");
  await submit(root);

  assert.equal(ended(), 1);
  assert.equal(problem(root).hidden, true);
});
