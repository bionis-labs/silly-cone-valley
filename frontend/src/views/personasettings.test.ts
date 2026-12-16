import assert from "node:assert/strict";
import { test } from "node:test";

import type { EngineSettings, Persona, PersonaDetail } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createPersonaSettings } from "./personasettings.ts";

const page = installPage();
const { fake, region } = page;

type Control = TestElement & { value: string; disabled: boolean; checked: boolean };
type Answer = { status: number; body: unknown };

const settings: EngineSettings = {
  entries: [
    { group: "Models", key: "model_builder", label: "Builder model", value: "sonnet", variable: "SCV_MODEL_BUILDER" },
    { group: "Models", key: "model_host", label: "Host model", value: "opus", variable: "SCV_MODEL_HOST" },
    { group: "Models", key: "model_fast", label: "Fast model", value: "haiku", variable: "SCV_MODEL_FAST" },
    { group: "Models", key: "model_deep", label: "Deep model", value: "opus", variable: "SCV_MODEL_DEEP" },
  ],
};

const dinesh: Persona = { id: "dinesh", name: "Dinesh", role: "builder" };
const erlich: Persona = { id: "erlich", name: "Erlich", role: "host" };

const detailOf = (persona: Persona, extra: Partial<PersonaDetail> = {}): PersonaDetail => ({
  ...persona, brief: "", model_tier: null, model: { effective: persona.role === "host" ? "opus" : "sonnet", source: "default", setting: persona.role === "host" ? "model_host" : "model_builder" }, notes_enabled: true, notes_mode: "at_once", notes_proposals: false, own_setup: false, ...extra,
});

const server = { detail: detailOf(dinesh), command: (): Answer => ({ status: 200, body: { accepted: true, result: server.detail } }) };

function open(persona: Persona = dinesh, options: { capabilities?: string[]; detail?: PersonaDetail; detailAnswer?: () => Answer } = {}) {
  server.detail = options.detail ?? detailOf(persona);
  server.command = () => ({ status: 200, body: { accepted: true, result: server.detail } });
  page.reset({
    "/api/v1/snapshot/persona/": options.detailAnswer ?? (() => ({ status: 200, body: server.detail })),
    "/api/v1/commands": () => server.command(),
  });
  const store = new Store();
  store.setPersonas([persona]);
  store.setCapabilities(options.capabilities ?? ["persona.set_model", "persona.set_memory", "memory.accept"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const ended: unknown[] = [];
  const editor = createPersonaSettings(store, persona.id, (error) => void ended.push(error));
  editor.setSettings(settings);
  editor.render(persona);
  const root = editor.node as unknown as TestElement;
  return { editor, store, root, ended };
}

const part = (root: TestElement, id: string) => root.byId(id) as Control;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });
const choose = (root: TestElement, value: string) => {
  part(root, "settings-tier").value = value;
  part(root, "settings-tier").fire("change");
};

test("the model group shows a labelled select with four choices, the effective model and where it comes from", async () => {
  const { root, editor } = open();
  await page.settle();

  const select = part(root, "settings-tier");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-tier")?.textContent, "Model");
  assert.deepEqual(select.find("option").map((option) => [option.getAttribute("value"), option.textContent]), [["default", "Follow the role"], ["fast", "Fast"], ["deep", "Deep"], ["named", "A model you name"]]);
  assert.equal(select.value, "default");
  assert.equal(part(root, "settings-tier-effective").textContent, "Dinesh runs on sonnet. That is the app's own default for every role except the host and the reviewer (SCV_MODEL_BUILDER). Set that variable and restart the app to change it for all of them.");
  assert.equal(part(root, "settings-tier-source").textContent, "App default");
  assert.equal(part(root, "settings-tier-help").textContent, "Dinesh uses the model you set for their role.");
  assert.equal(part(root, "settings-tier-save").disabled, true, "nothing to save yet");
  assert.match(select.getAttribute("aria-describedby") ?? "", /settings-tier-help/);
  editor.close();
});

test("choosing a tier updates the help line and enables Save, which sends exactly persona.set_model and shows the new effective model", async () => {
  const { root, editor } = open();
  await page.settle();
  server.detail = detailOf(dinesh, { model_tier: "deep", model: { effective: "opus", source: "persona", setting: "model_deep" } });

  choose(root, "deep");
  assert.equal(part(root, "settings-tier-help").textContent, "Dinesh always uses the deep model: slower and more thorough, and it uses more of your plan.");
  assert.equal(part(root, "settings-tier-save").disabled, false);
  part(root, "settings-tier-save").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_model", payload: { persona_id: "dinesh", tier: "deep" } }]);
  assert.equal(region.textContent, "Saved. Dinesh runs on opus from their next run. A run already going keeps its model.", "the result is announced");
  assert.equal(part(root, "settings-tier-status").textContent, "");
  assert.equal(part(root, "settings-tier-effective").textContent, "Dinesh runs on opus. You chose the deep tier for Dinesh, and that tier uses the deep model (SCV_MODEL_DEEP).");
  assert.equal(part(root, "settings-tier-source").textContent, "Chosen for this persona");
  assert.equal(part(root, "settings-tier-save").disabled, true, "saved, so nothing to save");
  assert.equal(fake.activeElement, part(root, "settings-tier"), "focus stays on the control");
  editor.close();
});

test("the Claude setup switch starts off for the cast, says what each side means and sends exactly persona.set_setup", async () => {
  const { root, editor } = open(dinesh, { capabilities: ["persona.set_model", "persona.set_memory", "persona.set_setup"] });
  await page.settle();

  const box = part(root, "settings-setup");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-setup")?.textContent, "Use my Claude setup");
  assert.equal(box.checked, false);
  assert.equal(box.disabled, false);
  assert.equal(part(root, "settings-setup-help").textContent, "Dinesh runs without your CLAUDE.md, rules, memory and hooks, in auto mode, with your skills, plugins and permission rules. The app gives Dinesh their name, role, voice, brief and the project's own CLAUDE.md.");
  server.detail = detailOf(dinesh, { own_setup: true });

  box.checked = true;
  box.fire("change");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_setup", payload: { persona_id: "dinesh", own_setup: true } }]);
  assert.equal(region.textContent, "Dinesh uses your Claude setup from their next run.", "the result is announced");
  assert.equal(part(root, "settings-setup-status").textContent, "");
  assert.match(part(root, "settings-setup-help").textContent, /^Dinesh runs as your own Claude session/);
  assert.equal(fake.activeElement, box, "focus stays on the switch");
  editor.close();
});

test("a persona the owner added has no voice from the app, only its brief", async () => {
  const celeste: Persona = { id: "celeste", name: "Celeste", role: "host", custom: true };
  const { root, editor } = open(celeste, { capabilities: ["persona.set_setup"], detail: detailOf(celeste, { own_setup: false }) });
  await page.settle();

  assert.equal(part(root, "settings-setup-help").textContent, "Celeste runs without your CLAUDE.md, rules, memory and hooks, in auto mode, with your skills, plugins and permission rules. The app gives Celeste their name, role, brief and the project's own CLAUDE.md.");
  editor.close();
});

test("without the command the setup switch is off limits and says why", async () => {
  const { root, editor } = open(dinesh, { capabilities: ["persona.set_model"] });
  await page.settle();

  assert.equal(part(root, "settings-setup").disabled, true);
  assert.equal(part(root, "settings-setup-block").hidden, false);
  assert.equal(part(root, "settings-setup-block").textContent, "This engine cannot change whether a persona uses your Claude setup.");
  editor.close();
});

test("Follow the role sends a null tier", async () => {
  const { root, editor } = open(dinesh, { detail: detailOf(dinesh, { model_tier: "fast", model: { effective: "haiku", source: "persona", setting: "model_fast" } }) });
  await page.settle();
  assert.equal(part(root, "settings-tier").value, "fast", "the saved tier is selected");
  server.detail = detailOf(dinesh);

  choose(root, "default");
  part(root, "settings-tier-save").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_model", payload: { persona_id: "dinesh", tier: null } }]);
  editor.close();
});

test("a refused save says so in plain words and puts the select back to the saved tier", async () => {
  const { root, editor } = open();
  await page.settle();
  server.command = () => ({ status: 404, body: { error: { code: "not_found", message: "persona dinesh is gone" } } });

  choose(root, "fast");
  part(root, "settings-tier-save").fire("click");
  await page.settle();

  assert.equal(part(root, "settings-tier-status").textContent, "Not changed.");
  assert.equal(part(root, "settings-tier-problem").hidden, false);
  assert.equal(part(root, "settings-tier-problem").getAttribute("role"), "alert");
  assert.match(part(root, "settings-tier-problem").textContent, /persona dinesh is gone/);
  assert.equal(part(root, "settings-tier").value, "default");
  assert.equal(fake.activeElement, part(root, "settings-tier"), "the focus is back on the select");
  editor.close();
});

test("a field problem from the engine reads as a sentence", async () => {
  const { root, editor } = open();
  await page.settle();
  server.command = () => ({ status: 400, body: { error: { code: "invalid", field: "tier", message: "tier: must be fast or deep" } } });

  choose(root, "fast");
  part(root, "settings-tier-save").fire("click");
  await page.settle();

  assert.equal(part(root, "settings-tier-problem").textContent, "The tier must be fast or deep.");
  editor.close();
});

test("a refused model name keeps the name the owner typed, says why and puts the focus back in the name field", async () => {
  const { root, editor } = open();
  await page.settle();
  server.command = () => ({ status: 400, body: { error: { code: "invalid", field: "model", message: "model: claude-nope is not a model name Claude Code takes" } } });

  choose(root, "named");
  const name = part(root, "settings-model-name");
  name.value = "claude-nope";
  name.fire("input");
  part(root, "settings-tier-save").fire("click");
  await page.settle();

  assert.equal(part(root, "settings-tier-status").textContent, "Not changed.");
  assert.equal(part(root, "settings-tier-problem").hidden, false);
  assert.equal(part(root, "settings-tier").value, "named", "the choice stays so the name can be fixed");
  assert.equal(name.value, "claude-nope");
  assert.equal(name.disabled, false);
  assert.equal(fake.activeElement, name);
  editor.close();
});

test("the host is told what a fast tier costs and what a tier never changes", async () => {
  const { root, editor } = open(erlich);
  await page.settle();

  assert.equal(part(root, "settings-tier-warning").hidden, true);
  assert.match(part(root, "settings-tier-pinned").textContent, /lede.*war room/);
  assert.equal(part(root, "settings-tier-pinned").hidden, false);
  choose(root, "fast");
  assert.equal(part(root, "settings-tier-warning").hidden, false);
  assert.match(part(root, "settings-tier-warning").textContent, /plan/);
  choose(root, "deep");
  assert.equal(part(root, "settings-tier-warning").hidden, true);
  editor.close();
});

test("a builder has no pinned note", async () => {
  const { root, editor } = open();
  await page.settle();

  assert.equal(part(root, "settings-tier-pinned").hidden, true);
  editor.close();
});

test("an engine without the command disables the control and says why beside it", async () => {
  const { root, editor } = open(dinesh, { capabilities: [] });
  await page.settle();

  assert.equal(part(root, "settings-tier").disabled, true);
  assert.equal(part(root, "settings-tier-save").disabled, true);
  assert.equal(part(root, "settings-tier-block").hidden, false);
  assert.equal(part(root, "settings-tier-block").textContent, "This engine cannot change a persona's model.");
  assert.match(part(root, "settings-tier").getAttribute("aria-describedby") ?? "", /settings-tier-block/);
  assert.equal(part(root, "settings-notes").disabled, true);
  assert.equal(part(root, "settings-notes-block").textContent, "This engine cannot change a notes setting.");
  editor.close();
});

test("the notes switch is a labelled checkbox that is on by default and explains itself", async () => {
  const { root, editor } = open();
  await page.settle();

  const box = part(root, "settings-notes");
  assert.equal(box.getAttribute("type"), "checkbox");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-notes")?.textContent, "Let Dinesh save notes");
  assert.equal(box.checked, true);
  assert.match(part(root, "settings-notes-help").textContent, /Dinesh can save short notes/);
  assert.match(part(root, "settings-conversation-note").textContent, /builder conversations carry over between tasks/);
  editor.close();
});

test("switching notes off sends exactly persona.set_memory, announces it and keeps the focus on the switch", async () => {
  const { root, editor } = open();
  await page.settle();
  server.detail = detailOf(dinesh, { notes_enabled: false, notes_mode: "off" });

  part(root, "settings-notes").checked = false;
  part(root, "settings-notes").fire("change");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_memory", payload: { persona_id: "dinesh", notes_enabled: false } }]);
  assert.equal(part(root, "settings-notes-status").textContent, "");
  assert.equal(region.textContent, "Dinesh can no longer save notes.");
  assert.match(part(root, "settings-notes-help").textContent, /Dinesh cannot save notes/);
  assert.equal(part(root, "settings-notes").checked, false);
  assert.equal(fake.activeElement, part(root, "settings-notes"));
  editor.close();
});

test("a refused notes change puts the switch back and says so", async () => {
  const { root, editor } = open();
  await page.settle();
  server.command = () => ({ status: 500, body: { error: { code: "internal", message: "Something went wrong, see the engine log" } } });

  part(root, "settings-notes").checked = false;
  part(root, "settings-notes").fire("change");
  await page.settle();

  assert.equal(part(root, "settings-notes").checked, true);
  assert.equal(part(root, "settings-notes-status").textContent, "Not changed.");
  assert.equal(part(root, "settings-notes-problem").hidden, false);
  editor.close();
});

test("a failed read shows the problem and Try again, which loads the settings", async () => {
  let fail = true;
  const { root, editor } = open(dinesh, { detailAnswer: () => (fail ? { status: 500, body: { error: { code: "internal", message: "Something went wrong, see the engine log" } } } : { status: 200, body: server.detail }) });
  await page.settle();

  assert.match(root.textContent, /Could not read the settings\./);
  assert.equal(part(root, "settings-retry").hidden, false);
  fail = false;
  part(root, "settings-retry").fire("click");
  await page.settle();

  assert.equal(part(root, "settings-retry").hidden, true);
  assert.equal(part(root, "settings-tier").value, "default");
  editor.close();
});

test("a change from elsewhere reloads the settings and announces it, but never while a save is going", async () => {
  const { root, editor, store } = open();
  await page.settle();
  server.detail = detailOf(dinesh, { model_tier: "deep", model: { effective: "opus", source: "persona", setting: "model_deep" } });

  store.ingest({ seq: 9, type: "persona.model_set", v: 1, at: "2026-12-03T10:00:00Z", data: { persona_id: "dinesh", from: null, to: "deep" } } as never);
  editor.render(dinesh);
  await page.settle();

  assert.equal(part(root, "settings-tier").value, "deep");
  assert.equal(part(root, "settings-tier-source").textContent, "Chosen for this persona");
  assert.equal(region.textContent, "The settings of Dinesh changed.");
  editor.close();
});

test("a role change reloads the effective model, which depends on the role", async () => {
  const { root, editor, store } = open();
  await page.settle();
  const before = page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/persona/")).length;
  server.detail = detailOf({ ...dinesh, role: "reviewer" }, { model: { effective: "opus", source: "default", setting: "model_reviewer" } });

  store.ingest({ seq: 10, type: "persona.role_changed", v: 1, at: "2026-12-03T10:00:00Z", data: { persona_id: "dinesh", from: "builder", to: "reviewer" } } as never);
  editor.render({ ...dinesh, role: "reviewer" });
  await page.settle();

  assert.equal(page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/persona/")).length, before + 1);
  assert.match(part(root, "settings-tier-effective").textContent, /runs on opus.*reviewers/);
  editor.close();
});

test("closing the editor stops a late answer from touching it", async () => {
  const { root, editor } = open();
  await page.settle();
  server.command = () => ({ status: 200, body: { accepted: true, result: server.detail } });

  choose(root, "fast");
  part(root, "settings-tier-save").fire("click");
  editor.close();
  await page.settle();

  assert.equal(region.textContent, "", "nothing is announced after the page was left");
});

test("the proposals switch is a labelled checkbox that is off by default and says what turning it on changes", async () => {
  const { root } = open();
  await page.settle();

  const box = part(root, "settings-notes-proposals");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-notes-proposals")?.textContent, "Hold Dinesh's new notes for my approval");
  assert.equal(box.checked, false);
  assert.equal(box.disabled, false);
  assert.match(part(root, "settings-notes-proposals-help").textContent, /saved at once and Dinesh can recall it right away/);
  assert.equal(part(root, "settings-notes-waiting").hidden, true);
});

test("turning proposals on sends exactly persona.set_memory with notes_proposals, announces it and keeps the focus", async () => {
  const { root } = open();
  await page.settle();
  server.detail = detailOf(dinesh, { notes_mode: "proposals", notes_proposals: true });

  part(root, "settings-notes-proposals").checked = true;
  part(root, "settings-notes-proposals").fire("change");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_memory", payload: { persona_id: "dinesh", notes_proposals: true } }]);
  assert.equal(part(root, "settings-notes-status").textContent, "");
  assert.equal(region.textContent, "Dinesh's new notes will wait for you.");
  assert.match(part(root, "settings-notes-proposals-help").textContent, /waits in your Inbox as a proposal.*not in their memory until you accept it/);
  assert.equal(part(root, "settings-notes-proposals").checked, true);
  assert.equal(fake.activeElement, part(root, "settings-notes-proposals"));
});

test("with notes switched off the proposals box is disabled, shows the remembered choice and says turning notes on restores it", async () => {
  const { root } = open(dinesh, { detail: detailOf(dinesh, { notes_enabled: false, notes_mode: "off", notes_proposals: true }) });
  await page.settle();

  assert.equal(part(root, "settings-notes-proposals").disabled, true);
  assert.equal(part(root, "settings-notes-proposals").checked, true, "the hold is remembered, not shown as off");
  const help = part(root, "settings-notes-proposals-help").textContent;
  assert.match(help, /turning notes on again restores it/);
  assert.match(help, /Notes already waiting stay waiting until you accept or reject them/);
});

test("the scope sentence says the hold covers the memory tool only, and that Claude Code's own memory is not held", async () => {
  const plain = open(dinesh);
  await page.settle();
  const scope = part(plain.root, "settings-notes-scope").textContent;

  assert.match(scope, /only the notes Dinesh saves with the memory tool/);
  assert.match(scope, /task note or a blocker, still reaches their recall/);
  assert.match(scope, /Claude Code's own memory follows your Claude settings and is not held/);
});

test("without the accept capability the proposals box is disabled with a plain sentence", async () => {
  const { root } = open(dinesh, { capabilities: ["persona.set_model", "persona.set_memory"] });
  await page.settle();

  assert.equal(part(root, "settings-notes-proposals").disabled, true);
  assert.equal(part(root, "settings-notes-proposals-block").textContent, "This engine cannot hold notes for approval.");
  assert.equal(part(root, "settings-notes-proposals-block").hidden, false);
});

test("a persona with notes waiting shows how many and links to the Inbox, and switching proposals off says they stay", async () => {
  const { root, store } = open(dinesh, { detail: detailOf(dinesh, { notes_mode: "at_once" }) });
  store.proposals = [
    { id: "a", persona_id: "dinesh", run_id: "", title: "One", text: "x", state: "pending", proposed_at: "2026-12-03T10:00:00Z", decided_at: null, record_id: "", reason: "" },
    { id: "b", persona_id: "dinesh", run_id: "", title: "Two", text: "x", state: "pending", proposed_at: "2026-12-03T10:01:00Z", decided_at: null, record_id: "", reason: "" },
    { id: "c", persona_id: "erlich", run_id: "", title: "Other", text: "x", state: "pending", proposed_at: "2026-12-03T10:02:00Z", decided_at: null, record_id: "", reason: "" },
  ];
  await page.settle();
  store.upsertPersona(dinesh);

  const line = part(root, "settings-notes-waiting");
  assert.equal(line.hidden, false);
  assert.ok(line.textContent.startsWith("2 notes to accept"));
  assert.ok(line.textContent.includes("2 notes are still to accept and stay there until you decide."));
  assert.equal(line.find("a")[0].getAttribute("href"), "#/inbox");
});

test("a model you name shows a checked name field, sends the name and never a tier, and shows the engine's answer", async () => {
  const { root, editor } = open();
  await page.settle();

  choose(root, "named");
  const name = part(root, "settings-model-name");
  assert.equal(part(root, "settings-tier-save").disabled, true, "no name yet");
  name.value = "-p";
  name.fire("input");
  assert.equal(part(root, "settings-model-name-problem").hidden, false);
  assert.equal(name.getAttribute("aria-invalid"), "true");
  assert.equal(part(root, "settings-tier-save").disabled, true, "a name that is not a model name cannot be saved");
  name.value = "claude-haiku-4-5";
  name.fire("input");
  assert.equal(part(root, "settings-model-name-problem").hidden, true);
  server.detail = detailOf(dinesh, { model_name: "claude-haiku-4-5", model: { effective: "claude-haiku-4-5", source: "persona", setting: "" } });
  part(root, "settings-tier-save").fire("click");
  await page.settle();

  assert.deepEqual(sent().map((call) => call.payload), [{ persona_id: "dinesh", model: "claude-haiku-4-5" }]);
  assert.equal(part(root, "settings-tier").value, "named");
  assert.equal(part(root, "settings-tier-effective").textContent, "Dinesh runs on claude-haiku-4-5. You named this model for Dinesh.");
  assert.match(part(root, "settings-model-name-help").textContent, /If Claude Code does not know the model, the next run fails and says so\./);
  editor.close();
});
