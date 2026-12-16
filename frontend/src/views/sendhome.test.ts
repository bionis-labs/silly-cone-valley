import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { createSendHome } from "./sendhome.ts";

const page = installPage();
const { fake, region } = page;
const dinesh: Persona = { id: "dinesh", name: "Dinesh", role: "builder" };

type Answer = () => { status: number; body: unknown };

const accepted: Answer = () => ({ status: 200, body: { accepted: true, result: dinesh } });

function open(answer: Answer = accepted) {
  page.reset({ "/api/v1/commands": answer });
  const seen = { sent: [] as Persona[], ended: 0 };
  const store = new Store();
  store.setPersonas([dinesh]);
  const sendHome = createSendHome(store, { sent: (persona) => void seen.sent.push(persona), ended: () => void seen.ended++ });
  return { sendHome, seen };
}

const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });

test("sending someone home is one call to persona.dismiss, handed to the page, and the live region says they were sent home and what is kept", async () => {
  const { sendHome, seen } = open();

  const failure = await sendHome(dinesh);
  await page.settle();

  assert.equal(failure, "");
  assert.deepEqual(sent(), [{ type: "persona.dismiss", payload: { persona_id: "dinesh" } }]);
  assert.deepEqual(seen.sent, [dinesh]);
  assert.equal(region.textContent, "Dinesh was sent home. Their history, notes and memory are kept.");
});

test("each refusal the engine can give for a person who is busy comes through as it was written, once, in the live region", async () => {
  for (const sentence of ["Dinesh has a live run. Stop it first.", "Dinesh is in a war room. Try again when it ends.", "Dinesh has a queued message.", "Erlich is the host. Make another persona host first."]) {
    const { sendHome, seen } = open(() => ({ status: 409, body: { error: { code: "conflict", message: sentence } } }));

    const failure = await sendHome(dinesh);
    await page.settle();

    assert.equal(failure, sentence);
    assert.equal(region.textContent, sentence);
    assert.deepEqual(seen.sent, []);
  }
});

test("trying again after a refusal sends a fresh command", async () => {
  let answer: ReturnType<Answer> = { status: 409, body: { error: { code: "conflict", message: "Dinesh has a live run." } } };
  const { sendHome, seen } = open(() => answer);
  await sendHome(dinesh);

  answer = { status: 200, body: { accepted: true, result: dinesh } };
  await sendHome(dinesh);

  assert.equal(sent().length, 2);
  assert.notEqual(page.commands()[0].key, page.commands()[1].key, "a refused try does not poison the next one");
  assert.equal(seen.sent.length, 1);
});

test("an ended session is handed to the page with no sentence of its own", async () => {
  const { sendHome, seen } = open(() => ({ status: 401, body: { error: { code: "unauthenticated", message: "Your session ended." } } }));

  const failure = await sendHome(dinesh);

  assert.equal(failure, "");
  assert.equal(seen.ended, 1);
});
