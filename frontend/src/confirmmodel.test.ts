import assert from "node:assert/strict";
import { test } from "node:test";

import { grouped, orderConfirmations, parseConfirmation, parseConfirmationList, parseRequired, rtlRuns, settledLine, sizeLabel, splitText, standalone, type Confirmation } from "./confirmmodel.ts";
import { confirmationWire } from "./testing/confirmkit.ts";
import { cpuMillis } from "./testing/cpu.ts";

const confirmation = (extra: Partial<Confirmation> = {}): Confirmation => ({ ...(parseConfirmation(confirmationWire()) as Confirmation), ...extra });

test("the text splits at the first raw line break: the engine's sentence, then the request", () => {
  assert.deepEqual(splitText("Push the goal."), { sentence: "Push the goal.", request: null });
  assert.deepEqual(splitText("Push the goal.\nline one\nline two"), { sentence: "Push the goal.", request: "line one\nline two" });
  assert.deepEqual(splitText("Push.\n"), { sentence: "Push.", request: "" });
});

test("the size is counted in code points and lines, with a no-break space between thousands", () => {
  assert.equal(sizeLabel("a\nb\nc"), "5 characters, 3 lines");
  assert.equal(sizeLabel("x"), "1 character, 1 line");
  assert.equal(sizeLabel("😀😀"), "2 characters, 1 line");
  const big = sizeLabel(`${"y".repeat(4211)}\n`);
  assert.equal(big, "4 212 characters, 2 lines");
  assert.equal(grouped(1234567), "1 234 567");
  assert.equal(grouped(999), "999");
});

test("each run of right-to-left characters is its own piece, and the text around it is not", () => {
  assert.deepEqual(rtlRuns("push שלום עולם now"), [
    { text: "push ", rtl: false },
    { text: "שלום עולם", rtl: true },
    { text: " now", rtl: false },
  ]);
  assert.deepEqual(rtlRuns("مرحبا"), [{ text: "مرحبا", rtl: true }]);
  assert.deepEqual(rtlRuns("a שלום b مرحبا c"), [
    { text: "a ", rtl: false },
    { text: "שלום", rtl: true },
    { text: " b ", rtl: false },
    { text: "مرحبا", rtl: true },
    { text: " c", rtl: false },
  ]);
  assert.deepEqual(rtlRuns("plain ascii"), [{ text: "plain ascii", rtl: false }]);
  assert.deepEqual(rtlRuns(""), []);
});

test("hostile marks the engine spelled out stay literal text", () => {
  const hostile = "rm <U+202E>gpj.exe <U+2066>x";
  assert.deepEqual(rtlRuns(hostile), [{ text: hostile, rtl: false }]);
  assert.equal(splitText(`Do it.\n${hostile}`).request, hostile);
});

test("a long run of right-to-left text with spaces is read in linear time", () => {
  const { value: runs, ms } = cpuMillis(() => rtlRuns(`${"ש ".repeat(50000)}x`));
  assert.ok(ms < 500);
  assert.equal(runs.filter((run) => run.rtl).length, 1);
});

test("a confirmation is read from the engine's object, and a malformed one is refused", () => {
  const parsed = parseConfirmation(confirmationWire({ persona_id: "dinesh", approval_id: "a1", state: "allowed", outcome: "ok" }));
  assert.deepEqual(parsed, { id: "c1", command: "goal.ship", text: "Push the goal.", personaId: "dinesh", approvalId: "a1", requestedAt: "2026-12-08T14:05:00Z", state: "allowed", decidedAt: "", outcome: "ok", reason: "", finishedAt: "", goalId: "", taskId: "" });
  assert.equal(parseConfirmation(confirmationWire({ goal_id: "g1" }))?.goalId, "g1");
  assert.equal(parseConfirmation(confirmationWire({ command: "task.approve", task_id: "t1" }))?.taskId, "t1");
  assert.equal(parseConfirmation({ ...confirmationWire(), state: "weird" }), null);
  assert.equal(parseConfirmation({ ...confirmationWire(), id: "" }), null);
  assert.equal(parseConfirmation(null), null);
  assert.equal(parseConfirmation([]), null);
});

test("a required answer carries a confirmation only when the code says so", () => {
  assert.equal(parseRequired({ accepted: false, code: "confirmation_required", confirmation: confirmationWire() })?.id, "c1");
  assert.equal(parseRequired({ accepted: false, code: "challenge_required", confirmation: confirmationWire() }), null);
  assert.equal(parseRequired({ code: "confirmation_required" }), null);
  assert.equal(parseRequired(null), null);
});

test("the list keeps what it can read and needs its sequence", () => {
  const list = parseConfirmationList({ as_of_seq: 7, open: [confirmationWire(), { nonsense: true }], recent: [confirmationWire({ id: "c2", state: "denied" })] });
  assert.equal(list?.asOfSeq, 7);
  assert.deepEqual(list?.open.map((c) => c.id), ["c1"]);
  assert.deepEqual(list?.recent.map((c) => c.state), ["denied"]);
  assert.equal(parseConfirmationList({ open: [] }), null);
});

test("the oldest request comes first, ties by id", () => {
  const ordered = orderConfirmations([confirmation({ id: "b", requestedAt: "2026-12-08T14:06:00Z" }), confirmation({ id: "z", requestedAt: "2026-12-08T14:05:00Z" }), confirmation({ id: "a", requestedAt: "2026-12-08T14:05:00Z" })]);
  assert.deepEqual(ordered.map((c) => c.id), ["a", "z", "b"]);
});

test("a decided request collapses to one plain line", () => {
  assert.equal(settledLine(confirmation()), "");
  assert.equal(settledLine(confirmation({ state: "denied" })), "Denied");
  assert.equal(settledLine(confirmation({ state: "allowed", outcome: "ok" })), "Allowed and it ran");
  assert.equal(settledLine(confirmation({ state: "allowed", outcome: "failed", reason: "The goal moved on." })), "Failed: The goal moved on.");
  assert.equal(settledLine(confirmation({ state: "allowed", outcome: "failed" })), "Allowed, but it did not run");
  assert.equal(settledLine(confirmation({ state: "closed", outcome: "closed", reason: "The run ended." })), "Closed: The run ended.");
  assert.equal(settledLine(confirmation({ state: "closed", reason: "x\u202ey" })), "Closed: x<U+202E>y");
});

test("standalone leaves out a ship or approve confirmation that its goal or task already counts, and keeps every other", () => {
  const make = (id: string, command: string, approvalId = ""): Confirmation => confirmation({ id, command, approvalId });
  const kept = standalone([make("a", "goal.ship"), make("b", "task.approve"), make("c", "project.set_auto_approval"), make("d", "approval.decide", "ap1")]);
  assert.deepEqual(kept.map((confirmation) => confirmation.id), ["c", "d"]);
});
