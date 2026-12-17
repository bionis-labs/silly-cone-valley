import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Hirable, Persona } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { engineSettings } from "../testing/settingskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountProfile } from "./profile.ts";

const page = installPage();
const { fake, region } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

function open(personaId: string, options: { people?: Persona[]; hirable?: Hirable[]; capabilities?: string[]; withSendHome?: boolean } = {}) {
  page.reset({
    "/api/v1/snapshot/settings": () => ({ status: 200, body: engineSettings }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: personaId, notes: [], log: [] } }),
    "/api/v1/snapshot/usage": () => ({ status: 500, body: { error: { code: "internal", message: "no" } } }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { id: personaId, name: "Dinesh", role: "builder" } } }),
  });
  const store = new Store();
  store.setPersonas(options.people ?? roster);
  store.setHirable(options.hirable ?? []);
  store.setCapabilities(options.capabilities ?? ["persona.rename", "persona.dismiss", "persona.hire"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: null as never, goals: [] });
  const host = new TestElement("section", fake);
  const asked: { persona: Persona }[] = [];
  const answers: { text: string } = { text: "" };
  const stop = mountProfile(host as unknown as HTMLElement, store, personaId, {
    rename: async (id, name) => ({ id, name, role: "" }),
    onError: () => {},
    ...(options.withSendHome === false ? {} : { sendHome: async (persona: Persona) => (asked.push({ persona }), answers.text === "" && store.dismissed(persona.id), answers.text) }),
  });
  return { host, store, stop, asked, answers };
}

const awayNote = (host: TestElement) => host.byId("away-hire")!.parent!.parent!;
const sendHome = (host: TestElement) => host.byId("profile-send-home") as (TestElement & { disabled: boolean }) | null;

test("the profile of anyone but the host has a Send home button that names the person and hands the page's hook the persona at once", async () => {
  const { host, asked, stop } = open("dinesh");
  await page.settle();

  const button = sendHome(host)!;
  assert.equal(button.hidden, false);
  assert.equal(button.textContent, "Send home");
  assert.equal(button.getAttribute("aria-label"), null, "its own text is its name");
  button.fire("click");
  assert.equal(asked.length, 1);
  assert.equal(asked[0].persona.id, "dinesh");
  stop();
});

test("a refusal shows beside the button as the engine wrote it and the person stays", async () => {
  const { host, answers, stop } = open("dinesh");
  await page.settle();
  answers.text = "Dinesh has a live run. Stop it first.";

  sendHome(host)!.fire("click");
  await page.settle();

  const problem = host.byId("profile-send-home-problem")!;
  assert.equal(problem.hidden, false);
  assert.equal(problem.textContent, "Dinesh has a live run. Stop it first.");
  assert.equal(sendHome(host)!.getAttribute("aria-describedby"), "profile-send-home-problem");
  assert.equal(sendHome(host)!.hidden, false);
  stop();
});

test("after the person is sent home the page offers Hire in the same place and focus lands on it", async () => {
  const { host, stop } = open("dinesh");
  await page.settle();

  sendHome(host)!.fire("click");
  await page.settle();

  const hire = host.byId("away-hire")!;
  assert.equal(hire.hidden, false);
  assert.equal(hire.textContent, "Hire Dinesh");
  assert.equal(fake.activeElement, hire);
  stop();
});

test("the host's profile has no Send home button and says why in words", async () => {
  const { host, stop } = open("erlich");
  await page.settle();

  assert.equal(sendHome(host)!.hidden, true);
  const note = host.byId("profile-host-note")!;
  assert.equal(note.hidden, false);
  assert.equal(note.textContent, "Erlich is the host and stays on the floor. Make another persona host first to send Erlich home.");
  stop();
});

test("the button is hidden when the engine does not offer it, and a page with no hook has none", async () => {
  const off = open("dinesh", { capabilities: ["persona.rename"] });
  await page.settle();
  assert.equal(sendHome(off.host)!.hidden, true);
  off.stop();

  const without = open("dinesh", { withSendHome: false });
  await page.settle();
  assert.equal(sendHome(without.host)!.hidden, true);
  without.stop();
});

test("when the host changes, the note and the button swap places on the same page", async () => {
  const { host, store, stop } = open("dinesh");
  await page.settle();
  assert.equal(sendHome(host)!.hidden, false);

  store.upsertPersona({ id: "dinesh", name: "Dinesh", role: "host" });

  assert.equal(sendHome(host)!.hidden, true);
  assert.equal(host.byId("profile-host-note")!.hidden, false);
  stop();
});

const gone: Hirable[] = [{ id: "dinesh", name: "Dinesh", role: "builder", dismissed: true }];
const withoutDinesh = roster.filter((person) => person.id !== "dinesh");

test("the profile of someone sent home shows their name, says they were sent home and offers Hire, and not a missing-persona page", async () => {
  const { host, stop } = open("dinesh", { people: withoutDinesh, hirable: gone });
  await page.settle();

  assert.equal(host.find("h1")[0].textContent, "Dinesh");
  const note = awayNote(host);
  assert.equal(note.hidden, false);
  assert.ok(note.textContent.includes("Dinesh was sent home. Their history and memory are kept. Hire them to bring them back."));
  assert.equal(host.byId("away-hire")!.textContent, "Hire Dinesh");
  assert.equal(host.find("div").find((node) => node.className.includes("empty-state"))!.hidden, true, "the missing-persona page stays hidden");
  assert.equal((host.find("div").find((node) => node.className === "settings-layout profile-layout") as TestElement).hidden, true);
  stop();
});

test("a person who never existed still gets the missing page", async () => {
  const { host, stop } = open("nobody", { hirable: gone });
  await page.settle();

  assert.equal(host.find("h1")[0].textContent, "Persona not found");
  assert.equal(awayNote(host).hidden, true);
  stop();
});

test("Hire from the note puts focus on the page heading, since the button goes with the note", async () => {
  const { host, stop } = open("dinesh", { people: withoutDinesh, hirable: gone });
  await page.settle();
  awayNote(host).querySelector("button")?.focus();

  host.byId("away-hire")!.fire("click");
  await page.settle();

  assert.equal(fake.activeElement, host.find("h1")[0]);
  stop();
});

test("Hire on the page brings the person back, announces it and shows their profile again", async () => {
  const { host, store, stop } = open("dinesh", { people: withoutDinesh, hirable: gone });
  await page.settle();

  host.byId("away-hire")!.fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "persona.hire", payload: { persona_id: "dinesh" } }]);
  assert.equal(region.textContent, "Dinesh is back on the floor.");
  assert.equal(store.personaOf("dinesh")?.name, "Dinesh");
  assert.equal(awayNote(host).hidden, true);
  assert.equal((host.find("div").find((node) => node.className === "profile-sections") as TestElement).hidden, false);
  stop();
});

test("a refused Hire says the engine's sentence beside the button", async () => {
  const { host, stop } = open("dinesh", { people: withoutDinesh, hirable: gone });
  page.answers["/api/v1/commands"] = () => ({ status: 409, body: { error: { code: "conflict", message: "The office has no free desk." } } });
  await page.settle();

  host.byId("away-hire")!.fire("click");
  await page.settle();

  assert.equal(host.byId("away-problem")!.textContent, "The office has no free desk.");
  assert.equal(host.byId("away-problem")!.hidden, false);
  assert.equal(host.byId("away-hire")!.getAttribute("aria-disabled"), null);
  stop();
});
