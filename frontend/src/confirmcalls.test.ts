import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

import { ApiError, approveTask, allowPairing, authorizePhone, decideApproval, decideConfirmation, fetchConfirmations, messageOf, moveTask, setAutoApproval, shipGoal } from "./api.ts";
import { confirmationWire, parked } from "./testing/confirmkit.ts";
import { installPage } from "./testing/pageenv.ts";

const page = installPage();

const golden = readFileSync(new URL("../../domain/testdata/guarded.txt", import.meta.url), "utf8")
  .split("\n")
  .filter((line) => line.trim() !== "")
  .map((line) => line.split("\t")[0]);

const key = "request-key-1";
const calls: Record<string, () => Promise<unknown>> = {
  "approval.decide": () => decideApproval({ approval_id: "a", decision: "allow", note: "" }, key),
  "goal.ship": () => shipGoal("g"),
  "phone.authorize_key": () => authorizePhone({ port: 52000, command: "/Users/alex/.scv/bin/phone-gate" }, "ecdsa-sha2-nistp256 AAAA"),
  "phone.pair_allow": () => allowPairing({ port: 52000, command: "/Users/alex/.scv/bin/phone-gate" }, { session: "s1", code: "482913" }),
  "project.set_auto_approval": () => setAutoApproval("j", { on: true, max_items: 4, max_size: "M", kinds: ["code", "document"], hold_seconds: 30 }, key),
  "task.approve": () => approveTask("t"),
};

test("the table of calls covers exactly the engine's guarded commands, so a new guarded command fails here until it has a wrapper that can return a confirmation", () => {
  assert.deepEqual(Object.keys(calls).sort(), [...golden].sort());
  assert.equal(golden.length, 6);
});

for (const command of golden) {
  test(`${command}: a 202 comes back as the engine's confirmation, with one send and no polling`, async () => {
    page.reset({ "/api/v1/commands": parked({ command, text: "The engine's sentence.\nthe request" }) });
    const sent = (await calls[command]()) as { kind: string; confirmation: { id: string; command: string; text: string; state: string } };
    assert.equal(sent.kind, "confirm");
    assert.deepEqual({ id: sent.confirmation.id, command: sent.confirmation.command, text: sent.confirmation.text, state: sent.confirmation.state }, { id: "c1", command, text: "The engine's sentence.\nthe request", state: "open" });
    assert.equal(page.commands().length, 1);
    assert.equal(JSON.parse(page.commands()[0].body).type, command);
    assert.deepEqual(page.calls.filter((call) => call.path !== "/api/v1/commands"), []);
  });

  test(`${command}: an answer with a result is done`, async () => {
    page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { marker: command } } }) });
    assert.deepEqual(await calls[command](), { kind: "done", result: { marker: command } });
  });
}

test("a 202 whose body cannot be read is a failure with a plain sentence, never a success", async () => {
  for (const body of [{ accepted: false, code: "confirmation_required" }, { accepted: false, code: "challenge_required", confirmation: confirmationWire() }, null]) {
    page.reset({ "/api/v1/commands": () => ({ status: 202, body }) });
    await assert.rejects(shipGoal("g"), (error) => error instanceof ApiError && /cannot read/.test(error.message) && messageOf(error) === error.message);
  }
});

test("a command that is not guarded keeps answering with its result, and a surprise 202 for it is a failure, not a hang", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { id: "x" } } }) });
  assert.deepEqual(await moveTask("ready", "t"), { id: "x" });
  assert.equal(page.commands().length, 1);
  page.reset({ "/api/v1/commands": parked() });
  await assert.rejects(moveTask("ready", "t"), (error) => error instanceof ApiError && /does not show/.test(error.message));
});

test("deciding sends confirmation.decide with its own key and returns what the engine answered", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { goal: {}, note: "" } } }) });
  assert.deepEqual(await decideConfirmation("c1", "allow", "decide-key"), { goal: {}, note: "" });
  assert.deepEqual(page.commands().map((call) => ({ body: JSON.parse(call.body), key: call.key })), [{ body: { type: "confirmation.decide", payload: { confirmation_id: "c1", decision: "allow" } }, key: "decide-key" }]);
});

test("a refused allow keeps the engine's sentence", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 409, body: { error: { code: "conflict", message: "The goal moved on. Nothing was pushed." } } }) });
  await assert.rejects(decideConfirmation("c1", "allow"), (error) => error instanceof ApiError && error.status === 409 && error.message === "The goal moved on. Nothing was pushed.");
});

test("the snapshot of confirmations is read into open and recent", async () => {
  page.reset({ "/api/v1/snapshot/confirmations": () => ({ status: 200, body: { as_of_seq: 4, open: [confirmationWire()], recent: [confirmationWire({ id: "c0", state: "denied" })] } }) });
  const list = await fetchConfirmations();
  assert.equal(list?.asOfSeq, 4);
  assert.deepEqual(list?.open.map((c) => c.id), ["c1"]);
  assert.deepEqual(list?.recent.map((c) => c.state), ["denied"]);
});

const sources = (dir: URL): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => (entry.isDirectory() ? sources(new URL(`${entry.name}/`, dir)) : entry.name.endsWith(".ts") && !entry.name.endsWith(".test.ts") ? [new URL(entry.name, dir).pathname] : []));

test("no module but the command client sends a command, so no call site can skip the confirmation", () => {
  const offenders = sources(new URL("./", import.meta.url)).filter((path) => !path.endsWith("/src/api.ts") && !path.includes("/testing/") && readFileSync(path, "utf8").includes("/api/v1/commands"));
  assert.deepEqual(offenders, []);
});

test("every guarded command is sent by a guarded wrapper in the command client, which reads a 202 in one place", () => {
  const client = readFileSync(new URL("./api.ts", import.meta.url), "utf8");
  const lines = client.split("\n");
  for (const command of golden) assert.ok(lines.some((line) => line.includes(`"${command}"`) && /guarded[<(]/.test(line)), `${command} has no guarded wrapper in api.ts`);
  assert.equal(client.split("response.status === 202").length - 1, 1, "one place reads a 202");
  assert.equal(client.split('"/api/v1/commands"').length - 1, 1, "one place posts a command");
});
