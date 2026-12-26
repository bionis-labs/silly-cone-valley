import assert from "node:assert/strict";
import { test } from "node:test";

import type { Review, Task, TaskPage } from "../api.ts";
import { Store } from "../store.ts";
import { task as blankTask } from "../testing/floorkit.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMobileTask } from "./mobiletask.ts";
import { mountTask } from "./task.ts";

const page = installPage();

const commit = "d".repeat(40);
const diff = `diff --git "a/docs/caf\\303\\251 notes.md" "b/docs/caf\\303\\251 notes.md"
--- "a/docs/caf\\303\\251 notes.md"
+++ "b/docs/caf\\303\\251 notes.md"
@@ -1,3 +1,3 @@
 # Guide
-The quick brown fox jumps.
+The quick red fox jumps.
 Same.
diff --git a/gone.ts b/gone.ts
deleted file mode 100644
--- a/gone.ts
+++ /dev/null
@@ -1 +0,0 @@
-const gone = 1;
`;

const review: Review = { commit, files: [{ path: "docs/café notes.md", kind: "modified", added: 1, removed: 1 }], text: diff, truncated: false };

const memory = new Map<string, string>();
Object.defineProperty(globalThis, "localStorage", { configurable: true, value: { getItem: (key: string) => memory.get(key) ?? null, setItem: (key: string, value: string) => {
  if (full) throw new Error("QuotaExceededError");
  memory.set(key, value);
}, removeItem: (key: string) => void memory.delete(key) } });
let full = false;

const verified = (extra: Partial<Task> = {}) => blankTask("task-1", { state: "verified", commit, persona_id: "dinesh", comments_to: "task", kind: "code", ...extra });

function answers(task: Task, shown: Review = review, command?: () => { status: number; body: unknown }) {
  const body: TaskPage = { task, receipts: [], events: [], next_after: 0, more: false };
  return {
    "/api/v1/commands": command ?? (() => ({ status: 200, body: { result: { outcome: "task", task_id: "task-1", goal_id: "" } } })),
    "/api/v1/snapshot/task/task-1/review": () => ({ status: 200, body: structuredClone(shown) }),
    "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }),
  };
}

async function desk(task: Task = verified(), command?: () => { status: number; body: unknown }) {
  page.reset(answers(task, review, command));
  const host = new TestElement("section", page.fake);
  page.body.append(host);
  const store = new Store();
  const stop = mountTask(host as unknown as HTMLElement, store, "task-1");
  await page.settle();
  return { host, stop, store };
}

const lines = (host: TestElement) => host.find("*").filter((node) => node.getAttribute("data-comment-line") !== null);
const lineNamed = (host: TestElement, start: string) => lines(host).find((node) => node.getAttribute("aria-label")!.startsWith(start))!;
const fields = (host: TestElement) => host.find("textarea");
const press = (node: TestElement, key: string, extra: Record<string, unknown> = {}) => node.fire("keydown", { key, ...extra });
const button = (host: TestElement, label: string) => host.find("button").find((node) => node.textContent === label && node.checkVisibility())!;
const type = (field: TestElement, text: string) => {
  field.value = text;
  field.fire("input");
};
const comment = (host: TestElement, start: string, text: string) => {
  press(lineNamed(host, start), "Enter");
  const field = fields(host).at(-1)!;
  type(field, text);
  press(field, "Enter", { metaKey: true });
};
const sent = () => page.commands().map((call) => JSON.parse(call.body));
const saved = (host: TestElement) => host.find("p").filter((node) => node.className === "lc-text").map((node) => node.textContent);
const count = (host: TestElement) => host.find("p").filter((node) => node.className === "lc-count" && node.checkVisibility()).map((node) => node.textContent);

test("a task that takes no comments has no pickable line and no bar", async () => {
  memory.clear();
  const { host, stop } = await desk(verified({ comments_to: "" }));
  assert.equal(lines(host).length, 0);
  assert.equal(button(host, "Send comments"), undefined);
  assert.equal(host.find("pre")[0]!.getAttribute("tabindex"), "0");
  stop();
});

test("the diff is one tab stop, arrows move between lines and Escape gives the focus back to the line", async () => {
  memory.clear();
  const { host, stop } = await desk();
  const all = lines(host);
  assert.deepEqual(all.map((node) => node.getAttribute("tabindex")), ["0", "-1", "-1", "-1", "-1"]);
  assert.equal(host.find("pre")[0]!.getAttribute("tabindex"), "-1");
  all[0]!.focus();
  assert.ok(press(all[0]!, "ArrowDown").defaultPrevented);
  assert.equal(page.fake.activeElement, all[1]);
  assert.deepEqual([all[0]!.getAttribute("tabindex"), all[1]!.getAttribute("tabindex")], ["-1", "0"]);
  press(all[1]!, "Enter");
  assert.equal(page.fake.activeElement, fields(host)[0]);
  press(fields(host)[0]!, "Escape");
  assert.equal(fields(host).length, 0);
  assert.equal(page.fake.activeElement, all[1]);
  stop();
});

test("comments send the path unquoted, the side, the line and the quoted line, and leave the browser", async () => {
  memory.clear();
  const { host, stop } = await desk();
  comment(host, "Comment on line 2", "Name the colour.");
  comment(host, "Comment on old line 1,", "Keep this.");
  assert.deepEqual(saved(host), ["Name the colour.", "Keep this."]);
  assert.deepEqual(count(host), ["2 comments to dinesh"]);
  assert.ok(button(host, "Send comments"));
  button(host, "Send comments").click();
  await page.settle();
  assert.deepEqual(sent(), [
    {
      type: "task.comment",
      payload: {
        task_id: "task-1",
        commit,
        comments: [
          { path: "docs/café notes.md", side: "new", line: 2, quote: "The quick red fox jumps.", text: "Name the colour." },
          { path: "gone.ts", side: "old", line: 1, quote: "const gone = 1;", text: "Keep this." },
        ],
      },
    },
  ]);
  assert.deepEqual(saved(host), []);
  assert.equal(memory.get("scv.linecomments.task-1"), undefined);
  stop();
});

const key = "scv.linecomments.task-1";
const stored = () => JSON.parse(memory.get(key) ?? "{}")[commit] ?? [];
const other = (line: number, text: string) => ({ path: "docs/café notes.md", side: "new", line, quote: "", text });
const emit = async (store: Store) => {
  store.ingest({ seq: 9, type: "task.verified", v: 1, at: "2026-12-24T10:00:00Z", data: { task_id: "task-1" } } as never);
  await new Promise((resolve) => setTimeout(resolve, 20));
  await page.settle();
};
const again = async () => {
  const host = new TestElement("section", page.fake);
  page.body.append(host);
  const stop = mountTask(host as unknown as HTMLElement, new Store(), "task-1");
  await page.settle();
  return { host, stop };
};
const reset = () => {
  memory.clear();
  full = false;
};
const alerts = (host: TestElement) => host.find("p").filter((node) => node.getAttribute("role") === "alert" && node.checkVisibility()).map((node) => node.textContent);

test("a store event in the middle of typing repaints the page and keeps the field, its text and the focus", async () => {
  reset();
  const first = await desk();
  press(lineNamed(first.host, "Comment on line 2"), "Enter");
  const field = fields(first.host)[0]!;
  type(field, "Half a thought");
  field.focus();
  const cuts = field.cuts;
  page.answers = answers(verified({ title: "Renamed by someone" }));
  const before = page.calls.length;
  await emit(first.store);
  assert.ok(page.calls.length > before);
  assert.match(first.host.textContent, /Renamed by someone/);
  assert.equal(fields(first.host)[0], field);
  assert.equal(field.value, "Half a thought");
  assert.equal(field.cuts, cuts);
  assert.equal(page.fake.activeElement, field);
  press(field, "Enter", { ctrlKey: true });
  first.stop();
  const later = await desk();
  assert.deepEqual(saved(later.host), ["Half a thought"]);
  later.stop();
});

test("an open editor shows the last typing after the view changed and back", async () => {
  reset();
  const { host, stop } = await desk();
  press(lineNamed(host, "Comment on line 2"), "Enter");
  type(fields(host)[0]!, "one");
  button(host, "Redline").click();
  type(fields(host)[0]!, "one and two");
  button(host, "Plain diff").click();
  assert.equal(fields(host)[0]!.value, "one and two");
  press(fields(host)[0]!, "Escape");
  press(lineNamed(host, "Comment on line 2"), "Enter");
  type(fields(host)[0]!, "fresh");
  button(host, "Redline").click();
  assert.equal(fields(host)[0]!.value, "fresh");
  stop();
});

test("comments written by another window are kept, shown on its storage event, and an open editor is left alone", async () => {
  reset();
  const { host, stop } = await desk();
  comment(host, "Comment on line 2", "mine");
  memory.set(key, JSON.stringify({ [commit]: [...stored(), other(1, "theirs")] }));
  comment(host, "Comment on line 3", "mine too");
  assert.deepEqual(stored().map((c: { text: string }) => c.text), ["mine", "theirs", "mine too"]);
  press(lineNamed(host, "Comment on old line 2"), "Enter");
  const field = fields(host)[0]!;
  type(field, "typing");
  memory.set(key, JSON.stringify({ [commit]: [...stored(), other(9, "later")] }));
  page.fireWindow("storage");
  assert.equal(count(host)[0], "4 comments to dinesh");
  assert.equal(fields(host)[0], field);
  assert.equal(field.value, "typing");
  stop();
});

test("Send stays disabled while sending, and leaving and returning loses no newer comment and brings back no sent one", async () => {
  reset();
  const first = await desk();
  comment(first.host, "Comment on line 2", "sent one");
  let release = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));
  button(first.host, "Send comment").click();
  const send = first.host.find("button").find((node) => node.id === "line-comments-send")!;
  assert.equal(send.disabled, true);
  send.click();
  first.stop();
  first.host.remove();
  const second = await again();
  comment(second.host, "Comment on line 3", "newer");
  release();
  await page.settle();
  assert.equal(page.commands().length, 1);
  assert.deepEqual(saved(second.host), ["newer"]);
  assert.deepEqual(stored().map((c: { text: string }) => c.text), ["newer"]);
  second.stop();
});

test("an open editor's typed text survives leaving the page and shows with the older ones after a new commit", async () => {
  reset();
  const first = await desk();
  press(lineNamed(first.host, "Comment on line 2"), "Enter");
  type(fields(first.host)[0]!, "not added yet");
  first.stop();
  const second = await desk();
  assert.equal(fields(second.host)[0]!.value, "not added yet");
  assert.equal(count(second.host).length, 0);
  page.answers = answers(verified({ commit: "e".repeat(40) }), { ...review, commit: "e".repeat(40) });
  await emit(second.store);
  assert.equal(fields(second.host).length, 0);
  assert.equal(count(second.host)[0], "1 comment on an older commit");
  const older = second.host.find("ul").find((node) => node.className === "sent-comments")!;
  assert.deepEqual(older.find("span").map((node) => node.textContent), ["docs/café notes.md line 2", "not added yet"]);
  assert.equal(older.find("code")[0]!.textContent, "The quick red fox jumps.");
  second.stop();
});

test("Add on an empty field says why, and a comment or a count over the limit is refused with the number", async () => {
  reset();
  const { host, stop } = await desk();
  press(lineNamed(host, "Comment on line 2"), "Enter");
  const field = fields(host)[0]!;
  assert.equal(field.getAttribute("maxlength"), null);
  button(host, "Add comment").click();
  assert.deepEqual(alerts(host), ["Write a comment first."]);
  assert.equal(field.getAttribute("aria-invalid"), "true");
  assert.equal(host.find("p").find((node) => node.id === field.getAttribute("aria-describedby"))?.textContent, "Write a comment first.");
  type(field, "x".repeat(4001));
  assert.deepEqual(alerts(host), ["A comment takes 4000 characters at most. This one has 4001."]);
  button(host, "Add comment").click();
  assert.equal(saved(host).length, 0);
  type(field, "\u{1F600}".repeat(4000));
  assert.deepEqual(alerts(host), []);
  press(field, "Escape");
  memory.set(key, JSON.stringify({ [commit]: Array.from({ length: 50 }, (_, i) => other(100 + i, `n${i}`)) }));
  press(lineNamed(host, "Comment on line 2"), "Enter");
  type(fields(host)[0]!, "one too many");
  button(host, "Add comment").click();
  assert.deepEqual(alerts(host), ["One send takes 50 comments at most."]);
  assert.equal(stored().filter((c: { text: string }) => c.text !== "").length, 50);
  stop();
});

test("when the browser refuses a write the comments stay, also after leaving, and no key is left when none remain", async () => {
  reset();
  full = true;
  const first = await desk();
  comment(first.host, "Comment on line 2", "kept in memory");
  assert.deepEqual(saved(first.host), ["kept in memory"]);
  assert.equal(memory.has(key), false);
  first.stop();
  const second = await desk();
  assert.deepEqual(saved(second.host), ["kept in memory"]);
  full = false;
  button(second.host, "Remove").click();
  assert.equal(memory.has(key), false);
  assert.deepEqual(saved(second.host), []);
  second.stop();
});

test("Home, End and Space move and open, and a goal outcome links to the goal", async () => {
  reset();
  const shelf = new TestElement("div", page.fake);
  shelf.setAttribute("id", "toasts");
  const { host, stop } = await desk(verified(), () => ({ status: 200, body: { result: { outcome: "pull_request", task_id: "", goal_id: "g1" } } }));
  page.body.append(shelf);
  const all = lines(host);
  all[0]!.focus();
  press(all[0]!, "End");
  assert.equal(page.fake.activeElement, all.at(-1));
  press(all.at(-1)!, "Home");
  assert.equal(page.fake.activeElement, all[0]);
  assert.ok(press(all[0]!, " ").defaultPrevented);
  type(fields(host)[0]!, "go");
  press(fields(host)[0]!, "Enter", { metaKey: true });
  button(host, "Send comment").click();
  await page.settle();
  shelf.find("button").find((node) => node.textContent === "Open the goal")!.click();
  assert.equal(window.location.hash, "#/goals/g1");
  stop();
});

test("each line is named by what happened to it, its file and its text, both texts for a changed row", async () => {
  reset();
  const { host, stop } = await desk();
  const names = () => lines(host).map((node) => node.getAttribute("aria-label"));
  assert.deepEqual(names(), [
    "Comment on line 1, unchanged in docs/café notes.md: # Guide",
    "Comment on old line 2, removed in docs/café notes.md: The quick brown fox jumps.",
    "Comment on line 2, added in docs/café notes.md: The quick red fox jumps.",
    "Comment on line 3, unchanged in docs/café notes.md: Same.",
    "Comment on old line 1, removed in gone.ts: const gone = 1;",
  ]);
  button(host, "Redline").click();
  assert.ok(names().includes("Comment on line 2, changed in docs/café notes.md. Old: “The quick brown fox jumps.” New: “The quick red fox jumps.”"));
  stop();
});

test("a comment made in the plain diff shows in the redline, the removed line's under the changed row", async () => {
  memory.clear();
  const { host, stop } = await desk();
  comment(host, "Comment on line 2", "on the new");
  comment(host, "Comment on old line 2", "on the old");
  button(host, "Redline").click();
  assert.deepEqual(saved(host), ["on the new", "on the old"]);
  stop();
});

test("a refusal shows the engine's sentence on the bar and keeps the drafts", async () => {
  memory.clear();
  const sentence = "the builder is working on this task now, so send the comments when it hands in";
  const { host, stop } = await desk(verified(), () => ({ status: 409, body: { error: { code: "conflict", message: sentence } } }));
  comment(host, "Comment on line 2", "Name the colour.");
  button(host, "Send comment").click();
  await page.settle();
  assert.equal(host.find("p").find((node) => node.getAttribute("role") === "alert" && node.textContent === "The builder is working on this task now, so send the comments when it hands in.")?.hidden, false);
  assert.deepEqual(saved(host), ["Name the colour."]);
  stop();
});

test("Edit keeps the text, Remove drops it and Discard asks when there is more than one", async () => {
  memory.clear();
  const { host, stop } = await desk();
  comment(host, "Comment on line 2", "first");
  button(host, "Edit").click();
  assert.equal(fields(host)[0]!.value, "first");
  type(fields(host)[0]!, "better");
  button(host, "Save comment").click();
  assert.deepEqual(saved(host), ["better"]);
  comment(host, "Comment on line 3", "second");
  button(host, "Discard").click();
  button(page.body, "Keep comments").click();
  assert.equal(saved(host).length, 2);
  button(host, "Discard").click();
  button(page.body, "Discard comments").click();
  await page.settle();
  assert.equal(saved(host).length, 0);
  comment(host, "Comment on line 2", "third");
  assert.ok(button(host, "Send comment"));
  const remove = button(host, "Remove");
  assert.equal(remove.className, "quiet lc-remove");
  assert.equal(remove.getAttribute("aria-label"), "Remove comment on docs/café notes.md line 2");
  remove.click();
  assert.equal(saved(host).length, 0);
  stop();
});

test("comments of an older commit show as one line that can be discarded", async () => {
  memory.clear();
  memory.set("scv.linecomments.task-1", JSON.stringify({ ["c".repeat(40)]: [{ path: "a", side: "new", line: 1, quote: "", text: "old" }] }));
  const { host, stop } = await desk();
  assert.equal(count(host)[0], "1 comment on an older commit");
  host.byId("line-comments-discard-older")!.click();
  assert.equal(memory.get("scv.linecomments.task-1"), undefined);
  stop();
});

test("on the phone a tap picks the line, there is no add button, and a second tap closes an empty editor", async () => {
  memory.clear();
  page.reset(answers(verified()));
  const store = new Store();
  store.load(deskOf([]), null, { board: boardOf([verified()]), usage: {} as never, goals: [] });
  const screen = createMobileTask(store, "task-1");
  const host = screen.node as unknown as TestElement;
  page.body.append(host);
  screen.render();
  await page.settle();
  const line = lineNamed(host, "Comment on line 2");
  assert.equal(line.getAttribute("data-comment-line"), "tap");
  assert.equal(host.find("span").filter((node) => node.className === "lc-add").length, 0);
  line.click();
  assert.equal(fields(host).length, 1);
  line.click();
  assert.equal(fields(host).length, 0);
  line.click();
  type(fields(host)[0]!, "typed");
  screen.render();
  line.click();
  assert.equal(fields(host)[0]!.value, "typed");
  press(fields(host)[0]!, "Escape");
  (window as unknown as { getSelection: () => { isCollapsed: boolean } }).getSelection = () => ({ isCollapsed: false });
  line.click();
  assert.equal(fields(host).length, 0);
  screen.stop();
});
