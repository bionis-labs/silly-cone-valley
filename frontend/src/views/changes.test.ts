import assert from "node:assert/strict";
import { test } from "node:test";

import type { RecordDetail, RecordDiff, RecordHeader, RecordRevision } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountRecord } from "./records.ts";

const page = installPage();
const { fake, region } = page;

const recordId = "decisions/2026-11-28-rate-limit";
const newest = "c".repeat(40);
const middle = "b".repeat(40);
const first = "a".repeat(40);
const revisions: RecordRevision[] = [
  { commit: newest, at: "2026-11-29T10:00:00Z", author: "owner", subject: "owner: 1 file edited" },
  { commit: middle, at: "2026-11-28T12:30:00Z", author: "erlich", subject: "decision: Plan approved" },
  { commit: first, at: "2026-11-28T12:00:00Z", author: "erlich", subject: "decision: Plan approved" },
];
const header = (over: Partial<RecordHeader> = {}): RecordHeader => ({
  id: recordId, type: "decision", title: "Add a rate limit", author: "erlich", decided_by: "owner", item: "g1", run: "", project: "p", status: "accepted",
  created: "2026-11-28T12:00:00Z", updated: "2026-11-29T10:00:00Z", readable: true, problem: "", untrusted: false, ...over,
});
const detail = (over: Partial<RecordDetail> = {}): RecordDetail => ({
  record: header(), body: "Ship it.", base_hash: "d".repeat(64), editable: true, links: [], backlinks: [], history: revisions, history_problem: "", sources: [], ...over,
});

const editText = `diff --git a/${recordId}.md b/${recordId}.md
--- a/${recordId}.md
+++ b/${recordId}.md
@@ -1,6 +1,6 @@
 ---
 title: "Add a rate limit"
-updated: "2026-11-28T12:00:00Z"
+updated: "2026-11-29T10:00:00Z"
 ---

-Ship it on Friday.
+Ship it on Monday.
`;

const newFileText = `diff --git a/${recordId}.md b/${recordId}.md
new file mode 100644
--- /dev/null
+++ b/${recordId}.md
@@ -0,0 +1,3 @@
+---
+title: "Add a rate limit"
+Ship it on Friday.
`;

const diffPath = (commit: string, id = recordId) => `/api/v1/snapshot/record-diff/${id}?commit=${commit}`;
const diffReply = (commit: string, text: string, truncated = false) => (): { status: number; body: RecordDiff } => ({ status: 200, body: { commit, text, truncated } });

async function open(record: RecordDetail, diffs: Record<string, () => { status: number; body: unknown }>) {
  page.reset({
    ...diffs,
    "/api/v1/snapshot/record/": () => ({ status: 200, body: record }),
  });
  const store = new Store();
  const host = new TestElement("section", fake);
  const stop = mountRecord(host as unknown as HTMLElement, store, record.record.id);
  await page.settle();
  return { host, stop };
}

const openers = (host: TestElement) => host.find("button").filter((node) => node.className === "changes-open");
const panel = (host: TestElement) => host.byId("record-changes");
const diffCalls = () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/record-diff/"));
const marks = (host: TestElement, tag: "ins" | "del") => host.find(tag).map((node) => node.textContent);
const redlineRows = (host: TestElement) => host.find("p").filter((node) => node.className.split(" ").includes("rl"));
const settled = () => page.settle();

test("each revision has a Changes button, closed at first, that a keyboard can use and that names its revision", async () => {
  const { host, stop } = await open(detail(), {});

  const buttons = openers(host);
  assert.equal(buttons.length, 3);
  assert.deepEqual(buttons.map((node) => node.textContent), ["Changes", "Changes", "Changes"]);
  assert.deepEqual(buttons.map((node) => node.getAttribute("type")), ["button", "button", "button"]);
  assert.deepEqual(buttons.map((node) => node.getAttribute("aria-expanded")), ["false", "false", "false"]);
  assert.equal(buttons[0].getAttribute("aria-label"), `Changes in revision ${newest.slice(0, 12)}: owner: 1 file edited`);
  assert.equal(buttons[0].getAttribute("aria-controls"), null);
  assert.equal(panel(host), null);
  assert.equal(diffCalls().length, 0, "nothing is fetched until it is asked for");
  stop();
});

test("Changes asks for that revision of that record, shows the redline with the front matter lines, and marks the button open", async () => {
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, editText) });

  openers(host)[0].fire("click");
  await settled();

  assert.deepEqual(diffCalls().map((call) => call.path), [diffPath(newest)]);
  assert.equal(openers(host)[0].getAttribute("aria-expanded"), "true");
  assert.equal(openers(host)[0].getAttribute("aria-controls"), "record-changes");
  assert.equal(openers(host)[1].getAttribute("aria-expanded"), "false");
  const box = panel(host)!;
  assert.equal(box.getAttribute("role"), "group");
  assert.equal(box.getAttribute("aria-labelledby"), "record-changes-title");
  assert.equal(host.byId("record-changes-title")?.textContent, "Changes in this revision");
  assert.equal(host.byId("diff-mode-redline")?.getAttribute("aria-pressed"), "true", "a Markdown file opens as a redline");
  assert.ok(box.find("h3").some((node) => node.textContent === `${recordId}.md`));
  assert.deepEqual(redlineRows(box).map((node) => node.getAttribute("data-change")), ["none", "none", "changed", "none", "none", "changed"]);
  assert.ok(box.textContent.includes('title: "Add a rate limit"'), "front matter lines are part of the diff");
  assert.ok(box.textContent.includes("updated: "));
  assert.ok(marks(box, "ins").some((text) => text.includes("29T10")));
  assert.ok(marks(box, "del").some((text) => text.includes("Friday")));
  assert.ok(marks(box, "ins").some((text) => text.includes("Monday")));
  assert.equal(region.textContent, "Changes loaded.");
  stop();
});

test("while the changes load the panel says so, and a second click on the button closes it and puts focus back on it", async () => {
  let release: () => void = () => {};
  const gate = new Promise<void>((resolve) => (release = resolve));
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, editText) });
  const answer = (globalThis as { fetch: (path: string, init?: unknown) => Promise<unknown> }).fetch;
  (globalThis as { fetch: unknown }).fetch = async (path: string, init?: unknown) => {
    if (path === diffPath(newest)) await gate;
    return answer(path, init);
  };

  openers(host)[0].fire("click");

  const status = panel(host)!.find("p").find((node) => node.getAttribute("role") === "status");
  assert.equal(status?.textContent, "Loading the changes…");
  assert.equal(fake.activeElement, openers(host)[0], "focus stays on the button that was pressed");
  openers(host)[0].fire("click");
  assert.equal(panel(host), null);
  assert.equal(openers(host)[0].getAttribute("aria-expanded"), "false");
  assert.equal(fake.activeElement, openers(host)[0]);
  release();
  await settled();
  assert.equal(panel(host), null, "an answer that arrives after the panel was closed opens nothing");
  stop();
});

test("Escape inside the panel closes it and puts focus back on the button that opened it", async () => {
  const { host, stop } = await open(detail(), { [diffPath(middle)]: diffReply(middle, editText) });
  openers(host)[1].fire("click");
  await settled();

  host.byId("diff-mode-plain")!.focus();
  panel(host)!.fire("keydown", { key: "Escape", stopPropagation: () => {} });

  assert.equal(panel(host), null);
  assert.equal(fake.activeElement, openers(host)[1]);
  assert.equal(openers(host)[1].getAttribute("aria-expanded"), "false");
  stop();
});

test("the toggle shows the plain diff as text and back, keeps focus on itself and says what is showing", async () => {
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, editText) });
  openers(host)[0].fire("click");
  await settled();

  host.byId("diff-mode-plain")!.fire("click");

  assert.equal(host.byId("diff-mode-plain")?.getAttribute("aria-pressed"), "true");
  const plain = host.find("pre").find((node) => node.getAttribute("aria-label") === "The full diff")!;
  assert.equal(plain.textContent, editText);
  assert.equal(redlineRows(panel(host)!).length, 0);
  assert.equal(fake.activeElement, host.byId("diff-mode-plain"));
  await settled();
  assert.equal(region.textContent, "Showing the plain diff.");
  host.byId("diff-mode-redline")!.fire("click");
  assert.equal(host.byId("diff-mode-redline")?.getAttribute("aria-pressed"), "true");
  assert.equal(fake.activeElement, host.byId("diff-mode-redline"));
  assert.equal(diffCalls().length, 1, "the toggle never asks the engine again");
  stop();
});

test("a failed request says so in an alert, offers Try again, and Try again asks once more and shows the changes", async () => {
  let answers = 0;
  const { host, stop } = await open(detail(), {
    [diffPath(newest)]: () => (++answers === 1 ? { status: 500, body: { error: { code: "internal", message: "no" } } } : { status: 200, body: { commit: newest, text: editText, truncated: false } }),
  });

  openers(host)[0].fire("click");
  await settled();

  const alert = panel(host)!.find("p").find((node) => node.getAttribute("role") === "alert");
  assert.equal(alert?.textContent, "The changes could not be loaded. Try again.");
  assert.equal(openers(host)[0].getAttribute("aria-expanded"), "true");
  host.byId("changes-retry")!.fire("click");
  assert.equal(fake.activeElement, panel(host), "focus moves to the panel, since the button it was on is gone");
  assert.equal(panel(host)!.find("p").some((node) => node.getAttribute("role") === "status"), true);
  await settled();
  assert.equal(diffCalls().length, 2);
  assert.equal(host.byId("changes-retry"), null);
  assert.ok(marks(panel(host)!, "ins").some((text) => text.includes("Monday")));
  stop();
});

test("when git is busy the page says so and a missing revision says to reload", async () => {
  const { host, stop } = await open(detail(), {
    [diffPath(newest)]: () => ({ status: 409, body: { error: { code: "conflict", message: "the state changed, reload and try again" } } }),
    [diffPath(middle)]: () => ({ status: 404, body: { error: { code: "not_found", message: "no" } } }),
  });

  openers(host)[0].fire("click");
  await settled();
  assert.equal(panel(host)!.find("p").find((node) => node.getAttribute("role") === "alert")?.textContent, "Git is busy right now. Try again in a moment.");
  openers(host)[1].fire("click");
  await settled();
  assert.equal(panel(host)!.find("p").find((node) => node.getAttribute("role") === "alert")?.textContent, "This revision is no longer in the history of the record. Reload the page.");
  stop();
});

test("the first revision shows the whole file as a new file", async () => {
  const { host, stop } = await open(detail(), { [diffPath(first)]: diffReply(first, newFileText) });

  openers(host)[2].fire("click");
  await settled();

  const box = panel(host)!;
  assert.ok(box.textContent.includes("New file"));
  assert.equal(redlineRows(box).length, 3);
  assert.equal(marks(box, "ins").length + marks(box, "del").length, 0, "a new file is shown as it is, with nothing struck through");
  assert.equal(host.byId("diff-mode-redline")?.getAttribute("aria-pressed"), "true");
  stop();
});

test("a cut diff says it was cut and where to read the rest", async () => {
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, editText, true) });

  openers(host)[0].fire("click");
  await settled();

  assert.ok(panel(host)!.textContent.includes("The changes are cut here because they are long. Use git in the vault folder to read the rest."));
  stop();
});

test("a diff with no changed lines says the revision may only have moved the file", async () => {
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, "") });

  openers(host)[0].fire("click");
  await settled();

  assert.ok(panel(host)!.textContent.includes("This revision changed no lines of the text. It may only have moved the file."));
  assert.equal(host.byId("diff-mode-redline"), null, "no toggle for nothing");
  stop();
});

test("a diff too long for a redline says so and shows the plain diff", async () => {
  const lines = Array.from({ length: 5200 }, (_, at) => `+line ${at}`).join("\n");
  const text = `diff --git a/${recordId}.md b/${recordId}.md\n--- a/${recordId}.md\n+++ b/${recordId}.md\n@@ -1,1 +1,5201 @@\n kept\n${lines}\n`;
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, text) });

  openers(host)[0].fire("click");
  await settled();

  assert.ok(panel(host)!.textContent.includes("This change is too long to show as a redline."));
  assert.equal(host.find("pre").filter((node) => node.getAttribute("aria-label") === "The full diff").length, 1);
  assert.equal(redlineRows(panel(host)!).length, 0);
  stop();
});

test("a revision that was opened once is not asked for again, and only one revision is open at a time", async () => {
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, editText), [diffPath(middle)]: diffReply(middle, newFileText) });

  openers(host)[0].fire("click");
  await settled();
  openers(host)[1].fire("click");
  await settled();

  assert.equal(host.find("div").filter((node) => node.id === "record-changes").length, 1);
  assert.deepEqual(openers(host).map((node) => node.getAttribute("aria-expanded")), ["false", "true", "false"]);
  openers(host)[0].fire("click");
  assert.ok(marks(panel(host)!, "ins").some((text) => text.includes("Monday")), "the first one is back at once");
  assert.equal(diffCalls().length, 2);
  stop();
});

test("an answer for a revision that is no longer the open one is dropped, and the open one keeps loading until its own answer comes", async () => {
  const gates: Record<string, () => void> = {};
  const held = (commit: string) => new Promise<void>((resolve) => (gates[commit] = resolve));
  const waits = { [newest]: held(newest), [middle]: held(middle) };
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, editText), [diffPath(middle)]: diffReply(middle, newFileText) });
  const answer = (globalThis as { fetch: (path: string, init?: unknown) => Promise<unknown> }).fetch;
  (globalThis as { fetch: unknown }).fetch = async (path: string, init?: unknown) => {
    for (const commit of [newest, middle]) if (path === diffPath(commit)) await waits[commit];
    return answer(path, init);
  };

  openers(host)[0].fire("click");
  openers(host)[1].fire("click");
  gates[newest]();
  await settled();

  assert.deepEqual(openers(host).map((node) => node.getAttribute("aria-expanded")), ["false", "true", "false"]);
  assert.equal(panel(host)!.find("p").some((node) => node.getAttribute("role") === "status"), true, "the slow first answer did not finish the second");
  assert.equal(panel(host)!.find("p").some((node) => node.getAttribute("role") === "alert"), false);
  gates[middle]();
  await settled();
  assert.ok(panel(host)!.textContent.includes("New file"), "the panel shows the second revision, not the first");
  stop();
});

test("a revision that drops out of the history on a refresh closes its panel", async () => {
  const { host, stop } = await open(detail(), { [diffPath(first)]: diffReply(first, newFileText) });
  openers(host)[2].fire("click");
  await settled();
  assert.ok(panel(host));

  page.answers["/api/v1/snapshot/record/"] = () => ({ status: 200, body: detail({ history: revisions.slice(0, 2) }) });
  await page.refresh();

  assert.equal(panel(host), null);
  assert.equal(openers(host).length, 2);
  stop();
});

test("a research record's diff stays text: markup, links and direction marks never act, in the redline or the plain diff", async () => {
  const research = "research/2026-11-28-comparison";
  const hostile = `diff --git a/${research}.md b/${research}.md
--- a/${research}.md
+++ b/${research}.md
@@ -1,2 +1,2 @@
-- c1 (observed: s1): see [x](https://old.example)
+- c1 (observed: s1): see [x](https://evil.example) <img src=x onerror=alert(1)> <script>alert(1)</script> [[decisions/x]] ‮evil⁦
 kept
`;
  const record = detail({ record: header({ id: research, type: "research", untrusted: true, author: "laurie" }), history: revisions });
  const { host, stop } = await open(record, { [diffPath(newest, research)]: diffReply(newest, hostile) });

  openers(host)[0].fire("click");
  await settled();

  const box = panel(host)!;
  for (const tag of ["a", "img", "script"]) assert.equal(box.find(tag).length, 0, tag);
  assert.ok(box.textContent.includes("<img src=x onerror=alert(1)>"));
  assert.ok(box.textContent.includes("<script>alert(1)</script>"));
  assert.ok(!box.textContent.includes("‮") && !box.textContent.includes("⁦"), "direction marks are replaced");
  host.byId("diff-mode-plain")!.fire("click");
  const plain = panel(host)!.find("pre").find((node) => node.getAttribute("aria-label") === "The full diff")!;
  assert.equal(plain.find("a").length + plain.find("img").length + plain.find("script").length, 0);
  assert.ok(plain.textContent.includes("[x](https://evil.example) <img src=x onerror=alert(1)> <script>alert(1)</script> [[decisions/x]]"));
  assert.ok(!plain.textContent.includes("‮"));
  stop();
});

test("a note's diff keeps its text exactly as written", async () => {
  const text = `diff --git a/${recordId}.md b/${recordId}.md\n--- a/${recordId}.md\n+++ b/${recordId}.md\n@@ -1 +1 @@\n-old\n+new ‮ kept\n`;
  const { host, stop } = await open(detail(), { [diffPath(newest)]: diffReply(newest, text) });

  openers(host)[0].fire("click");
  await settled();
  host.byId("diff-mode-plain")!.fire("click");

  assert.equal(panel(host)!.find("pre").find((node) => node.getAttribute("aria-label") === "The full diff")!.textContent, text);
  stop();
});

test("a record whose history could not be read has no Changes button", async () => {
  const { host, stop } = await open(detail({ history: [], history_problem: "the history could not be read" }), {});

  assert.equal(openers(host).length, 0);
  stop();
});
