import assert from "node:assert/strict";
import { test } from "node:test";

import { installDocument, TestElement } from "../testing/testdom.ts";
import type { UpdateWire } from "../api.ts";
import { CHECK_EVERY_MS, createVersionChip, UPGRADE_POLL_MS, versionText, viewOf } from "./versionchip.ts";

const fake = installDocument();

const wire = (over: Partial<UpdateWire> = {}): UpdateWire => ({ current: "0.1.14", latest: "0.1.15", available: true, phase: "idle", failure: "", ...over });

function rig(first: UpdateWire) {
  const root = new TestElement("div", fake);
  (root as unknown as { hidden: boolean }).hidden = true;
  let next = first;
  const reads: number[] = [];
  const upgrades: number[] = [];
  const failures: string[] = [];
  const every: { run: () => void; ms: number }[] = [];
  const later: { run: () => void; ms: number }[] = [];
  let upgradeAnswer: UpdateWire | Error = wire({ phase: "upgrading" });
  const chip = createVersionChip(root as unknown as HTMLElement, {
    read: async () => (reads.push(1), next),
    upgrade: async () => {
      upgrades.push(1);
      if (upgradeAnswer instanceof Error) throw upgradeAnswer;
      return upgradeAnswer;
    },
    every: (run, ms) => void every.push({ run, ms }),
    later: (run, ms) => void later.push({ run, ms }),
    failed: (text) => void failures.push(text),
  });
  return {
    root,
    chip,
    reads,
    upgrades,
    failures,
    every,
    later,
    answer: (value: UpdateWire) => void (next = value),
    upgradeWith: (value: UpdateWire | Error) => void (upgradeAnswer = value),
    text: () => root.textNodes(),
    button: () => root.find("button")[0] ?? null,
  };
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

test("a release version reads with a v and a development build reads as it is", () => {
  assert.equal(versionText("0.1.14"), "v0.1.14");
  assert.equal(versionText("dev"), "dev");
});

test("nothing newer shows only the version, with no button", () => {
  assert.deepEqual(viewOf(wire({ available: false })), { version: "v0.1.14", action: null, note: null });
});

test("a newer release offers an update that names it", () => {
  assert.deepEqual(viewOf(wire()), { version: "v0.1.14", action: { label: "Update", to: "0.1.15", busy: false }, note: null });
});

test("an upgrade in progress shows a busy button, a finished one asks for a restart and a failed one offers a retry", () => {
  assert.deepEqual(viewOf(wire({ phase: "upgrading" })).action, { label: "Updating…", to: null, busy: true });
  assert.deepEqual(viewOf(wire({ phase: "upgraded", available: false })), { version: "v0.1.14", action: null, note: "Restart to use 0.1.15" });
  assert.deepEqual(viewOf(wire({ phase: "failed" })).action, { label: "Retry update", to: null, busy: false });
});

test("the chip stays hidden until the first answer arrives, then checks every ten minutes", async () => {
  const { root, chip, every, text, button } = rig(wire());
  assert.equal((root as unknown as { hidden: boolean }).hidden, true);

  chip.start();
  await settle();

  assert.equal((root as unknown as { hidden: boolean }).hidden, false);
  assert.deepEqual(text(), ["v0.1.14", "Update", " to 0.1.15"]);
  assert.ok(button());
  assert.deepEqual(every.map((entry) => entry.ms), [CHECK_EVERY_MS]);
  assert.equal(CHECK_EVERY_MS, 600_000);
});

test("starting twice checks once and schedules once", async () => {
  const { chip, reads, every } = rig(wire());

  chip.start();
  chip.start();
  await settle();

  assert.equal(reads.length, 1);
  assert.equal(every.length, 1);
});

test("a check that fails leaves what was shown and a chip that never loaded stays hidden", async () => {
  const root = new TestElement("div", fake);
  (root as unknown as { hidden: boolean }).hidden = true;
  const chip = createVersionChip(root as unknown as HTMLElement, { read: async () => Promise.reject(new Error("offline")), upgrade: async () => wire(), every: () => {}, later: () => {}, failed: () => {} });

  chip.start();
  await settle();

  assert.equal((root as unknown as { hidden: boolean }).hidden, true);
});

test("the ten-minute check picks up a newer release that appeared", async () => {
  const { chip, every, answer, text } = rig(wire({ available: false, latest: "0.1.14" }));
  chip.start();
  await settle();
  assert.deepEqual(text(), ["v0.1.14"]);

  answer(wire());
  every[0]!.run();
  await settle();

  assert.deepEqual(text(), ["v0.1.14", "Update", " to 0.1.15"]);
});

test("pressing the button starts the upgrade, shows it busy and watches it every few seconds", async () => {
  const r = rig(wire());
  r.chip.start();
  await settle();

  r.button()!.fire("click");
  await settle();

  assert.equal(r.upgrades.length, 1);
  assert.deepEqual(r.text(), ["v0.1.14", "Updating…"]);
  assert.equal(r.button()!.getAttribute("disabled"), "");
  assert.deepEqual(r.later.map((entry) => entry.ms), [UPGRADE_POLL_MS]);
});

test("the watch ends with a restart note when the upgrade finishes", async () => {
  const r = rig(wire());
  r.chip.start();
  await settle();
  r.button()!.fire("click");
  await settle();

  r.answer(wire({ phase: "upgraded", available: false }));
  r.later[0]!.run();
  await settle();

  assert.deepEqual(r.text(), ["v0.1.14", "Restart to use 0.1.15"]);
  assert.equal(r.later.length, 1);
  assert.equal(r.button(), null);
});

test("a failed upgrade says why once and offers a retry", async () => {
  const r = rig(wire());
  r.chip.start();
  await settle();
  r.button()!.fire("click");
  await settle();

  r.answer(wire({ phase: "failed", failure: "brew upgrade failed: no network" }));
  r.later[0]!.run();
  await settle();

  assert.deepEqual(r.failures, ["brew upgrade failed: no network"]);
  assert.deepEqual(r.text(), ["v0.1.14", "Retry update"]);
  r.every[0]!.run();
  await settle();
  assert.deepEqual(r.failures, ["brew upgrade failed: no network"]);
});

test("an upgrade that cannot start says so and keeps the button", async () => {
  const r = rig(wire());
  r.chip.start();
  await settle();
  r.upgradeWith(new Error("Homebrew was not found on this computer"));

  r.button()!.fire("click");
  await settle();

  assert.deepEqual(r.failures, ["Homebrew was not found on this computer"]);
  assert.deepEqual(r.text(), ["v0.1.14", "Update", " to 0.1.15"]);
});
