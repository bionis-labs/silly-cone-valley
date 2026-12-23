import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import type { AnyEvent, EventData, EventType } from "../events.ts";
import { Store } from "../store.ts";
import { goingHomeText, pendingNote, pendingOf, swapWaitingText } from "../teammodel.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMakeHost } from "./makehost.ts";
import { createPendingLine, createPendingList } from "./pending.ts";
import { createSendHome } from "./sendhome.ts";

const page = installPage();
const { fake, region } = page;
const erlich: Persona = { id: "erlich", name: "Erlich", role: "host" };
const dinesh: Persona = { id: "dinesh", name: "Dinesh", role: "builder" };
const celeste: Persona = { id: "celeste", name: "Celeste", role: "pm", custom: true };
const roster = [erlich, dinesh, celeste];

let seq = 0;
const event = <T extends EventType>(type: T, data: EventData<T>): AnyEvent => ({ seq: ++seq, type, v: 1, at: "2026-12-07T09:00:00Z", data }) as AnyEvent;

const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });

function storeWith(people: Persona[] = roster) {
  const store = new Store();
  store.setPersonas(people);
  const said: string[] = [];
  store.say = (text) => void said.push(text);
  return { store, said };
}

test("the queued answers name who the swap waits for and say both changes happen by themselves", () => {
  assert.equal(swapWaitingText(["Erlich"]), "The swap is waiting for Erlich to finish and happens by itself.");
  assert.equal(swapWaitingText(["Erlich", "Celeste"]), "The swap is waiting for Erlich and Celeste to finish and happens by itself.");
  assert.equal(goingHomeText("Dinesh"), "Dinesh goes home when their current work ends. It happens by itself.");
});

test("the pending line names the change, and its Cancel button's name starts with the word it shows", () => {
  const swap = pendingOf({ ...celeste, host_swap: { old_host_role: "pm" } }, roster);
  const home = pendingOf({ ...dinesh, going_home: true }, roster);

  assert.deepEqual(swap, { text: "Celeste takes over as host from Erlich once both are free.", cancel: "Cancel making Celeste the host", cancelled: "Celeste will not become the host." });
  assert.deepEqual(home, { text: "Dinesh goes home when their current work ends.", cancel: "Cancel sending Dinesh home", cancelled: "Dinesh stays on the floor." });
  assert.deepEqual(pendingOf({ ...dinesh, next_role: "qa" }, roster), { text: "Dinesh becomes QA when their current work ends.", cancel: "Cancel making Dinesh QA", cancelled: "Dinesh stays Builder." });
  assert.equal(pendingOf(dinesh, roster), null);
  assert.equal(pendingOf({ ...celeste, host_swap: { old_host_role: "pm" } }, [dinesh])?.text, "Celeste becomes the host once the host is free.");
});

test("a swap held by the host's goal suggestions says what the owner has to do first", () => {
  const swap = pendingOf({ ...celeste, host_swap: { old_host_role: "pm" } }, [{ ...erlich, suggestions: [{ id: "s1", brief: "Add a logo", at: null }] }, dinesh]);

  assert.equal(swap?.text, "Celeste takes over as host from Erlich once both are free. First accept or dismiss Erlich's goal suggestions.");
});

test("the engine applying or refusing a change that waited is said once, and nothing else is", () => {
  const waiting = [erlich, { ...dinesh, going_home: true }, { ...celeste, host_swap: { old_host_role: "pm" } }];

  assert.equal(pendingNote(event("persona.role_changed", { persona_id: "erlich", from: "host", to: "pm" }), waiting), "Celeste is now the host. Erlich is now PM.");
  assert.equal(pendingNote(event("persona.role_changed", { persona_id: "erlich", from: "host", to: "pm" }), roster), null, "a swap that never waited is said by the button");
  assert.equal(pendingNote(event("persona.role_changed", { persona_id: "celeste", from: "pm", to: "host" }), waiting), null);
  assert.equal(pendingNote(event("persona.dismissed", { persona_id: "dinesh" }), waiting), "Dinesh was sent home. Their history, notes and memory are kept.");
  assert.equal(pendingNote(event("persona.dismissed", { persona_id: "dinesh" }), roster), null);
  assert.equal(pendingNote(event("persona.host_swap_dropped", { persona_id: "celeste", reason: "refused", note: "Celeste is the only pm. Pick pm for Erlich, or add another pm first." }), waiting), "Celeste did not become the host. Celeste is the only pm. Pick pm for Erlich, or add another pm first.");
  for (const reason of ["cancelled", "replaced", "sent_home"]) assert.equal(pendingNote(event("persona.host_swap_dropped", { persona_id: "celeste", reason, note: "" }), waiting), null, reason);
});

test("the store keeps what waits from the events, clears a swap the moment it applies and says it once", () => {
  const { store, said } = storeWith();

  store.ingest(event("persona.send_home_pending", { persona_id: "dinesh" }));
  store.ingest(event("persona.host_swap_pending", { persona_id: "celeste", old_host_role: "pm" }));
  assert.equal(store.personaOf("dinesh")?.going_home, true);
  assert.deepEqual(store.personaOf("celeste")?.host_swap, { old_host_role: "pm" });

  store.ingest(event("persona.send_home_dropped", { persona_id: "dinesh", reason: "cancelled" }));
  store.ingest(event("persona.role_changed", { persona_id: "erlich", from: "host", to: "pm" }));
  store.ingest(event("persona.role_changed", { persona_id: "celeste", from: "pm", to: "host" }));

  assert.equal("going_home" in store.personaOf("dinesh")!, false);
  assert.equal("host_swap" in store.personaOf("celeste")!, false);
  assert.equal(store.personaOf("celeste")?.role, "host");
  assert.deepEqual(said, ["Celeste is now the host. Erlich is now PM."]);
});

test("the store keeps a role that waits, drops it when cancelled and says it once when it happens", () => {
  const { store, said } = storeWith();

  store.ingest(event("persona.role_pending", { persona_id: "dinesh", role: "qa" }));
  assert.equal(store.personaOf("dinesh")?.next_role, "qa");
  assert.equal(store.personaOf("dinesh")?.role, "builder");
  store.ingest(event("persona.role_dropped", { persona_id: "dinesh", reason: "cancelled" }));
  assert.equal("next_role" in store.personaOf("dinesh")!, false);
  assert.deepEqual(said, []);

  store.ingest(event("persona.role_pending", { persona_id: "dinesh", role: "ux" }));
  store.ingest(event("persona.role_changed", { persona_id: "dinesh", from: "builder", to: "ux" }));
  store.ingest(event("persona.role_changed", { persona_id: "celeste", from: "pm", to: "qa" }));

  assert.equal(store.personaOf("dinesh")?.role, "ux");
  assert.equal("next_role" in store.personaOf("dinesh")!, false);
  assert.deepEqual(said, ["Dinesh is now UX."], "a change that never waited is said by the page that asked for it");
});

test("someone who waited to go home leaves the store when the engine sends them home, and that is said once", () => {
  const { store, said } = storeWith([erlich, { ...dinesh, going_home: true }]);

  store.ingest(event("persona.dismissed", { persona_id: "dinesh" }));
  store.ingest(event("persona.dismissed", { persona_id: "dinesh" }));

  assert.equal(store.personaOf("dinesh"), undefined);
  assert.deepEqual(said, ["Dinesh was sent home. Their history, notes and memory are kept."]);
});

function lineFor(person: Persona, answer: () => { status: number; body: unknown }) {
  page.reset({ "/api/v1/commands": answer });
  const { store } = storeWith([erlich, person]);
  const restored = { count: 0 };
  const line = createPendingLine(store, person.id, () => void restored.count++);
  const element = line.element as unknown as TestElement;
  new TestElement("div", fake).append(element);
  store.subscribe(() => line.show(store.personaOf(person.id), store.roster));
  line.show(store.personaOf(person.id), store.roster);
  return { store, element, restored };
}

test("Cancel sends persona.cancel_pending and says the person stays; the engine's event hides the line and hands focus back", async () => {
  const { store, element, restored } = lineFor({ ...dinesh, going_home: true }, () => ({ status: 200, body: { accepted: true, result: dinesh } }));

  assert.equal(element.hidden, false);
  assert.equal(element.find("span")[0].textContent, "Dinesh goes home when their current work ends.");
  const cancel = element.byId("pending-cancel-dinesh")!;
  assert.equal(cancel.textContent, "Cancel");
  assert.equal(cancel.getAttribute("aria-label"), "Cancel sending Dinesh home");

  cancel.focus();
  cancel.fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.cancel_pending", payload: { persona_id: "dinesh" } }]);
  assert.equal(region.textContent, "Dinesh stays on the floor.");
  assert.equal(store.personaOf("dinesh")?.going_home, true, "the answer does not write the store");
  assert.equal(restored.count, 0);

  store.ingest(event("persona.send_home_dropped", { persona_id: "dinesh", reason: "cancelled" }));

  assert.equal(element.hidden, true);
  assert.equal(restored.count, 1);
});

test("a line the engine's event hides while focus is elsewhere leaves focus alone", () => {
  const { store, element, restored } = lineFor({ ...dinesh, going_home: true }, () => ({ status: 200, body: {} }));

  store.ingest(event("persona.send_home_dropped", { persona_id: "dinesh", reason: "hired" }));

  assert.equal(element.hidden, true);
  assert.equal(restored.count, 0);
});

test("a refused Cancel keeps the line and shows the engine's sentence beside the button", async () => {
  const sentence = "The engine could not read the roster. Try again.";
  const { element, restored } = lineFor({ ...celeste, host_swap: { old_host_role: "pm" } }, () => ({ status: 409, body: { error: { code: "conflict", message: sentence } } }));

  element.byId("pending-cancel-celeste")!.fire("click");
  await page.settle();

  const problem = element.byId("pending-problem-celeste")!;
  assert.equal(problem.hidden, false);
  assert.equal(problem.textContent, sentence);
  assert.equal(element.hidden, false);
  assert.equal(restored.count, 0);
});

test("the Floor's list has one line per person something waits for and drops a line once nothing waits", () => {
  page.reset({});
  const { store } = storeWith([erlich, { ...dinesh, going_home: true }, { ...celeste, host_swap: { old_host_role: "pm" } }]);
  const list = createPendingList(store, () => {});
  const element = list.element as unknown as TestElement;

  list.render();
  assert.equal(element.hidden, false);
  assert.deepEqual(element.find("span").map((span) => span.textContent), ["Dinesh goes home when their current work ends.", "Celeste takes over as host from Erlich once both are free."]);

  store.ingest(event("persona.send_home_dropped", { persona_id: "dinesh", reason: "hired" }));
  store.ingest(event("persona.host_swap_dropped", { persona_id: "celeste", reason: "cancelled", note: "" }));
  list.render();
  assert.equal(element.hidden, true);
  assert.equal(element.find("span").length, 0);
});

test("the Floor's list hands focus back when the line holding it goes", () => {
  page.reset({});
  const { store } = storeWith([erlich, { ...dinesh, going_home: true }]);
  const restored = { count: 0 };
  const list = createPendingList(store, () => void restored.count++);
  const element = list.element as unknown as TestElement;
  new TestElement("div", fake).append(element);
  list.render();
  element.byId("pending-cancel-floor-dinesh")!.focus();

  store.ingest(event("persona.send_home_dropped", { persona_id: "dinesh", reason: "cancelled" }));
  list.render();

  assert.equal(restored.count, 1);
});

test("Make host that has to wait says who the swap waits for, reports no swap and leaves the marker to the engine's event", async () => {
  const waiting = { ...celeste, host_swap: { old_host_role: "pm" } };
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { new_host: waiting, old_host: erlich, waiting_for: ["Erlich"] } } }) });
  const { store } = storeWith();
  const swapped: unknown[] = [];
  const makeHost = createMakeHost(store, { swapped: (swap) => void swapped.push(swap), ended: () => {} });

  const failure = await makeHost(celeste);
  await page.settle();

  assert.equal(failure, "");
  assert.deepEqual(swapped, []);
  assert.equal(store.personaOf("celeste")?.host_swap, undefined);
  assert.equal(region.textContent, "The swap is waiting for Erlich to finish and happens by itself.");
});

test("Send home that has to wait keeps the person on the floor, says it happens by itself and leaves the marker to the engine's event", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { ...dinesh, going_home: true } } }) });
  const { store } = storeWith();
  const gone: Persona[] = [];
  const sendHome = createSendHome(store, { sent: (persona) => void gone.push(persona), ended: () => {} });

  const failure = await sendHome(dinesh);
  await page.settle();

  assert.equal(failure, "");
  assert.deepEqual(gone, []);
  assert.equal(store.personaOf("dinesh")?.going_home, undefined);
  assert.equal(region.textContent, "Dinesh goes home when their current work ends. It happens by itself.");
});

test("a send-home that waited and applies at once on a second click is said once, by whoever saw it first", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: dinesh } }) });
  const { store, said } = storeWith([erlich, { ...dinesh, going_home: true }]);
  store.say = (text) => {
    said.push(text);
    region.textContent = text;
  };
  const sendHome = createSendHome(store, { sent: (persona) => store.dismissed(persona.id), ended: () => {} });

  const pending = sendHome(dinesh);
  store.ingest(event("persona.dismissed", { persona_id: "dinesh" }));
  region.textContent = "";
  await pending;
  await page.settle();

  assert.deepEqual(said, ["Dinesh was sent home. Their history, notes and memory are kept."]);
  assert.equal(region.textContent, "", "the button does not say it again");
});
