import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { HostSwap, Persona } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { team } from "../testing/floorkit.ts";
import { createMakeHost } from "./makehost.ts";

const page = installPage();
const { region } = page;
const roster = [...team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8")), { id: "celeste", name: "Celeste", role: "pm", custom: true } satisfies Persona];
const celeste = roster.at(-1)!;
const swapped: HostSwap = { new_host: { ...celeste, role: "host" }, old_host: { id: "erlich", name: "Erlich", role: "pm", custom: false } };

function open(answer: () => { status: number; body: unknown } = () => ({ status: 200, body: { accepted: true, result: swapped } }), people: Persona[] = roster) {
  page.reset({ "/api/v1/commands": answer });
  const store = new Store();
  store.setPersonas(people);
  const seen = { swapped: [] as HostSwap[], ended: 0 };
  const makeHost = createMakeHost(store, { swapped: (swap) => void seen.swapped.push(swap), ended: () => void seen.ended++ });
  return { makeHost, seen };
}

const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });

test("one call sends the persona with the old host's role set to the incoming persona's own, hands the swap to the page and says who is host now", async () => {
  const { makeHost, seen } = open();

  const failure = await makeHost(celeste);
  await page.settle();

  assert.equal(failure, "");
  assert.deepEqual(sent(), [{ type: "persona.make_host", payload: { persona_id: "celeste", old_host_role: "pm" } }]);
  assert.deepEqual(seen.swapped, [swapped]);
  assert.equal(region.textContent, "Celeste is now the host. Erlich is now PM.");
});

test("the old host's role starts as the incoming persona's own role, so Make host on the old host undoes the swap", async () => {
  for (const [id, role] of [["richard", "architect"], ["gilfoyle", "reviewer"]] as const) {
    const { makeHost } = open();
    await makeHost(roster.find((persona) => persona.id === id)!);
    await page.settle();
    assert.equal(sent()[0].payload.old_host_role, role);
  }
});

test("the engine's refusal comes back as its own sentence, once in the live region, and no swap is reported", async () => {
  const sentence = "Erlich is busy with a goal. Try again when it is approved or cancelled.";
  const { makeHost, seen } = open(() => ({ status: 409, body: { error: { code: "conflict", message: sentence } } }));

  const failure = await makeHost(celeste);
  await page.settle();

  assert.equal(failure, sentence);
  assert.equal(region.textContent, sentence);
  assert.deepEqual(seen.swapped, []);
});

test("a retry after a refusal sends a fresh command", async () => {
  let answer: ReturnType<Parameters<typeof open>[0]> = { status: 409, body: { error: { code: "conflict", message: "Erlich is busy." } } };
  const { makeHost } = open(() => answer);
  await makeHost(celeste);
  answer = { status: 200, body: { accepted: true, result: swapped } };
  await makeHost(celeste);
  await page.settle();

  assert.equal(sent().length, 2);
});

test("a session that ended is handed to the page and shows no sentence", async () => {
  const { makeHost, seen } = open(() => ({ status: 401, body: { error: { code: "unauthenticated", message: "Your session ended." } } }));

  const failure = await makeHost(celeste);

  assert.equal(failure, "");
  assert.equal(seen.ended, 1);
  assert.deepEqual(seen.swapped, []);
});

test("with no host in the roster nothing is sent and the sentence says so", async () => {
  const { makeHost } = open(undefined, roster.filter((persona) => persona.role !== "host"));

  const failure = await makeHost(celeste);

  assert.equal(failure, "The office has no host to replace.");
  assert.deepEqual(sent(), []);
});
