import assert from "node:assert/strict";
import { test } from "node:test";

import type { EngineSettings, Persona, PersonaDetail } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { holdAnswer, installPage } from "../testing/pageenv.ts";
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
  ...persona, brief: "", model_tier: null, chrome: null, chrome_everyone: false, model: { effective: persona.role === "host" ? "opus" : "sonnet", source: "default", setting: persona.role === "host" ? "model_host" : "model_builder" }, notes_enabled: true, notes_mode: "at_once", notes_proposals: false, own_setup: false, ...extra,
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
  assert.equal(part(root, "settings-tier-save").disabled, true, "nothing to save yet");
  editor.close();
});

test("choosing a tier enables Save, which sends exactly persona.set_model and shows the new effective model", async () => {
  const { root, editor } = open();
  await page.settle();
  server.detail = detailOf(dinesh, { model_tier: "deep", model: { effective: "opus", source: "persona", setting: "model_deep" } });

  choose(root, "deep");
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

test("the Claude setup switch starts off for the cast and sends exactly persona.set_setup", async () => {
  const { root, editor } = open(dinesh, { capabilities: ["persona.set_model", "persona.set_memory", "persona.set_setup"] });
  await page.settle();

  const box = part(root, "settings-setup");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-setup")?.textContent, "Use my Claude setup");
  assert.equal(box.checked, false);
  assert.equal(box.disabled, false);
  server.detail = detailOf(dinesh, { own_setup: true });

  box.checked = true;
  box.fire("change");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_setup", payload: { persona_id: "dinesh", own_setup: true } }]);
  assert.equal(region.textContent, "Dinesh uses your Claude setup from their next run.", "the result is announced");
  assert.equal(part(root, "settings-setup-status").textContent, "");
  assert.equal(fake.activeElement, box, "focus stays on the switch");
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

test("the host is told what a fast tier costs", async () => {
  const { root, editor } = open(erlich);
  await page.settle();

  assert.equal(part(root, "settings-tier-warning").hidden, true);
  choose(root, "fast");
  assert.equal(part(root, "settings-tier-warning").hidden, false);
  assert.match(part(root, "settings-tier-warning").textContent, /plan/);
  choose(root, "deep");
  assert.equal(part(root, "settings-tier-warning").hidden, true);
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

test("the notes switch is a labelled checkbox that is on by default", async () => {
  const { root, editor } = open();
  await page.settle();

  const box = part(root, "settings-notes");
  assert.equal(box.getAttribute("type"), "checkbox");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-notes")?.textContent, "Let Dinesh save notes");
  assert.equal(box.checked, true);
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

test("the proposals switch is a labelled checkbox that is off by default", async () => {
  const { root } = open();
  await page.settle();

  const box = part(root, "settings-notes-proposals");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-notes-proposals")?.textContent, "Hold Dinesh's new notes for my approval");
  assert.equal(box.checked, false);
  assert.equal(box.disabled, false);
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
  assert.equal(part(root, "settings-notes-proposals").checked, true);
  assert.equal(fake.activeElement, part(root, "settings-notes-proposals"));
});

test("with notes switched off the proposals box is disabled and shows the remembered choice", async () => {
  const { root } = open(dinesh, { detail: detailOf(dinesh, { notes_enabled: false, notes_mode: "off", notes_proposals: true }) });
  await page.settle();

  assert.equal(part(root, "settings-notes-proposals").disabled, true);
  assert.equal(part(root, "settings-notes-proposals").checked, true, "the hold is remembered, not shown as off");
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
  editor.close();
});

const chromeCapable = ["persona.set_model", "persona.set_runtime", "persona.set_chrome"];
const labelsOf = (root: TestElement) => part(root, "settings-chrome").find("option").map((option) => [option.getAttribute("value"), option.textContent]);

test("Use my Chrome is a labelled select whose first choice says what the default is now", async () => {
  for (const [everyone, first] of [[false, "Default (off)"], [true, "Default (on)"]] as const) {
    const { root, editor } = open(dinesh, { capabilities: chromeCapable, detail: detailOf(dinesh, { chrome_everyone: everyone }) });
    await page.settle();

    assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-chrome")?.textContent, "Use my Chrome");
    assert.deepEqual(labelsOf(root), [["", first], ["on", "On"], ["off", "Off"]]);
    assert.equal(part(root, "settings-chrome").value, "");
    assert.equal(part(root, "settings-chrome").disabled, false);
    editor.close();
  }
});

test("choosing On, Off and Default sends persona.set_chrome with on, off and null", async () => {
  const { root, editor } = open(dinesh, { capabilities: chromeCapable });
  await page.settle();
  const select = part(root, "settings-chrome");

  for (const [value, saved, said] of [["on", "on", "From the next run, Dinesh can use your Chrome."], ["off", "off", "From the next run, Dinesh works without your Chrome."], ["", null, "From the next run, Dinesh follows the default (off)."]] as const) {
    server.detail = detailOf(dinesh, { chrome: saved });
    select.value = value;
    select.fire("change");
    await page.settle();
    assert.equal(region.textContent, said);
    assert.equal(select.value, value);
    assert.equal(fake.activeElement, select);
  }

  assert.deepEqual(sent(), ["on", "off", null].map((chrome) => ({ type: "persona.set_chrome", payload: { persona_id: "dinesh", chrome } })));
  editor.close();
});

test("a refused Chrome choice puts the select back and shows the engine's sentence", async () => {
  const { root, editor } = open(dinesh, { capabilities: chromeCapable });
  await page.settle();
  server.command = () => ({ status: 409, body: { error: { code: "conflict", message: "Chrome must be on, off or null." } } });
  const select = part(root, "settings-chrome");

  select.value = "on";
  select.fire("change");
  await page.settle();

  assert.equal(select.value, "");
  assert.equal(select.disabled, false);
  assert.equal(part(root, "settings-chrome-problem").hidden, false);
  assert.match(part(root, "settings-chrome-problem").textContent, /Chrome must be on, off or null/);
  editor.close();
});

test("without the command the Chrome select is off limits", async () => {
  const { root, editor } = open(dinesh, { capabilities: ["persona.set_model"] });
  await page.settle();
  assert.equal(part(root, "settings-chrome").disabled, true);
  editor.close();
});

test("the Chrome group is only there for a persona on Claude, and comes back with it", async () => {
  for (const runtime of ["codex", "antigravity"]) {
    const { root, editor } = open(dinesh, { capabilities: chromeCapable, detail: detailOf(dinesh, { runtime, chrome: "on" }) });
    await page.settle();
    assert.equal(part(root, "settings-chrome-group").parentElement?.hidden, true);

    server.detail = detailOf(dinesh, { runtime: "claude", chrome: "on" });
    part(root, "settings-runtime").value = "claude";
    part(root, "settings-runtime").fire("change");
    await page.settle();
    assert.equal(part(root, "settings-chrome-group").parentElement?.hidden, false);
    assert.equal(part(root, "settings-chrome").value, "on");
    editor.close();
  }
});

test("a Chrome change from another window, for this persona or for everyone, reloads the open settings", async () => {
  const { root, editor, store } = open(dinesh, { capabilities: chromeCapable });
  await page.settle();
  store.subscribe(() => editor.render(dinesh));
  const at = "2026-12-03T10:00:00Z";

  server.detail = detailOf(dinesh, { chrome: "off" });
  store.ingest({ seq: 1, type: "persona.chrome_set", v: 1, at, data: { persona_id: "dinesh", chrome: "off" } } as never);
  await page.settle();
  assert.equal(part(root, "settings-chrome").value, "off");

  server.detail = detailOf(dinesh, { chrome: "off", chrome_everyone: true });
  store.ingest({ seq: 2, type: "settings.changed", v: 1, at, data: { key: "chrome", from: "off", to: "on" } } as never);
  await page.settle();
  assert.equal(labelsOf(root)[0][1], "Default (on)");
  assert.equal(part(root, "settings-chrome").value, "off");
  editor.close();
});

const at = "2026-12-03T10:00:00Z";
const chromeSet = (seq: number) => ({ seq, type: "persona.chrome_set", v: 1, at, data: { persona_id: "dinesh", chrome: "on" } }) as never;
const everyoneSet = (seq: number) => ({ seq, type: "settings.changed", v: 1, at, data: { key: "chrome", from: "off", to: "on" } }) as never;
const reads = () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/persona/")).length;
const resync = (store: Store) => store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
const followed = async (persona: Persona = dinesh) => {
  const opened = open(persona, { capabilities: chromeCapable });
  await page.settle();
  opened.store.subscribe(() => opened.editor.render(persona));
  return { ...opened, select: part(opened.root, "settings-chrome") };
};

test("following the default says which default, from the engine's answer", async () => {
  const { select, editor } = await followed();
  server.detail = detailOf(dinesh, { chrome_everyone: true });
  select.value = "";
  select.fire("change");
  await page.settle();
  assert.equal(region.textContent, "From the next run, Dinesh follows the default (on).");
  editor.close();
});

test("a read that was out when a save answered does not put the old value back", async () => {
  const { store, select, editor } = await followed();
  server.detail = detailOf(dinesh, { chrome: "on" });
  const releaseRead = holdAnswer("snapshot/persona");
  store.ingest(chromeSet(1));
  server.detail = detailOf(dinesh, { chrome: "off" });
  select.value = "off";
  select.fire("change");
  await page.settle();
  await releaseRead();

  assert.equal(select.value, "off");
  assert.equal(select.disabled, false);
  editor.close();
});

test("a change that lands while a save is out is read once the save ends, and only once", async () => {
  const { store, select, root, editor } = await followed();
  const releaseSave = holdAnswer("/api/v1/commands");
  select.value = "";
  select.fire("change");
  await page.settle();
  server.detail = detailOf(dinesh, { chrome_everyone: true });
  store.ingest(everyoneSet(1));
  const before = reads();
  await releaseSave();

  assert.equal(labelsOf(root)[0][1], "Default (on)");
  assert.equal(reads(), before + 1);
  editor.close();
});

test("a change that lands during the first read is not lost", async () => {
  page.reset({ "/api/v1/snapshot/persona/": () => ({ status: 200, body: server.detail }) });
  server.detail = detailOf(dinesh);
  const store = new Store();
  store.setPersonas([dinesh]);
  store.setCapabilities(chromeCapable);
  const releaseRead = holdAnswer("snapshot/persona");
  const editor = createPersonaSettings(store, "dinesh", () => {});
  editor.render(dinesh);
  store.subscribe(() => editor.render(dinesh));
  server.detail = detailOf(dinesh, { chrome: "on" });
  store.ingest(chromeSet(1));
  await page.settle();
  await releaseRead();

  assert.equal(part(editor.node as unknown as TestElement, "settings-chrome").value, "on");
  editor.close();
});

test("after a resync an open persona page reads the engine's value again, once", async () => {
  const { store, select, root, editor } = await followed();
  server.detail = detailOf(dinesh, { chrome: "on", chrome_everyone: true });
  const before = reads();
  resync(store);
  await page.settle();

  assert.equal(select.value, "on");
  assert.equal(labelsOf(root)[0][1], "Default (on)");
  assert.equal(reads(), before + 1);
  editor.close();
});

test("a reread keeps a model choice and name the owner has not saved", async () => {
  const { store, select, root, editor } = await followed();
  choose(root, "named");
  part(root, "settings-model-name").value = "claude-opus-5";
  part(root, "settings-model-name").fire("input");
  server.detail = detailOf(dinesh, { chrome: "on" });
  store.ingest(chromeSet(1));
  await page.settle();

  assert.equal(select.value, "on");
  assert.equal(part(root, "settings-tier").value, "named");
  assert.equal(part(root, "settings-model-name").value, "claude-opus-5");
  assert.equal(part(root, "settings-tier-save").disabled, false);
  editor.close();
});

test("a reread still follows a model the owner has not touched", async () => {
  const { store, root, editor } = await followed();
  server.detail = detailOf(dinesh, { model_tier: "deep" });
  store.ingest(chromeSet(1));
  await page.settle();
  assert.equal(part(root, "settings-tier").value, "deep");
  editor.close();
});

const roleCapable = ["persona.set_model", "persona.set_role"];
const saidRole = (role: string, next?: string): Answer => ({ status: 200, body: { accepted: true, result: { ...dinesh, role, ...(next === undefined ? {} : { next_role: next }) } } });
const pickRole = async (root: TestElement, role: string) => {
  part(root, "settings-role").value = role;
  part(root, "settings-role").fire("change");
  await page.settle();
};

test("the role select offers every role but host, sends exactly persona.set_role and shows the new role at once", async () => {
  const { root, editor, store } = open(dinesh, { capabilities: roleCapable });
  await page.settle();
  const role = part(root, "settings-role");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "settings-role")?.textContent, "Role");
  const offered = role.find("option").map((option) => option.getAttribute("value"));
  assert.equal(offered.includes("host"), false);
  assert.equal(offered.length, 10);
  assert.equal(role.value, "builder");
  server.command = () => saidRole("qa");

  await pickRole(root, "qa");

  assert.deepEqual(sent(), [{ type: "persona.set_role", payload: { persona_id: "dinesh", role: "qa" } }]);
  assert.equal(region.textContent, "Dinesh is now QA.");
  assert.equal(role.value, "qa");
  assert.equal(store.personaOf("dinesh")?.role, "qa");
  assert.equal(fake.activeElement, role, "focus stays on the control");
  editor.close();
});

test("a busy persona's new role stays chosen while it waits, and choosing the old one keeps them", async () => {
  const { root, editor, store } = open(dinesh, { capabilities: roleCapable });
  await page.settle();
  server.command = () => saidRole("builder", "qa");

  await pickRole(root, "qa");

  assert.equal(region.textContent, "Dinesh becomes QA when their current work ends.");
  assert.equal(part(root, "settings-role").value, "qa");
  assert.equal(store.personaOf("dinesh")?.next_role, "qa");
  assert.equal(store.personaOf("dinesh")?.role, "builder");

  server.command = () => saidRole("builder");
  await pickRole(root, "builder");

  assert.equal(region.textContent, "Dinesh stays Builder.");
  assert.equal(part(root, "settings-role").value, "builder");
  assert.equal(store.personaOf("dinesh")?.next_role, undefined);
  editor.close();
});

test("a refused role goes back to the one they have and says why", async () => {
  const { root, editor } = open(dinesh, { capabilities: roleCapable });
  await page.settle();
  server.command = () => ({ status: 409, body: { error: { code: "conflict", message: "Dinesh is waiting to go home. Cancel that first." } } });

  await pickRole(root, "qa");

  assert.equal(part(root, "settings-role-problem").textContent, "Dinesh is waiting to go home. Cancel that first.");
  assert.equal(part(root, "settings-role-problem").hidden, false);
  assert.equal(part(root, "settings-role").value, "builder");
  assert.equal(part(root, "settings-role").disabled, false);
  editor.close();
});

test("the host has no role select, and an engine without the command keeps it off", async () => {
  const host = open(erlich, { capabilities: roleCapable });
  await page.settle();
  assert.equal(host.root.byId("settings-role-group")?.parentElement?.hidden, true);
  host.editor.close();

  const old = open(dinesh, { capabilities: ["persona.set_model"] });
  await page.settle();
  assert.equal(part(old.root, "settings-role").disabled, true);
  old.editor.close();
});
