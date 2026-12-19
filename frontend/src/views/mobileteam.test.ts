import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona, Usage } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { engineSettings } from "../testing/settingskit.ts";
import { library } from "../testing/skillskit.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMobileFloor } from "./mobilefloor.ts";
import { createMobileNewPerson } from "./mobilenew.ts";
import { createMobilePerson } from "./mobileperson.ts";

const page = installPage();
const hash = () => (globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash;
type Control = TestElement & { value: string; disabled: boolean };

const usage: Usage = {
  as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, windows: [], personas: [],
  rooms: { opened: 0, decided: 0, to_you: 0, closed: 0, runs: 0, turns: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0 },
};

const everyone = ["persona.add", "persona.hire", "persona.make_host", "persona.dismiss", "persona.rename"];

const storeWith = (capabilities = everyone, people: Persona[] = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder")) => {
  page.reset({});
  (globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash = "";
  const store = new Store();
  store.setCapabilities(capabilities);
  store.setPersonas(people);
  store.load(deskOf([]), null, { board: boardOf([]), usage, goals: [] });
  return store;
};

const node = (view: { node: HTMLElement }) => view.node as unknown as TestElement;
const control = (view: { node: HTMLElement }, id: string) => node(view).byId(id) as Control;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("the Floor offers to add a persona, and the button is off without the right", () => {
  const floor = createMobileFloor(storeWith());
  floor.render();
  control(floor, "mobile-person-new").fire("click");
  assert.equal(hash(), "#/new/person");
  const locked = createMobileFloor(storeWith([]));
  locked.render();
  assert.equal(control(locked, "mobile-person-new").disabled, true);
});

test("the Floor lists people who can be hired, those sent home first, and hires one with a tap", async () => {
  const store = storeWith();
  store.setHirable([{ id: "monica", name: "Monica", role: "ux", dismissed: false }, { id: "jared", name: "Jared", role: "pm", dismissed: true }]);
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: { id: "jared", name: "Jared", role: "pm" } } }) });
  const floor = createMobileFloor(store);
  floor.render();
  const cards = node(floor).find("li").filter((item) => item.getAttribute("data-persona-id") !== null);
  assert.deepEqual(cards.map((item) => item.getAttribute("data-persona-id")), ["jared", "monica"]);
  const hire = node(floor).byId("hire-floor-jared")!;
  hire.fire("click");
  await page.settle();
  assert.deepEqual(sent().map((call) => [call.type, call.payload.persona_id]), [["persona.hire", "jared"]]);
  floor.stop();
});

test("the Floor shows no hiring section when everyone is on the floor", () => {
  const floor = createMobileFloor(storeWith());
  floor.render();
  assert.equal(node(floor).find("div").find((item) => item.className === "hire-list")!.hidden, true);
  floor.stop();
});

test("a new persona asks for a name, an id and a role, adds them and opens their page", async () => {
  const store = storeWith();
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: { id: "celeste", name: "Celeste", role: "builder", custom: true } } }) });
  const view = createMobileNewPerson(store);
  view.render();
  assert.equal(node(view).find("h1")[0]!.textContent, "Add a persona");
  assert.equal(node(view).find("h2").length, 0);

  const name = control(view, "add-name");
  name.value = "Celeste";
  name.fire("input");
  assert.equal(control(view, "add-id").value, "celeste");
  control(view, "add-role").value = "builder";
  node(view).find("form")[0]!.fire("submit");
  await page.settle();

  assert.deepEqual(sent().map((call) => [call.type, call.payload.id, call.payload.name]), [["persona.add", "celeste", "Celeste"]]);
  assert.equal(hash(), "#/person/celeste");
});

test("a persona with no name is refused on the page and nothing is sent", async () => {
  const view = createMobileNewPerson(storeWith());
  view.render();
  node(view).find("form")[0]!.fire("submit");
  await page.settle();
  assert.equal(page.commands().length, 0);
  assert.equal(node(view).find("p").some((item) => item.getAttribute("role") === "alert" && !item.hidden), true);
});

function openPerson(personaId: string, answers: Parameters<typeof page.reset>[0] = {}, capabilities = everyone) {
  const store = storeWith(capabilities);
  page.reset({
    "/api/v1/snapshot/settings": () => ({ status: 200, body: engineSettings }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: personaId, notes: [], log: [] } }),
    "/api/v1/snapshot/skills/global": () => ({ status: 200, body: { skills: [] } }),
    "/api/v1/snapshot/skills": () => ({ status: 200, body: library() }),
    "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: [], next: 0 } }),
    "/api/v1/snapshot/persona/": () => ({ status: 200, body: { id: personaId, name: "Dinesh", role: "builder", custom: false, brief: "Plain words.", model_tier: null, model: { effective: "sonnet", source: "default", setting: "model_builder" }, notes_enabled: true } }),
    ...answers,
  });
  const screen = createMobilePerson(store, personaId);
  screen.render();
  return { screen, store };
}

test("a builder's page offers Make host and Send home, and the host's page offers neither and says why", () => {
  const builder = openPerson("dinesh");
  assert.equal(control(builder.screen, "mobile-make-host").hidden, false);
  assert.equal(control(builder.screen, "mobile-send-home").hidden, false);
  builder.screen.stop();
  const host = openPerson("erlich");
  assert.equal(control(host.screen, "mobile-make-host").hidden, true);
  assert.equal(control(host.screen, "mobile-send-home").hidden, true);
  assert.match(node(host.screen).textContent, /Erlich is the host and stays on the floor/);
  host.screen.stop();
});

test("Make host swaps the two and says so", async () => {
  const { screen, store } = openPerson("dinesh", {
    "/api/v1/commands": () => ({ status: 200, body: { result: { new_host: { id: "dinesh", name: "Dinesh", role: "host" }, old_host: { id: "erlich", name: "Erlich", role: "builder" } } } }),
  });
  control(screen, "mobile-make-host").fire("click");
  await page.settle();
  assert.deepEqual(sent().map((call) => [call.type, call.payload.persona_id]), [["persona.make_host", "dinesh"]]);
  assert.equal(store.personaOf("dinesh")?.role, "host");
  screen.stop();
});

test("Send home dismisses them and goes back to the Floor", async () => {
  const { screen } = openPerson("dinesh", { "/api/v1/commands": () => ({ status: 200, body: { result: { id: "dinesh", name: "Dinesh", role: "builder" } } }) });
  control(screen, "mobile-send-home").fire("click");
  await page.settle();
  assert.deepEqual(sent().map((call) => [call.type, call.payload.persona_id]), [["persona.dismiss", "dinesh"]]);
  assert.equal(hash(), "#/floor");
  screen.stop();
});

test("a refused Send home shows the reason under the buttons and stays on the page", async () => {
  const { screen } = openPerson("dinesh", { "/api/v1/commands": () => ({ status: 409, body: { error: { code: "conflict", message: "Dinesh is running a task." } } }) });
  control(screen, "mobile-send-home").fire("click");
  await page.settle();
  const problem = control(screen, "mobile-team-problem");
  assert.equal(problem.hidden, false);
  assert.match(problem.textContent, /running a task/);
  assert.equal(hash(), "");
  screen.stop();
});
