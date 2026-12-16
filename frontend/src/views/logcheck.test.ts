import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { boardOf, projectAt, rootAt } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountFootprint } from "./footprint.ts";
import { mountLogCheck } from "./logcheck.ts";

const page = installPage();
const { fake } = page;

type Answer = { status: number; body: unknown };
const ok = (result: unknown): Answer => ({ status: 200, body: { accepted: true, result } });
const fail = (status: number, code: string, message: string): Answer => ({ status, body: { error: { code, message } } });

const intact = (events: number) => ok({ ok: true, events, checked_at: "2026-12-02T12:30:00Z" });
const broken = (events: number, seq: number, reason: string) => ok({ ok: false, events, first_bad_seq: seq, reason, checked_at: "2026-12-02T12:30:00Z" });

function open(answer: () => Answer) {
  page.reset({ "/api/v1/commands": answer });
  const mounted = mountLogCheck();
  const node = mounted.node as unknown as TestElement;
  return { node, button: node.find("button")[0], close: mounted.close };
}

const resultOf = (node: TestElement) => node.find("p").find((p) => p.className.startsWith("log-result"))!;
const alertOf = (node: TestElement) => node.find("p").find((p) => p.getAttribute("role") === "alert")!;
const statusOf = (node: TestElement) => node.find("div").find((d) => d.getAttribute("role") === "status")!;

test("the section has a heading, one button named Verify the log, an empty live region and the limits in plain words", () => {
  const { node, button } = open(() => intact(1));

  assert.equal(node.find("h2")[0].textContent, "The event log");
  assert.equal(node.getAttribute("aria-labelledby"), node.find("h2")[0].id);
  assert.equal(node.find("button").length, 1);
  assert.equal(button.textContent, "Verify the log");
  assert.equal(button.getAttribute("type"), "button");
  assert.equal(statusOf(node).textContent, "");
  assert.equal(alertOf(node).hidden, true);
  assert.match(node.textContent, /finds an event in the middle of the log that was changed or deleted/);
  assert.match(node.textContent, /does not check the tables the app reads its current state from, or which run, task, goal or war room an event is filed under/);
  assert.match(node.textContent, /cannot find events cut off the end of the log/);
  assert.match(node.textContent, /Someone who can write the database can add events at the end that pass/);
  assert.match(node.textContent, /vault is not covered: its history is in git, not in this log/);
});

test("Verify the log sends exactly audit.verify with no arguments and shows the intact sentence and the time in the live region", async () => {
  const { node, button } = open(() => intact(12408));
  button.focus();

  button.fire("click");
  await page.settle();

  assert.deepEqual(page.commands().map((call) => JSON.parse(call.body)), [{ type: "audit.verify", payload: {} }]);
  assert.equal(resultOf(node).textContent, "Checked 12,408 events. The chain is intact.");
  assert.equal(statusOf(node).textContent.startsWith("Checked 12,408 events. The chain is intact.Checked "), true, "the verdict and the time are both inside the live region");
  assert.equal(resultOf(node).className, "log-result");
  assert.equal(button.textContent, "Verify again");
  assert.equal(button.getAttribute("aria-busy"), "false");
  assert.equal(alertOf(node).hidden, true);
  assert.equal(fake.activeElement, button, "the focus stays on the button");
});

test("a broken chain says where it breaks, why, that earlier events still check out, and is marked as a problem", async () => {
  const { node, button } = open(() => broken(5200, 5201, "hash_mismatch"));
  button.focus();

  button.fire("click");
  await page.settle();

  assert.equal(resultOf(node).textContent, "The chain breaks at event 5,201: this event was changed after it was written. Events before it still check out.");
  assert.equal(resultOf(node).className, "log-result bad");
  assert.equal(fake.activeElement, button);
});

test("each reason is told in its own words", async () => {
  for (const [reason, words] of [
    ["link_broken", "it does not follow from the event before it, so one of them was changed or replaced"],
    ["sequence_gap", "one or more events are missing just before it"],
  ]) {
    const { node, button } = open(() => broken(9, 10, reason));

    button.fire("click");
    await page.settle();

    assert.equal(resultOf(node).textContent, `The chain breaks at event 10: ${words}. Events before it still check out.`);
  }
});

test("an empty log is said plainly", async () => {
  const { node, button } = open(() => intact(0));

  button.fire("click");
  await page.settle();

  assert.equal(resultOf(node).textContent, "The log is empty, so there is nothing to check yet.");
});

test("while the check runs the status line says Verifying the log, the button is busy but not disabled, and a second click sends nothing", async () => {
  const { node, button } = open(() => intact(3));
  button.fire("click");
  await page.settle();
  assert.equal(resultOf(node).textContent, "Checked 3 events. The chain is intact.");
  let release: () => void = () => {};
  page.gate = new Promise((resolve) => (release = resolve));
  page.calls = [];
  button.focus();

  button.fire("click");
  button.fire("click");
  await page.settle();

  assert.equal(button.textContent, "Verifying the log…");
  assert.equal(button.getAttribute("aria-busy"), "true");
  assert.equal(button.getAttribute("aria-disabled"), "true");
  assert.equal(button.attributes.has("disabled"), false, "a disabled button would drop the focus");
  assert.equal(resultOf(node).textContent, "Verifying the log…", "the status line says so for a screen reader");
  assert.equal(page.commands().length, 1);
  assert.equal(fake.activeElement, button);

  release();
  await page.settle();

  assert.equal(button.textContent, "Verify again");
  assert.equal(resultOf(node).textContent, "Checked 3 events. The chain is intact.");
});

test("when the engine says a check already runs, the page says so and offers Try again without an alarm", async () => {
  const { node, button } = open(() => fail(409, "audit_busy", "audit: a check of the log is already running"));
  button.focus();

  button.fire("click");
  await page.settle();

  assert.equal(resultOf(node).textContent, "A check is already running. Try again in a moment.");
  assert.equal(resultOf(node).className, "log-result");
  assert.equal(button.textContent, "Try again");
  assert.equal(alertOf(node).hidden, true);
  assert.equal(fake.activeElement, button);
});

test("a failed check shows an alert with the reason, keeps the focus, and Try again works and clears the alert", async () => {
  let answer: Answer = fail(500, "internal", "something went wrong, see the engine log");
  const { node, button } = open(() => answer);
  button.focus();

  button.fire("click");
  await page.settle();

  assert.equal(alertOf(node).hidden, false);
  assert.equal(alertOf(node).textContent, "Could not check the log. Something went wrong, see the engine log.");
  assert.equal(resultOf(node).textContent, "");
  assert.equal(button.textContent, "Try again");
  assert.equal(fake.activeElement, button);

  answer = intact(8);
  button.fire("click");
  await page.settle();

  assert.equal(alertOf(node).hidden, true);
  assert.equal(alertOf(node).textContent, "");
  assert.equal(resultOf(node).textContent, "Checked 8 events. The chain is intact.");
});

test("a scan the engine stopped says it stopped after 2 minutes, with Try again and the focus kept", async () => {
  const { node, button } = open(() => fail(503, "audit_stopped", "audit: the check stopped before the end of the log"));
  button.focus();

  button.fire("click");
  await page.settle();

  assert.equal(alertOf(node).hidden, false);
  assert.equal(alertOf(node).textContent, "The check stopped after 2 minutes before the end of the log.");
  assert.equal(button.textContent, "Try again");
  assert.equal(fake.activeElement, button);
});

test("a result that arrives after the page was left changes nothing", async () => {
  const { node, button, close } = open(() => intact(5));
  let release: () => void = () => {};
  page.gate = new Promise((resolve) => (release = resolve));

  button.fire("click");
  close();
  release();
  await page.settle();

  assert.equal(resultOf(node).textContent, "Verifying the log…", "the late result is not written");
});

test("the Footprint page carries the section after the places it lists and Check again leaves the verdict alone", async () => {
  page.reset({
    "/api/v1/snapshot/footprint": () => ({ status: 200, body: { app_folder: { path: "/data/scv", size_bytes: 1024, last_write: null }, checked: [], unchecked: [] } }),
    "/api/v1/commands": () => intact(6),
  });
  const host = new TestElement("section", fake);
  const stop = mountFootprint(host as unknown as HTMLElement, new Store());
  await page.settle();

  const verify = host.find("button").find((b) => b.textContent === "Verify the log")!;
  verify.fire("click");
  await page.settle();
  host.find("button").find((b) => b.textContent === "Check again")!.fire("click");
  await page.settle();

  assert.deepEqual(host.find("h2").map((h) => h.textContent), ["This app's folder", "Checked", "Not checked", "The event log"]);
  assert.match(host.textContent, /Checked 6 events\. The chain is intact\./);
  stop();
});

test("the Footprint page names the .scv folder the app keeps in each repository and in a folder home", async () => {
  page.reset({ "/api/v1/snapshot/footprint": () => ({ status: 200, body: { app_folder: { path: "/data/scv", size_bytes: 1024, last_write: null }, checked: [], unchecked: [] } }) });
  const store = new Store();
  const notes = { ...rootAt("/home/me/notes", "", "notes"), kind: "folder" as const };
  store.board = { ...boardOf([]), projects: [projectAt("p", "Shop", rootAt("/code/api", "main", "api"), rootAt("/code/web", "main", "web"), notes), projectAt("q", "Notes", { ...notes, path: "/home/me/journal" })] };
  const host = new TestElement("section", fake);
  const stop = mountFootprint(host as unknown as HTMLElement, store);
  await page.settle();

  assert.ok(host.find("h2").some((h2) => h2.textContent.startsWith("In your projects")));
  const paths = host.find("p").filter((p) => p.className === "mono path").map((p) => p.textContent);
  assert.deepEqual(paths.slice(1, 4), ["/code/api/.scv", "/code/web/.scv", "/home/me/journal/.scv"], "a folder that is not the home root has none");
  assert.match(host.textContent, /Shop: worktrees, shared files and backups\./);
  assert.match(host.textContent, /Notes: shared files and backups\./);
  stop();
});
