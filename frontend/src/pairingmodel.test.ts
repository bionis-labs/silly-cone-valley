import assert from "node:assert/strict";
import { test } from "node:test";

import { announcementOf, canAllow, countdown, pairingState, spacedCode, spokenCode, type PairingWire } from "./pairingmodel.ts";

const now = Date.parse("2026-12-18T10:00:00Z");
const wire = (extra: Partial<PairingWire> = {}): PairingWire => ({ state: "listening", session: "s1", code: "", port: 22822, deadline: "2026-12-18T10:02:41Z", reason: "", peer: "", ...extra });

test("no snapshot, an engine with no window and a state this page does not know are all the closed block", () => {
  for (const snapshot of [null, wire({ state: "off" }), wire({ state: "later" as never })]) {
    assert.deepEqual(pairingState(snapshot, now), { phase: "off", code: "", sentence: "", secondsLeft: 0, open: false });
  }
});

test("each state of the window has its phase, its sentence, the number only where the engine shows it, and the seconds left", () => {
  const cases: [Partial<PairingWire>, string, string, string][] = [
    [{ state: "listening" }, "waiting", "", "Waiting for your phone on port 22822."],
    [{ state: "offered", peer: "192.168.1.20:51000" }, "connected", "", "A phone at 192.168.1.20:51000 connected. Waiting for its number."],
    [{ state: "codeReady", code: "482913" }, "number", "482 913", "Check that your phone shows the same number."],
    [{ state: "phoneConfirmed", code: "482913" }, "confirmed", "482 913", "Check that your phone shows the same number."],
    [{ state: "writing", code: "482913" }, "writing", "482 913", "Adding the phone."],
  ];
  for (const [extra, phase, code, sentence] of cases) {
    const view = pairingState(wire(extra), now);
    assert.deepEqual({ phase: view.phase, code: view.code, sentence: view.sentence, open: view.open, secondsLeft: view.secondsLeft }, { phase, code, sentence, open: true, secondsLeft: 161 }, phase);
  }
});

test("a window that ended says how, with the engine's own sentence, and has no countdown and no number", () => {
  const closed = pairingState(wire({ state: "closed", code: "482913", reason: "No phone connected. Pairing closed after 3 minutes." }), now);
  assert.deepEqual(closed, { phase: "closed", code: "", sentence: "No phone connected. Pairing closed after 3 minutes.", secondsLeft: 0, open: false });
  assert.equal(pairingState(wire({ state: "closed" }), now).sentence, "Pairing closed.");
  assert.deepEqual(pairingState(wire({ state: "done", code: "482913" }), now), { phase: "done", code: "", sentence: "Pairing finished. The phone can connect.", secondsLeft: 0, open: false });
});

test("the seconds left round up, never go below zero and are zero for a deadline that cannot be read", () => {
  assert.equal(pairingState(wire({ deadline: "2026-12-18T10:00:00.400Z" }), now).secondsLeft, 1);
  assert.equal(pairingState(wire({ deadline: "2026-12-18T09:59:00Z" }), now).secondsLeft, 0);
  assert.equal(pairingState(wire({ deadline: "" }), now).secondsLeft, 0);
});

test("only a phone that confirmed lets the owner say the numbers match", () => {
  const allowed = ["off", "listening", "offered", "codeReady", "phoneConfirmed", "writing", "done", "closed"].filter((state) => canAllow(pairingState(wire({ state: state as never, code: "482913" }), now)));
  assert.deepEqual(allowed, ["phoneConfirmed"]);
});

test("the number is two groups of three and is spoken digit by digit", () => {
  assert.equal(spacedCode("048213"), "048 213");
  assert.equal(spokenCode("048213"), "0 4 8 2 1 3");
  assert.equal(spacedCode("12"), "12");
});

test("the countdown reads as minutes and seconds", () => {
  assert.equal(countdown(161), "2:41");
  assert.equal(countdown(9), "0:09");
  assert.equal(countdown(0), "0:00");
});

test("each phase has one announcement, the number is spoken in digits, and the transient writing says nothing", () => {
  const said = (extra: Partial<PairingWire>) => announcementOf(pairingState(wire(extra), now));
  assert.equal(said({ state: "listening" }), "Waiting for your phone on port 22822.");
  assert.equal(said({ state: "offered", peer: "10.0.0.2:5" }), "A phone at 10.0.0.2:5 connected. Waiting for its number.");
  assert.equal(said({ state: "codeReady", code: "482913" }), "The number is 4 8 2 9 1 3. Check that your phone shows the same number.");
  assert.equal(said({ state: "phoneConfirmed", code: "482913" }), "Your phone says the numbers match.");
  assert.equal(said({ state: "writing", code: "482913" }), "");
  assert.equal(said({ state: "done" }), "Pairing finished. The phone can connect.");
  assert.equal(said({ state: "closed", reason: "The phone said the numbers did not match. Pairing stopped, nothing was added." }), "The phone said the numbers did not match. Pairing stopped, nothing was added.");
  assert.equal(said({ state: "off" }), "");
});
