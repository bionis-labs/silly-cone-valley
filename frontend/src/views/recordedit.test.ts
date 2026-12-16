import assert from "node:assert/strict";
import { test } from "node:test";

import type { EditCurrent, EditResult, RecordDetail, RecordHeader } from "../api.ts";
import { guardLeaving, mayLeave } from "../leaveguard.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountRecord } from "./records.ts";

const page = installPage();
const { fake, region } = page;

const recordId = "decisions/2026-11-28-rate-limit";
const baseHash = "a".repeat(64);
const savedHash = "e".repeat(64);
const theirHash = "f".repeat(64);
const header = (over: Partial<RecordHeader> = {}): RecordHeader => ({
  id: recordId, type: "decision", title: "Add a rate limit", author: "erlich", decided_by: "owner", item: "g1", run: "", project: "p", status: "accepted",
  created: "2026-11-28T12:00:00Z", updated: "2026-11-28T12:00:00Z", readable: true, problem: "", untrusted: false, ...over,
});
const detail = (over: Partial<RecordDetail> = {}): RecordDetail => ({
  record: header(), body: "Ship it on Friday.", base_hash: baseHash, editable: true, links: [], backlinks: [], history: [{ commit: "c".repeat(40), at: "2026-11-28T12:00:00Z", author: "erlich", subject: "decision: Plan approved" }],
  history_problem: "", sources: [], ...over,
});
const saved = (over: Partial<EditResult> = {}): EditResult => ({ id: recordId, base_hash: savedHash, updated: "2026-11-29T09:00:00Z", revision: null, uncommitted: "", ...over });
const failure = (status: number, code: string, message = "No.", extra: Record<string, unknown> = {}) => ({ status, body: { error: { code, message, ...extra } } });
const conflictWith = (current: Partial<EditCurrent> = {}) =>
  failure(409, "conflict", "the state changed, reload and try again", { current: { base_hash: theirHash, has_text: true, title: "Add a rate limit", body: "Ship it on Wednesday.", ...current } });

type Answer = { status: number; body: unknown };
type Typed = TestElement & { value: string; readOnly: boolean };

async function open(record: RecordDetail, command: () => Answer = () => ({ status: 200, body: { accepted: true, result: saved() } }), capabilities = ["record.edit"]) {
  let served = record;
  page.reset({ "/api/v1/snapshot/record/": () => ({ status: 200, body: served }), "/api/v1/commands": command });
  const store = new Store();
  store.setCapabilities(capabilities);
  const host = new TestElement("section", fake);
  const stop = mountRecord(host as unknown as HTMLElement, store, record.record.id);
  await page.settle();
  return { host, stop, serve: (next: RecordDetail) => void (served = next) };
}

const field = (host: TestElement, id: string) => host.byId(id) as Typed;
const type = (host: TestElement, id: string, text: string) => {
  const el = field(host, id);
  el.value = text;
  el.fire("input");
};
const press = (host: TestElement, id: string) => host.byId(id)!.fire("click");
const key = (host: TestElement, on: string, init: Record<string, unknown>) => host.byId("record-editor")!.fire("keydown", { target: host.byId(on), stopPropagation() {}, ...init });
const editor = (host: TestElement) => host.byId("record-editor");
const problem = (host: TestElement) => host.byId("record-edit-problem")!;
const sent = () => page.commands().map((call) => ({ ...(JSON.parse(call.body) as { type: string; payload: Record<string, string> }), key: call.key }));
const hash = () => (globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash;
const beforeUnloads = () => page.listeners(page.windowListeners, "beforeunload");
const linkTo = (href: string) => ({ closest: () => ({ getAttribute: (name: string) => (name === "href" ? href : null) }) });

test("a decision, a note and a standup have an Edit button that is a real button, and it sits before the text", async () => {
  const { host, stop } = await open(detail());

  const edit = host.byId("record-edit")!;
  assert.equal(edit.tag, "button");
  assert.equal(edit.getAttribute("type"), "button");
  assert.equal(edit.textContent, "Edit");
  assert.equal(editor(host), null, "the text is read-only until Edit is pressed");
  assert.ok(host.byId("record-text")!.textContent.includes("Ship it on Friday."));
  stop();
});

test("a record the engine says is not editable and a page without the capability have no Edit button", async () => {
  for (const [record, capabilities] of [
    [detail({ editable: false }), ["record.edit"]],
    [detail({ record: header({ type: "research", untrusted: true }), editable: false }), ["record.edit"]],
    [detail(), []],
    [detail({ record: header({ readable: false, problem: "title: bad" }), editable: false }), ["record.edit"]],
  ] as [RecordDetail, string[]][]) {
    const { host, stop } = await open(record, undefined, capabilities);

    assert.equal(host.byId("record-edit"), null, `${record.record.type} ${record.editable} ${capabilities.join()}`);
    stop();
  }
});

test("a research record the engine says is editable has an Edit button, says it stays untrusted, and saves with its base hash", async () => {
  const research = detail({ record: header({ id: "research/2026-11-28-compare", type: "research", untrusted: true, author: "laurie", decided_by: "" }), body: "## Sources\n\n- s1 (opened): https://example.org/a A", editable: true });
  const { host, stop } = await open(research);
  assert.equal(field(host, "record-edit-body"), null);

  press(host, "record-edit");
  assert.equal(host.byId("record-edit-untrusted")!.textContent, "It stays marked Untrusted after you save. Keep the Sources list as it is to keep its sources and their opened flags.");
  type(host, "record-edit-body", "The owner fixed a claim.\n\n## Sources\n\n- s1 (opened): https://example.org/a A");
  press(host, "record-edit-save");
  await page.settle();

  assert.deepEqual(sent().map(({ type, payload }) => [type, payload.id, payload.base_hash]), [["record.edit", "research/2026-11-28-compare", baseHash]]);
  stop();
});

test("a decision has no untrusted hint in its editor", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");
  assert.equal(host.byId("record-edit-untrusted"), null);
  stop();
});

test("Edit replaces the text in place with a labelled title and a monospace text field holding the same words, and puts focus in the text", async () => {
  const { host, stop } = await open(detail());

  press(host, "record-edit");

  assert.equal(host.byId("record-edit"), null);
  assert.equal(host.byId("record-text"), null, "the read view of the text is gone while editing");
  const labels = host.find("label");
  assert.deepEqual(labels.map((label) => [label.getAttribute("for"), label.textContent]), [["record-edit-title", "Title"], ["record-edit-body", "Text"]]);
  assert.equal(field(host, "record-edit-title").value, "Add a rate limit");
  assert.equal(field(host, "record-edit-body").value, "Ship it on Friday.");
  assert.equal(field(host, "record-edit-body").tag, "textarea");
  assert.ok(field(host, "record-edit-body").className.split(" ").includes("mono"));
  assert.equal(host.byId("record-edit-counter")!.textContent, "18 of 262,144 bytes");
  assert.match(field(host, "record-edit-body").getAttribute("aria-describedby") ?? "", /record-edit-counter/);
  assert.equal(fake.activeElement, field(host, "record-edit-body"));
  assert.equal(host.byId("record-edit-save")!.getAttribute("aria-disabled"), "true", "nothing to save yet");
  assert.ok(host.byId("record-history"), "the rest of the page stays");
  stop();
});

test("the counter follows the text in bytes and turns into a problem past the cap, which turns Save off and is announced once", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");

  type(host, "record-edit-body", "é".repeat(10));
  assert.equal(host.byId("record-edit-counter")!.textContent, "20 of 262,144 bytes");
  type(host, "record-edit-body", "x".repeat(262145));
  await page.settle();

  assert.equal(host.byId("record-edit-counter")!.textContent, "1 bytes over the limit of 262,144");
  assert.equal(host.byId("record-edit-counter")!.dataset.tone, "over");
  assert.equal(problem(host).textContent, "The text is over the limit of 262,144 bytes. Cut it to save.");
  assert.equal(host.byId("record-edit-save")!.getAttribute("aria-disabled"), "true");
  assert.equal(field(host, "record-edit-body").getAttribute("aria-invalid"), "true");
  assert.equal(region.textContent, "The text is over the limit. Saving is off until it is shorter.");
  type(host, "record-edit-body", "x".repeat(262144));
  await page.settle();
  assert.equal(host.byId("record-edit-save")!.getAttribute("aria-disabled"), "false");
  assert.equal(region.textContent, "The text fits again.");
  stop();
});

test("an empty title is a problem that turns Save off, and a title typed back makes it right", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");

  type(host, "record-edit-title", "  ");
  assert.equal(problem(host).textContent, "Give the record a title.");
  assert.equal(field(host, "record-edit-title").getAttribute("aria-invalid"), "true");
  assert.equal(host.byId("record-edit-save")!.getAttribute("aria-disabled"), "true");
  type(host, "record-edit-title", "A title");

  assert.equal(problem(host).hidden, true);
  assert.equal(host.byId("record-edit-save")!.getAttribute("aria-disabled"), "false");
  stop();
});

test("Save sends the record, the hash it was opened on, the trimmed title and the text, then shows the read view with Saved, announced, and focus on Edit", async () => {
  const { host, stop, serve } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-title", " Add a rate limit, revised ");
  type(host, "record-edit-body", "Ship it on Monday.");
  serve(detail({ record: header({ title: "Add a rate limit, revised", updated: "2026-11-29T09:00:00Z" }), body: "Ship it on Monday.", base_hash: savedHash }));

  press(host, "record-edit-save");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "record.edit", payload: { id: recordId, base_hash: baseHash, title: "Add a rate limit, revised", body: "Ship it on Monday." }, key: sent()[0].key }]);
  assert.notEqual(sent()[0].key, "");
  assert.equal(editor(host), null);
  assert.ok(host.byId("record-text")!.textContent.includes("Ship it on Monday."));
  assert.equal(region.textContent, "Saved.");
  assert.equal(fake.activeElement, host.byId("record-edit"));
  assert.equal(host.find("h1")[0].textContent, "Add a rate limit, revised");
  assert.equal(beforeUnloads(), 0, "no guard is left behind");
  stop();
});

test("the next edit after a save goes against the hash the save answered with", async () => {
  const { host, stop, serve } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-body", "Second text.");
  serve(detail({ body: "Second text.", base_hash: savedHash }));
  press(host, "record-edit-save");
  await page.settle();
  press(host, "record-edit");
  type(host, "record-edit-body", "Third text.");

  press(host, "record-edit-save");
  await page.settle();

  assert.deepEqual(sent().map((command) => command.payload.base_hash), [baseHash, savedHash]);
  stop();
});

test("Ctrl+Enter and Cmd+Enter in either field save, a plain Enter does not, and an unchanged record is not saved", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");

  key(host, "record-edit-body", { key: "Enter", ctrlKey: true });
  await page.settle();
  assert.equal(sent().length, 0, "nothing changed, so nothing is sent");
  type(host, "record-edit-body", "Changed.");
  key(host, "record-edit-body", { key: "Enter" });
  await page.settle();
  assert.equal(sent().length, 0);
  key(host, "record-edit-title", { key: "Enter", metaKey: true });
  await page.settle();

  assert.equal(sent().length, 1);
  stop();
});

test("a second press of Save while the first is on its way sends one command", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-body", "Changed.");
  let release: () => void = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));

  press(host, "record-edit-save");
  press(host, "record-edit-save");
  key(host, "record-edit-body", { key: "Enter", ctrlKey: true });

  assert.equal(host.byId("record-edit-save")!.textContent, "Saving…");
  assert.equal(host.byId("record-edit-save")!.getAttribute("aria-busy"), "true");
  assert.equal(host.byId("record-edit-save")!.getAttribute("aria-disabled"), "true");
  assert.equal(field(host, "record-edit-body").readOnly, true, "the text cannot change while it is being saved");
  assert.equal(field(host, "record-edit-body").value, "Changed.");
  release();
  await page.settle();
  assert.equal(sent().length, 1);
  stop();
});

test("Cancel on an unchanged editor closes it at once and puts focus on Edit", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");

  press(host, "record-edit-cancel");

  assert.equal(editor(host), null);
  assert.equal(fake.activeElement, host.byId("record-edit"));
  assert.equal(sent().length, 0);
  stop();
});

test("Cancel and Escape on a changed editor ask before throwing the text away, and Keep editing keeps every word", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-title", "A new title");
  type(host, "record-edit-body", "A new body.");

  press(host, "record-edit-cancel");

  assert.equal(host.byId("record-edit-leave")!.hidden, false);
  assert.equal(host.byId("record-edit-leave")!.getAttribute("role"), "group");
  assert.equal(host.byId("record-edit-leave")!.textContent.includes("You have unsaved changes. Leave and lose them?"), true);
  assert.equal(fake.activeElement, host.byId("record-edit-leave-yes"));
  press(host, "record-edit-leave-no");
  assert.equal(host.byId("record-edit-leave")!.hidden, true);
  assert.equal(field(host, "record-edit-body").value, "A new body.");
  assert.equal(field(host, "record-edit-title").value, "A new title");
  assert.equal(fake.activeElement, field(host, "record-edit-body"));
  key(host, "record-edit-body", { key: "Escape" });
  assert.equal(host.byId("record-edit-leave")!.hidden, false);
  key(host, "record-edit-body", { key: "Escape" });
  assert.equal(host.byId("record-edit-leave")!.hidden, true, "Escape inside the question means keep editing");
  assert.ok(editor(host));
  stop();
});

test("discarding closes the editor, shows the old text and puts focus on Edit", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-body", "A new body.");
  key(host, "record-edit-body", { key: "Escape" });

  press(host, "record-edit-leave-yes");

  assert.equal(editor(host), null);
  assert.ok(host.byId("record-text")!.textContent.includes("Ship it on Friday."));
  assert.equal(fake.activeElement, host.byId("record-edit"));
  assert.equal(host.byId("record-saved"), null);
  assert.equal(beforeUnloads(), 0);
  stop();
});

test("the leave guards exist only while the text is changed: the browser's unload prompt and the page's links", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");
  assert.equal(beforeUnloads(), 0);
  assert.equal(page.listeners(page.documentListeners, "click"), 0);
  assert.equal(mayLeave("#/inbox"), true);

  type(host, "record-edit-body", "Changed.");
  assert.equal(beforeUnloads(), 1);
  assert.equal(page.listeners(page.documentListeners, "click"), 1);
  assert.equal(page.fireWindow("beforeunload").defaultPrevented, true);
  type(host, "record-edit-body", "Ship it on Friday.");
  assert.equal(beforeUnloads(), 0, "typing it back removes the guard");
  assert.equal(page.listeners(page.documentListeners, "click"), 0);
  assert.equal(page.fireWindow("beforeunload").defaultPrevented, false);
  type(host, "record-edit-body", "Changed again.");
  assert.equal(beforeUnloads(), 1);
  stop();
  assert.equal(beforeUnloads(), 0, "leaving the page takes the guards down");
  assert.equal(page.listeners(page.documentListeners, "click"), 0);
});

test("a click on a page link while the text is changed stays on the page and asks, and Discard then goes where the link goes", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-body", "Changed.");

  const click = page.clickAnywhere(linkTo("#/inbox"));

  assert.equal(click.defaultPrevented, true);
  assert.equal(host.byId("record-edit-leave")!.hidden, false);
  assert.equal(fake.activeElement, host.byId("record-edit-leave-yes"));
  assert.equal(field(host, "record-edit-body").value, "Changed.");
  press(host, "record-edit-leave-yes");
  assert.equal(hash(), "#/inbox");
  assert.equal(editor(host), null);
  stop();
});

test("links that open elsewhere, a click with a modifier and a link that is not a page address are left alone, and so is a clean editor", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-body", "Changed.");

  assert.equal(page.clickAnywhere(linkTo("#/inbox"), { ctrlKey: true }).defaultPrevented, false);
  assert.equal(page.clickAnywhere(linkTo("#/inbox"), { metaKey: true }).defaultPrevented, false);
  assert.equal(page.clickAnywhere(linkTo("https://example.org")).defaultPrevented, false);
  assert.equal(page.clickAnywhere(linkTo("#section")).defaultPrevented, false);
  assert.equal(page.clickAnywhere({ closest: () => null }).defaultPrevented, false);
  assert.equal(host.byId("record-edit-leave")!.hidden, true);
  stop();
});

test("a route change that is not a click (Back, or a typed address) asks the same question through the guard", async () => {
  const { host, stop } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-body", "Changed.");

  assert.equal(mayLeave("#/goals"), false);

  assert.equal(host.byId("record-edit-leave")!.hidden, false);
  press(host, "record-edit-leave-no");
  assert.equal(mayLeave("#/goals"), false, "still guarded after Keep editing");
  press(host, "record-edit-leave-yes");
  assert.equal(hash(), "#/goals");
  assert.equal(mayLeave("#/goals"), true, "and not guarded after discarding");
  stop();
});

test("a failed save keeps every typed word, says so, offers Try again, and the retry carries the same idempotency key", async () => {
  let answer: Answer = failure(500, "internal", "something went wrong, see the engine log");
  const { host, stop } = await open(detail(), () => answer);
  press(host, "record-edit");
  type(host, "record-edit-title", "Mine");
  type(host, "record-edit-body", "Typed with care.");

  press(host, "record-edit-save");
  await page.settle();

  assert.ok(editor(host));
  assert.equal(field(host, "record-edit-title").value, "Mine");
  assert.equal(field(host, "record-edit-body").value, "Typed with care.");
  assert.equal(problem(host).textContent, "Couldn't save. Your text is still here. Try again.");
  assert.equal(problem(host).getAttribute("role"), "alert");
  assert.equal(host.byId("record-edit-retry")!.hidden, false);
  assert.equal(fake.activeElement, host.byId("record-edit-retry"));
  assert.equal(beforeUnloads(), 1, "the unsaved text is still guarded");
  answer = { status: 200, body: { accepted: true, result: saved() } };
  press(host, "record-edit-retry");
  await page.settle();
  assert.equal(sent().length, 2);
  assert.equal(sent()[1].key, sent()[0].key, "a retry of the same text is the same command, so the engine cannot save it twice");
  assert.equal(editor(host), null);
  stop();
});

test("a different text after a failure is a new command with a new key", async () => {
  const { host, stop } = await open(detail(), () => failure(500, "internal"));
  press(host, "record-edit");
  type(host, "record-edit-body", "First try.");
  press(host, "record-edit-save");
  await page.settle();
  type(host, "record-edit-body", "Second try.");

  press(host, "record-edit-save");
  await page.settle();

  assert.notEqual(sent()[1].key, sent()[0].key);
  stop();
});

test("each error the engine can answer keeps the text and puts the person where the fix is", async () => {
  const cases: [Answer, string, string | RegExp, string][] = [
    [failure(400, "invalid", "invalid: title: must be 1 to 200 characters on one line", { field: "title" }), "record-edit-title", "title: must be 1 to 200 characters on one line", "title"],
    [failure(400, "invalid", "invalid: body: is too long or holds characters that are not text", { field: "body" }), "record-edit-body", /body: is too long/, "body"],
    [failure(413, "too_large", "too large: the body is 300000 bytes"), "record-edit-body", "The text is over the limit of 262,144 bytes. Cut it and save again.", "body"],
  ];
  for (const [answer, focused, text, invalidField] of cases) {
    const { host, stop } = await open(detail(), () => answer);
    press(host, "record-edit");
    type(host, "record-edit-title", "Mine");
    type(host, "record-edit-body", "Typed with care.");

    press(host, "record-edit-save");
    await page.settle();

    assert.equal(fake.activeElement, field(host, focused), String(text));
    assert.match(problem(host).textContent, text instanceof RegExp ? text : new RegExp(text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")));
    assert.equal(field(host, `record-edit-${invalidField}`).getAttribute("aria-invalid"), "true");
    assert.equal(host.byId("record-edit-retry")!.hidden, true, "typing fixes it; there is nothing to retry");
    assert.equal(field(host, "record-edit-body").value, "Typed with care.");
    assert.equal(field(host, "record-edit-title").value, "Mine");
    stop();
  }
});

test("a record that turned read-only or went away says so, keeps the text for copying and cannot be saved again", async () => {
  for (const [answer, text] of [
    [failure(409, "read_only", "This note was saved in an older format and cannot be edited here. Open it in the vault folder."), "This note was saved in an older format and cannot be edited here. Open it in the vault folder."],
    [failure(404, "not_found", "not found: record x"), "This record is no longer in the vault. Copy your text before you leave."],
  ] as [Answer, string][]) {
    const { host, stop } = await open(detail(), () => answer);
    press(host, "record-edit");
    type(host, "record-edit-body", "Typed with care.");

    press(host, "record-edit-save");
    await page.settle();
    press(host, "record-edit-save");
    await page.settle();

    assert.equal(problem(host).textContent, text);
    assert.equal(field(host, "record-edit-body").value, "Typed with care.");
    assert.equal(host.byId("record-edit-save")!.getAttribute("aria-disabled"), "true");
    assert.equal(sent().length, 1, "no second try is sent");
    stop();
  }
});

test("typing after a failure clears it", async () => {
  const { host, stop } = await open(detail(), () => failure(500, "internal"));
  press(host, "record-edit");
  type(host, "record-edit-body", "First try.");
  press(host, "record-edit-save");
  await page.settle();
  assert.equal(problem(host).hidden, false);

  type(host, "record-edit-body", "First try, longer.");

  assert.equal(problem(host).hidden, true);
  assert.equal(host.byId("record-edit-retry")!.hidden, true);
  stop();
});

async function conflicted(current: Partial<EditCurrent> = {}) {
  const opened = await open(detail(), () => conflictWith(current));
  press(opened.host, "record-edit");
  type(opened.host, "record-edit-title", "Add a rate limit");
  type(opened.host, "record-edit-body", "Ship it on Monday.");
  press(opened.host, "record-edit-save");
  await page.settle();
  return opened;
}

test("a conflict says the record changed, shows their version against the text as a redline, keeps the text and offers three plain choices", async () => {
  const { host, stop } = await conflicted();

  const box = host.byId("record-edit-conflict")!;
  assert.equal(box.hidden, false);
  assert.equal(host.byId("record-edit-conflict-title")!.textContent, "This record changed since you opened it.");
  assert.equal(box.getAttribute("role"), "group");
  assert.equal(box.getAttribute("aria-labelledby"), "record-edit-conflict-title");
  assert.equal(fake.activeElement, box, "focus moves to the conflict so it is read first");
  assert.deepEqual(box.find("del").map((node) => node.textContent.trim()), ["removed: Wednesday end removed"]);
  assert.deepEqual(box.find("ins").map((node) => node.textContent.trim()), ["added: Monday end added"]);
  assert.deepEqual(["record-edit-reload", "record-edit-keep", "record-edit-copy"].map((id) => host.byId(id)!.textContent), ["Reload their version", "Keep editing", "Copy my text"]);
  assert.equal(field(host, "record-edit-body").value, "Ship it on Monday.", "no word typed is lost");
  assert.equal(field(host, "record-edit-body").readOnly, true);
  assert.equal(host.byId("record-edit-save")!.getAttribute("aria-disabled"), "true");
  assert.equal(beforeUnloads(), 1);
  stop();
});

test("a conflict where the titles differ shows both titles", async () => {
  const { host, stop } = await conflicted({ title: "Their title" });

  assert.ok(host.byId("record-edit-conflict")!.textContent.includes("Their title: Their title"));
  assert.ok(host.byId("record-edit-conflict")!.textContent.includes("Your title: Add a rate limit"));
  stop();
});

test("a conflict where only the title differs says the text is the same", async () => {
  const { host, stop } = await conflicted({ title: "Their title", body: "Ship it on Monday." });

  assert.ok(host.byId("record-edit-conflict")!.textContent.includes("The text is the same in both versions. Only the title differs."));
  assert.equal(host.byId("record-edit-conflict")!.find("del").length, 0);
  stop();
});

test("a conflict without their text says they are too long to show and still offers the choices", async () => {
  const { host, stop } = await conflicted({ has_text: false, title: "", body: "" });

  assert.ok(host.byId("record-edit-conflict")!.textContent.includes("Their version is too long or can't be read"));
  assert.ok(host.byId("record-edit-reload"));
  assert.ok(host.byId("record-edit-keep"));
  stop();
});

test("texts too long to compare line by line show as two labelled regions", async () => {
  const theirs = Array.from({ length: 1200 }, (_, i) => `theirs ${i}`).join("\n");
  const mine = Array.from({ length: 1200 }, (_, i) => `mine ${i}`).join("\n");
  const opened = await open(detail(), () => conflictWith({ body: theirs }));
  press(opened.host, "record-edit");
  type(opened.host, "record-edit-body", mine);
  press(opened.host, "record-edit-save");
  await page.settle();

  const regions = opened.host.byId("record-edit-conflict")!.find("pre");

  assert.deepEqual(regions.map((node) => node.getAttribute("aria-label")), ["Their version", "Your text"]);
  assert.equal(regions[0].textContent, theirs);
  assert.equal(regions[1].textContent, mine);
  opened.stop();
});

test("Copy my text puts the title and the text on the clipboard and says so, and when copying is refused it selects the text and says how to copy it", async () => {
  const { host, stop } = await conflicted();

  press(host, "record-edit-copy");
  await page.settle();
  assert.deepEqual(page.copied, ["Add a rate limit\n\nShip it on Monday."]);
  assert.equal(region.textContent, "Copied your text.");
  page.clipboardFails = true;
  let selected = false;
  (field(host, "record-edit-body") as unknown as { select: () => void }).select = () => void (selected = true);
  press(host, "record-edit-copy");
  await page.settle();

  assert.equal(selected, true);
  assert.equal(region.textContent, "Couldn't copy. Your text is selected: press Ctrl or Cmd and C.");
  assert.equal(fake.activeElement, field(host, "record-edit-body"));
  stop();
});

test("Reload their version asks first, Keep my text goes back, and Discard drops the text and shows their version from the engine", async () => {
  const { host, stop, serve } = await conflicted();

  press(host, "record-edit-reload");
  assert.ok(host.byId("record-edit-conflict")!.textContent.includes("Discard your text and show their version?"));
  assert.equal(fake.activeElement, host.byId("record-edit-reload-yes"));
  press(host, "record-edit-reload-no");
  assert.ok(host.byId("record-edit-reload"));
  assert.equal(fake.activeElement, host.byId("record-edit-reload"));
  assert.equal(field(host, "record-edit-body").value, "Ship it on Monday.");
  press(host, "record-edit-reload");
  serve(detail({ body: "Ship it on Wednesday.", base_hash: theirHash }));
  press(host, "record-edit-reload-yes");
  await page.settle();

  assert.equal(editor(host), null);
  assert.ok(host.byId("record-text")!.textContent.includes("Ship it on Wednesday."));
  assert.equal(host.byId("record-saved"), null);
  assert.equal(beforeUnloads(), 0);
  stop();
});

test("Escape inside the reload question means keep my text", async () => {
  const { host, stop } = await conflicted();
  press(host, "record-edit-reload");

  key(host, "record-edit-body", { key: "Escape" });

  assert.ok(host.byId("record-edit-reload"));
  assert.ok(editor(host));
  stop();
});

test("Keep editing returns to the text with Save labelled Save mine over theirs, and that save goes against their hash", async () => {
  let reply: Answer = conflictWith();
  const { host, stop } = await open(detail(), () => reply);
  press(host, "record-edit");
  type(host, "record-edit-body", "Ship it on Monday.");
  press(host, "record-edit-save");
  await page.settle();

  press(host, "record-edit-keep");

  assert.equal(host.byId("record-edit-conflict")!.hidden, true);
  assert.equal(field(host, "record-edit-body").readOnly, false);
  assert.equal(field(host, "record-edit-body").value, "Ship it on Monday.");
  assert.equal(fake.activeElement, field(host, "record-edit-body"));
  assert.equal(host.byId("record-edit-save")!.textContent, "Save mine over theirs");
  assert.ok(host.byId("record-edit-editor") === null && editor(host)!.textContent.includes("Saving replaces their version with your text."));
  type(host, "record-edit-body", "Ship it on Monday, early.");
  reply = { status: 200, body: { accepted: true, result: saved() } };
  press(host, "record-edit-save");
  await page.settle();

  assert.deepEqual(sent().map((command) => command.payload.base_hash), [baseHash, theirHash]);
  assert.equal(editor(host), null);
  assert.equal(region.textContent, "Saved.");
  stop();
});

test("a second conflict after Keep editing shows the newest version", async () => {
  let current: Partial<EditCurrent> = {};
  const { host, stop } = await open(detail(), () => conflictWith(current));
  press(host, "record-edit");
  type(host, "record-edit-body", "Ship it on Monday.");
  press(host, "record-edit-save");
  await page.settle();
  press(host, "record-edit-keep");
  current = { base_hash: "9".repeat(64), body: "Ship it on Thursday." };

  press(host, "record-edit-save");
  await page.settle();

  assert.deepEqual(host.byId("record-edit-conflict")!.find("del").map((node) => node.textContent.trim()), ["removed: Thursday end removed"]);
  stop();
});

test("a refresh of the page while the editor is open leaves the editor, its text and its focus alone, and a changed record shows after it closes", async () => {
  const { host, stop, serve } = await open(detail());
  press(host, "record-edit");
  type(host, "record-edit-body", "Half a sentence");
  const node = editor(host);
  const body = field(host, "record-edit-body");
  serve(detail({ body: "Someone else wrote this.", base_hash: theirHash }));

  await page.refresh();

  assert.equal(editor(host), node, "the same editor, not a copy");
  assert.equal(field(host, "record-edit-body"), body);
  assert.equal(body.value, "Half a sentence");
  assert.equal(fake.activeElement, body);
  press(host, "record-edit-cancel");
  press(host, "record-edit-leave-yes");
  assert.ok(host.byId("record-text")!.textContent.includes("Someone else wrote this."));
  stop();
});

test("the Changes buttons of the History work while the editor is open, and neither the text nor the focus of the editor moves", async () => {
  const { host, stop } = await open(detail());
  page.answers["/api/v1/snapshot/record-diff/"] = () => ({
    status: 200,
    body: { commit: "c".repeat(40), text: `diff --git a/${recordId}.md b/${recordId}.md\n--- a/${recordId}.md\n+++ b/${recordId}.md\n@@ -1,1 +1,1 @@\n-Ship it on Friday.\n+Ship it on Monday.\n`, truncated: false },
  });
  press(host, "record-edit");
  type(host, "record-edit-body", "Half a sentence");
  const node = editor(host);
  const body = field(host, "record-edit-body");

  host.find("button").find((button) => button.className === "changes-open")!.fire("click");
  await page.settle();

  assert.ok(host.byId("record-changes"), "the redline opens beside the History");
  assert.ok(host.byId("record-changes")!.find("ins").length > 0);
  assert.equal(editor(host), node);
  assert.equal(field(host, "record-edit-body"), body);
  assert.equal(body.value, "Half a sentence");
  host.find("button").find((button) => button.className === "changes-open")!.fire("click");
  assert.equal(host.byId("record-changes"), null, "and it closes again");
  assert.equal(body.value, "Half a sentence");
  stop();
});

test("guardLeaving is one guard at a time and its disposer only takes down its own", () => {
  page.reset({});
  const first = guardLeaving(() => false);
  assert.equal(mayLeave("#/x"), false);
  const second = guardLeaving(() => true);
  first();
  assert.equal(mayLeave("#/x"), true, "the second guard is still the active one");
  second();
  assert.equal(mayLeave("#/x"), true);
  assert.equal(page.listeners(page.documentListeners, "click"), 0);
});
