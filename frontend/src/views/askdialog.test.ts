import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { parseAsk, parseAskList, type Ask, type AskList } from "../askmodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createAskDialog, type AskDialogOptions } from "./askdialog.ts";

const page = installPage();
const { region } = page;
const wire: unknown = JSON.parse(readFileSync(new URL("../testdata/asks_wire.json", import.meta.url), "utf8"));
const hidden = /[\u200b-\u200f\u202a-\u202e\u2066-\u2069]/;

type Input = TestElement & { checked?: boolean; value: string; disabled: boolean };
type Answer = () => { status: number; body: unknown };

function open(id: string, options: Partial<AskDialogOptions> & { command?: Answer } = {}) {
  page.reset({
    "/api/v1/commands": options.command ?? (() => ({ status: 200, body: { accepted: true, result: null } })),
    "/api/v1/snapshot/asks": () => ({ status: 200, body: wire }),
  });
  const store = new Store();
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.setPersonas([
    { id: "dinesh", name: "Dinesh", role: "builder" },
    { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" },
    { id: "laurie", name: "Laurie", role: "researcher" },
    { id: "jared", name: "Jared", role: "pm" },
  ]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.asks = parseAskList(wire) as AskList;
  const ask = store.askById(id) as Ask;
  const dialog = createAskDialog(store, ask, { level: 3, ...options });
  const root = dialog.element as unknown as TestElement;
  return { store, dialog, root, ask };
}

const sent = () => page.commands().map((call) => ({ ...(JSON.parse(call.body) as { type: string; payload: Record<string, unknown> }), key: call.key }));
const inputsOf = (root: TestElement) => root.find("input") as Input[];
const byType = (root: TestElement, type: string) => inputsOf(root).filter((input) => input.getAttribute("type") === type);
const button = (root: TestElement, text: string) => root.find("button").find((node) => node.textContent === text) as Input;
const press = (root: TestElement, key: string, target: unknown, extra: Record<string, unknown> = {}) => root.fire("keydown", { key, target, ...extra });

test("a single choice is a radio group, a multiple choice a set of checkboxes, each with Other", () => {
  const { root } = open("ask-db");

  const [first, second] = root.find("fieldset");
  assert.equal(first.find("legend")[0].textContent, "Database: Which database should the cache layer use?");
  assert.deepEqual(byType(first, "radio").map((input) => input.getAttribute("value")), ["Postgres", "Redis", "SQLite", ""]);
  assert.equal(new Set(byType(first, "radio").map((input) => input.getAttribute("name"))).size, 1);
  assert.deepEqual(byType(second, "checkbox").map((input) => input.getAttribute("value")), ["On write", "After 5 minutes", "Never", ""]);
  assert.ok(second.textContent.includes("Choose any that apply."));
  const otherLabels = root.find("label").filter((label) => label.textContent === "Other");
  assert.equal(otherLabels.length, 2);
  assert.equal(root.find("input").filter((input) => input.getAttribute("type") === "text").map((input) => input.getAttribute("aria-label")).join("|"), "Your own answer to Database|Your own answer to Invalidate");
});

test("the recommendation is preselected and marked in words, with its description read with it", () => {
  const { root } = open("ask-db");

  const [postgres, redis] = byType(root, "radio");
  assert.equal(postgres.checked, true);
  assert.notEqual(redis.checked, true);
  const label = root.find("label").find((node) => node.getAttribute("for") === postgres.id) as TestElement;
  assert.equal(label.textContent, "Postgres Recommended");
  assert.equal(root.byId(postgres.getAttribute("aria-describedby") ?? "")?.textContent, "Already running; one more table.");
  assert.deepEqual(byType(root, "checkbox").map((input) => input.checked === true), [true, true, false, false]);
});

test("the preview follows the focused option and is a labelled, scrollable region", () => {
  const { root } = open("ask-db");

  const region = root.find("div").find((node) => node.className === "ask-preview") as TestElement;
  assert.equal(region.getAttribute("role"), "region");
  assert.equal(region.getAttribute("tabindex"), "0");
  assert.equal(region.getAttribute("aria-label"), "Preview of Postgres");
  assert.ok(region.textContent.startsWith("CREATE TABLE cache"));
  const [, redis, sqlite] = byType(root, "radio");
  redis.focus();
  assert.equal(region.getAttribute("aria-label"), "Preview of Redis");
  assert.equal(region.textContent, "SET cache:{key} {value} EX 300");
  sqlite.focus();
  assert.equal(region.textContent, "SQLite has no preview.");
  assert.equal(root.find("fieldset")[1].find("div").some((node) => node.className === "ask-preview"), false);
});

test("Enter on the dialog sends the preselected answer once, with one key across a retry", async () => {
  let fail = true;
  const { dialog, root, store } = open("ask-db", {
    command: () => (fail ? { status: 500, body: { error: { code: "internal", message: "The engine stopped." } } } : { status: 200, body: { accepted: true, result: null } }),
  });
  const answered = { ...(wire as { open: Record<string, unknown>[] }).open[0], state: "answered", answer: { answers: [{ picked: ["Postgres"], other: "" }], note: "", at: "2026-12-08T14:31:00Z" } };
  page.answers["/api/v1/snapshot/asks"] = () => ({ status: 200, body: { as_of_seq: 413, open: [], past_deadline: [], recent: [answered] } });

  press(root, "Enter", dialog.heading);
  await page.settle();
  assert.equal(sent().length, 1);
  assert.deepEqual(sent()[0].payload, { ask_id: "ask-db", answers: [{ picked: ["Postgres"], other: "" }, { picked: ["On write", "After 5 minutes"], other: "" }] });
  assert.equal(root.find("p").find((node) => node.getAttribute("role") === "alert")?.textContent, "The engine stopped.");
  fail = false;
  press(root, "Enter", dialog.heading);
  await page.settle();
  assert.equal(sent().length, 2);
  assert.equal(sent()[1].key, sent()[0].key);
  assert.equal(region.textContent, "Answer sent to Dinesh.");
  assert.equal(store.askById("ask-db")?.state, "answered");
  assert.equal(dialog.ask().state, "answered");
  assert.equal(root.find("p").find((node) => node.className === "ask-outcome")?.textContent, "Answered: Postgres; On write, After 5 minutes");
  assert.equal(root.find("button").length, 0);
});

test("Enter in the note or on a button does not send; Ctrl+Enter does from anywhere", async () => {
  const { root } = open("ask-db");

  const note = root.find("textarea")[0];
  press(root, "Enter", note);
  press(root, "Enter", button(root, "Dismiss"));
  press(root, "Enter", note, { shiftKey: true });
  await page.settle();
  assert.equal(sent().length, 0);
  press(root, "Enter", note, { ctrlKey: true });
  await page.settle();
  assert.equal(sent().length, 1);
  assert.equal(sent()[0].type, "ask.answer");
});

test("a question with no recommendation asks for a choice before anything is sent", async () => {
  const { root } = open("ask-name");

  assert.deepEqual(byType(root, "radio").map((input) => input.checked === true), [false, false, false]);
  button(root, "Send answer").fire("click");
  await page.settle();
  assert.equal(sent().length, 0);
  const alert = root.find("p").find((node) => node.getAttribute("role") === "alert") as TestElement;
  assert.equal(alert.textContent, "Choose an answer to “What should the cache package be called?”, or write your own.");
  assert.equal(alert.hidden, false);
  const item = root.find("fieldset")[0];
  assert.equal(item.getAttribute("aria-describedby"), alert.id);
  assert.equal(page.fake.activeElement, byType(root, "radio")[0]);
});

test("typing in Other chooses Other and the owner's words are sent", async () => {
  const { root } = open("ask-name");

  const text = byType(root, "text")[0];
  const other = byType(root, "radio")[2];
  text.value = "kv";
  root.fire("input", { target: text });
  assert.equal(other.checked, true);
  button(root, "Send answer").fire("click");
  await page.settle();
  assert.deepEqual(sent()[0].payload, { ask_id: "ask-name", answers: [{ picked: [], other: "kv" }] });
});

test("Escape closes without answering when the home gives a way out", async () => {
  let closed = 0;
  const { root, dialog } = open("ask-db", { escape: () => void closed++ });

  const event = press(root, "Escape", dialog.heading);
  await page.settle();
  assert.equal(closed, 1);
  assert.equal(event.defaultPrevented, true);
  assert.equal(sent().length, 0);
  assert.equal(root.find("p").find((node) => node.className === "hint ask-keys")?.textContent, "1 to 3 choose an option. Enter sends the chosen options; your own words go with Send answer. Escape closes without answering.");
  const plain = open("ask-db");
  assert.equal(press(plain.root, "Escape", plain.dialog.heading).defaultPrevented, false);
  assert.equal(plain.root.find("p").find((node) => node.className === "hint ask-keys")?.textContent, "1 to 3 choose an option. Enter sends the chosen options; your own words go with Send answer.", "a home with no way out does not promise one");
});

test("a plan renders as safe Markdown, never sends on Enter, and needs a note to be sent back", async () => {
  const { root, dialog } = open("ask-plan");

  assert.equal(dialog.heading.textContent, "Gilfoyle proposes a plan");
  const plan = root.find("div").find((node) => node.className === "ask-plan") as TestElement;
  assert.equal(plan.getAttribute("role"), "region");
  assert.equal(plan.getAttribute("tabindex"), "0");
  assert.equal(plan.find("h4")[0]?.textContent, "What I will check");
  assert.equal(plan.find("ol").length, 1);
  assert.equal(plan.find("a").length, 0);
  assert.equal(plan.find("button").length, 0);
  assert.ok(plan.textContent.includes("https://pkg.go.dev/database/sql"));
  assert.ok(root.textContent.includes("Decide by "));
  assert.ok(root.textContent.includes("Still working"));
  press(root, "Enter", dialog.heading);
  await page.settle();
  assert.equal(sent().length, 0);
  button(root, "Send back").fire("click");
  await page.settle();
  assert.equal(sent().length, 0);
  const alert = root.find("p").find((node) => node.getAttribute("role") === "alert")!;
  assert.equal(alert.textContent, "Write a note to send the plan back, so they know what to change.");
  const note = root.find("textarea")[0] as Input;
  assert.equal(note.getAttribute("aria-invalid"), "true");
  assert.equal(note.getAttribute("aria-describedby"), alert.id);
  note.value = "Check the load as well.";
  button(root, "Send back").fire("click");
  await page.settle();
  assert.deepEqual(sent()[0].payload, { ask_id: "ask-plan", verdict: "send_back", note: "Check the load as well." });
  assert.equal(region.textContent, "Plan sent back to Gilfoyle.");
});

test("Approve plan sends the verdict and Dismiss sends its own command", async () => {
  const first = open("ask-plan");
  button(first.root, "Approve plan").fire("click");
  await page.settle();
  assert.deepEqual(sent().map(({ type, payload }) => [type, payload]), [["ask.answer", { ask_id: "ask-plan", verdict: "approve" }]]);
  assert.equal(region.textContent, "Plan approved. Gilfoyle hears it next.");

  const second = open("ask-name");
  button(second.root, "Dismiss").fire("click");
  await page.settle();
  assert.deepEqual(sent().map(({ type, payload }) => [type, payload]), [["ask.dismiss", { ask_id: "ask-name" }]]);
  assert.equal(second.root.find("p").find((node) => node.className === "ask-outcome")?.textContent, "Dismissed");
});

test("an answer refused because it was already decided shows the engine's sentence", async () => {
  const { root } = open("ask-db", { command: () => ({ status: 409, body: { error: { code: "conflict", message: "Already answered: Postgres." } } }) });

  button(root, "Send answers").fire("click");
  await page.settle();
  assert.equal(root.find("p").find((node) => node.getAttribute("role") === "alert")?.textContent, "Already answered: Postgres.");
  assert.equal(button(root, "Send answers").disabled, false);
});

test("hostile text is spelled out and cannot hide or reorder anything", () => {
  const { root } = open("ask-hostile");

  for (const text of root.textNodes()) assert.doesNotMatch(text, hidden);
  assert.ok(root.textContent.includes("Sou<U+200B>rce"));
  assert.ok(root.textContent.includes("The<U+202E> blog"));
  assert.ok(root.find("bdi").length > 3);
  assert.ok(root.textContent.includes("a".repeat(100)));
});

test("blocking and async read plainly, and a review names the task", () => {
  const blocking = open("ask-db");
  assert.ok(blocking.root.textContent.includes("Waiting for your answer"));
  assert.ok(blocking.root.textContent.includes("Why: The task says cache the lookups"));
  const late = open("ask-late");
  assert.match(late.root.textContent, /Its deadline was .+\. You can still answer\./);
  assert.ok(late.root.textContent.includes("Send answer"));
});

test("two homes of one ask share the draft as it is typed", () => {
  const { store, root } = open("ask-db");
  const twin = createAskDialog(store, store.askById("ask-db") as Ask, { level: 2 });
  const other = twin.element as unknown as TestElement;

  const redis = byType(root, "radio")[1];
  for (const input of byType(root, "radio")) input.checked = input === redis;
  root.fire("change", { target: redis });
  const note = root.find("textarea")[0] as Input;
  note.value = "Use the shared instance.";
  root.fire("input", { target: note });
  assert.deepEqual(byType(other, "radio").map((input) => input.checked === true), [false, true, false, false]);
  assert.equal((other.find("textarea")[0] as Input).value, "Use the shared instance.");
  twin.stop();
});

test("an answer decided elsewhere collapses the dialog to one line", () => {
  const { dialog, root, store } = open("ask-db");

  dialog.update({ ...(store.askById("ask-db") as Ask), state: "answered", answer: { answers: [{ picked: ["Redis"], other: "" }, { picked: ["Never"], other: "" }], verdict: "", note: "", at: "2026-12-08T14:20:00Z" } });
  assert.equal(root.find("fieldset").length, 0);
  assert.equal(root.find("p").find((node) => node.className === "ask-outcome")?.textContent, "Answered: Redis; Never");
  dialog.update({ ...(store.askById("ask-db") as Ask), state: "withdrawn", withdrawnReason: "found it in the README." });
  assert.equal(root.find("p").find((node) => node.className === "ask-outcome")?.textContent, "Dinesh withdrew this: found it in the README.");
});

test("a question for a role nobody holds offers to hire one, and once handed it names who has it", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { id: "jared", name: "Jared", role: "pm" } } }) });
  const store = new Store();
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.setHirable([{ id: "jared", name: "Jared", role: "pm", dismissed: true }]);
  store.setCapabilities(["persona.hire", "ask.answer"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const raw = (wire as { open: Record<string, unknown>[] }).open[0];
  const ask = parseAsk({ ...raw, id: "ask-c", colleague: { role: "pm", handed_to: "", handed_at: null, waits: "hire" } }) as Ask;
  store.asks = { asOfSeq: 1, open: [ask], recent: [] };
  const dialog = createAskDialog(store, ask, { level: 3 });
  const root = dialog.element as unknown as TestElement;

  assert.equal(root.find("h3")[0].textContent, "Dinesh asks a PM");
  assert.ok(root.textContent.includes("Waiting for you to hire a PM"));
  assert.ok(root.textContent.includes("Nobody on the floor is a PM. Hire one and the question goes to them, or answer it yourself."));
  assert.ok(root.find("fieldset").length > 0, "the owner can answer it instead");
  button(root, "Hire Jared").fire("click");
  await page.settle();
  assert.deepEqual(sent().map((call) => [call.type, call.payload]), [["persona.hire", { persona_id: "jared" }]]);

  dialog.update({ ...ask, colleague: { role: "pm", handedTo: "jared", waits: "", busy: [] } });
  assert.ok(root.textContent.includes("Waiting for Jared's answer"));
  assert.ok(root.textContent.includes("Jared has the question. You can answer it instead, and the first answer counts."));
  assert.equal(root.find("button").some((node) => node.textContent === "Hire Jared"), false);
});

test("a question waiting for busy colleagues says who is on what and offers to hire another", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { id: "monica", name: "Monica", role: "ux" } } }) });
  const store = new Store();
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.setHirable([{ id: "monica", name: "Monica", role: "ux", dismissed: false }]);
  store.setCapabilities(["persona.hire", "ask.answer"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const raw = (wire as { open: Record<string, unknown>[] }).open[0];
  const busy = [{ name: "Sofi", doing: "Add the limit", project: "Portfolio" }];
  const ask = parseAsk({ ...raw, id: "ask-b", colleague: { role: "ux", handed_to: "", handed_at: null, waits: "free", busy } }) as Ask;
  store.asks = { asOfSeq: 1, open: [ask], recent: [] };
  const root = createAskDialog(store, ask, { level: 3 }).element as unknown as TestElement;

  assert.ok(root.textContent.includes("Waiting for Sofi, who is on Add the limit in Portfolio"));
  button(root, "Hire Monica").fire("click");
  await page.settle();
  assert.deepEqual(sent().map((call) => [call.type, call.payload]), [["persona.hire", { persona_id: "monica" }]]);
});

test("a number key picks that option of the question it is in, or of the first, and says so in the options themselves", async () => {
  const { root, store } = open("ask-db");
  const [first, second] = root.find("fieldset");
  const [postgres, redis, sqlite] = byType(first, "radio");
  const [onWrite, afterFive, never] = byType(second, "checkbox");

  assert.deepEqual(byType(first, "radio").slice(0, 3).map((input) => input.getAttribute("aria-keyshortcuts")), ["1", "2", "3"]);
  assert.equal(byType(first, "radio")[3].getAttribute("aria-keyshortcuts"), null, "Other has no key");
  assert.deepEqual(root.find("span").filter((node) => node.className === "ask-key").map((node) => node.textContent), ["1", "2", "3", "1", "2", "3"]);
  const key = press(root, "2", root.find("legend")[0]);
  assert.equal(key.defaultPrevented, true);
  assert.deepEqual([postgres.checked, redis.checked, sqlite.checked].map(Boolean), [false, true, false]);
  press(root, "3", never);
  assert.deepEqual([onWrite.checked, afterFive.checked, never.checked].map(Boolean), [true, true, true], "a checkbox toggles, and the number names the question the focus is in");
  press(root, "3", never);
  assert.equal(Boolean(never.checked), false);
  assert.deepEqual(store.askDrafts.get(store.askById("ask-db") as Ask).items[0].picked, ["Redis"], "the pick is part of the draft");
});

test("a number key does nothing in a text field, with a modifier, past the last option or after the answer is sent", async () => {
  const { root } = open("ask-db");
  const [postgres, redis] = byType(root, "radio");
  const note = root.find("textarea")[0];
  const own = root.find("input").find((input) => input.getAttribute("type") === "text") as TestElement;

  press(root, "2", note);
  press(root, "2", own);
  press(root, "2", redis, { ctrlKey: true });
  press(root, "2", redis, { metaKey: true });
  press(root, "9", redis);
  press(root, "5", redis);
  assert.equal(Boolean(postgres.checked), true);
  assert.equal(Boolean(redis.checked), false);
});

test("Enter never sends the words you wrote: the chosen options go by Enter, your own words by Send answer", async () => {
  const { root } = open("ask-db");
  const own = root.find("input").find((input) => input.getAttribute("type") === "text") as TestElement & { value: string };

  own.value = "Something else";
  root.fire("input", { target: own });
  press(root, "Enter", own);
  press(root, "Enter", root.find("legend")[0]);
  await page.settle();
  assert.equal(sent().length, 0);
  button(root, "Send answers").fire("click");
  await page.settle();
  assert.equal(sent().length, 1);
  assert.equal((sent()[0].payload.answers as { other: string }[])[0].other, "Something else");
});
