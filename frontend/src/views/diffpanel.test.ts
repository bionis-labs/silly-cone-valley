import assert from "node:assert/strict";
import { test } from "node:test";

import type { Review, Task, TaskPage } from "../api.ts";
import { Store } from "../store.ts";
import { task as blankTask } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountTask } from "./task.ts";

const page = installPage();

const guide = `diff --git a/docs/guide.md b/docs/guide.md
--- a/docs/guide.md
+++ b/docs/guide.md
@@ -1,4 +1,4 @@
 # Guide
-The quick brown fox jumps.
+The quick red fox jumps.

-Gone line for good.
+Fresh start.
`;

const guideReview = (extra: Partial<Review> = {}): Review => ({ commit: "d".repeat(40), files: [{ path: "docs/guide.md", kind: "modified", added: 2, removed: 2 }], text: guide, truncated: false, ...extra });

async function open(task: Task, review: Review) {
  const body: TaskPage = { task, receipts: [], events: [], next_after: 0, more: false };
  page.reset({ "/api/v1/snapshot/task/task-1/review": () => ({ status: 200, body: review }), "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
  const host = new TestElement("section", page.fake);
  const stop = mountTask(host as unknown as HTMLElement, new Store(), "task-1");
  await page.settle();
  return { host, stop };
}

const documentTask = () => blankTask("task-1", { goal_id: "g1", kind: "document", state: "done", commit: "d".repeat(40) });
const codeTask = () => blankTask("task-1", { goal_id: "g1", kind: "code", state: "done", commit: "d".repeat(40) });
const pressed = (host: TestElement, id: string) => host.byId(id)?.getAttribute("aria-pressed");
const diffBlock = (host: TestElement) => host.find("pre").find((node) => node.getAttribute("aria-label") === "The full diff");
const marks = (host: TestElement, tag: "ins" | "del") => host.find(tag).map((node) => node.textContent);

test("a document task opens as a redline, with the redline button pressed and no plain diff on the page", async () => {
  const { host, stop } = await open(documentTask(), guideReview());

  assert.equal(pressed(host, "diff-mode-redline"), "true");
  assert.equal(pressed(host, "diff-mode-plain"), "false");
  assert.equal(diffBlock(host), undefined);
  assert.ok(host.find("h3").some((node) => node.textContent === "docs/guide.md"));
  stop();
});

test("the redline shows the words that changed inside a line, each with a hidden label that says added or removed", async () => {
  const { host, stop } = await open(documentTask(), guideReview());

  assert.deepEqual(marks(host, "ins").slice(0, 1), [" added: red end added "]);
  assert.deepEqual(marks(host, "del").slice(0, 1), [" removed: brown end removed "]);
  const hidden = host.find("span").filter((node) => node.className === "visually-hidden").map((node) => node.textContent);
  assert.ok(hidden.includes(" added: ") && hidden.includes(" end added ") && hidden.includes(" removed: ") && hidden.includes(" end removed "));
  stop();
});

test("a changed line carries a data-change that the stylesheet turns into a bar, and an unchanged line has none", async () => {
  const { host, stop } = await open(documentTask(), guideReview());

  const rows = host.find("p").filter((node) => node.className.split(" ").includes("rl"));
  assert.deepEqual(rows.map((node) => node.getAttribute("data-change")), ["none", "changed", "none", "removed", "added"]);
  stop();
});

test("a code task opens as the plain diff, with the plain button pressed", async () => {
  const { host, stop } = await open(codeTask(), { ...guideReview(), files: [{ path: "main.go", kind: "modified", added: 1, removed: 1 }] });

  assert.equal(pressed(host, "diff-mode-plain"), "true");
  assert.equal(diffBlock(host)?.textContent, guide);
  assert.equal(host.find("ins").length, 0);
  stop();
});

test("a code task that changed only Markdown still opens as the plain diff, because the kind decides, and can be switched to the redline", async () => {
  const { host, stop } = await open(codeTask(), guideReview());

  assert.equal(pressed(host, "diff-mode-plain"), "true");
  assert.equal(host.find("ins").length, 0);
  host.byId("diff-mode-redline")!.fire("click");
  await page.settle();
  assert.equal(pressed(host, "diff-mode-redline"), "true");
  assert.ok(host.find("ins").length > 0);
  stop();
});

test("pressing Plain diff swaps the redline for the diff, announces it, and pressing Redline brings it back", async () => {
  const { host, stop } = await open(documentTask(), guideReview());

  host.byId("diff-mode-plain")!.fire("click");
  await page.settle();
  assert.equal(pressed(host, "diff-mode-plain"), "true");
  assert.equal(diffBlock(host)?.textContent, guide);
  assert.equal(host.find("ins").length, 0);
  assert.equal(page.region.textContent, "Showing the plain diff.");

  host.byId("diff-mode-redline")!.fire("click");
  await page.settle();
  assert.equal(pressed(host, "diff-mode-redline"), "true");
  assert.equal(diffBlock(host), undefined);
  assert.equal(page.region.textContent, "Showing the redline.");
  stop();
});

test("the two buttons sit in a labelled group and are real buttons", async () => {
  const { host, stop } = await open(documentTask(), guideReview());

  const group = host.find("div").find((node) => node.className === "diff-switch")!;
  assert.equal(group.getAttribute("role"), "group");
  assert.equal(group.getAttribute("aria-label"), "Show the change as");
  assert.deepEqual(group.find("button").map((node) => [node.textContent, node.getAttribute("type")]), [["Redline", "button"], ["Plain diff", "button"]]);
  stop();
});

test("diff text that looks like markup is shown as text and never becomes an element", async () => {
  const hostile = "diff --git a/x.md b/x.md\n--- a/x.md\n+++ b/x.md\n@@ -1 +1,2 @@\n-<script>alert(1)</script>\n+nothing in common\n+<img src=x onerror=alert(1)> new\n";
  const { host, stop } = await open(documentTask(), guideReview({ text: hostile, files: [{ path: "x.md", kind: "modified", added: 1, removed: 1 }] }));

  assert.equal(host.find("img").length, 0);
  assert.equal(host.find("script").length, 0);
  assert.ok(host.textContent.includes("<img src=x onerror=alert(1)>"));
  stop();
});

test("a truncated diff keeps its note in the redline", async () => {
  const { host, stop } = await open(documentTask(), guideReview({ truncated: true }));

  assert.ok(host.textContent.includes("The diff is cut here because it is long. Review the rest in the branch."));
  stop();
});

test("a folder's files say added, changed or removed with no line counts, and a cut diff points at the folder", async () => {
  const files = [{ path: "notes/a.md", kind: "added", added: 0, removed: 0, in_place: true }, { path: "notes/b.md", kind: "modified", added: 0, removed: 0, in_place: true }, { path: "notes/c.md", kind: "deleted", added: 0, removed: 0, in_place: true }];
  const { host, stop } = await open(codeTask(), guideReview({ files, truncated: true }));

  const fileList = host.find("ul").find((node) => node.className === "files")!;
  const metas = fileList.find("li").map((node) => node.find("span").at(-1)!.textContent);
  assert.deepEqual(metas, ["added", "changed", "removed"]);
  assert.ok(!host.textContent.includes("+0"));
  assert.ok(host.textContent.includes("Review the rest in the folder."));
  stop();
});

test("an empty diff says no file differs and offers no buttons", async () => {
  const { host, stop } = await open(documentTask(), guideReview({ files: [], text: "" }));

  assert.ok(host.textContent.includes("No file differs from the base commit."));
  assert.equal(host.byId("diff-mode-redline"), null);
  stop();
});

test("text that is not a diff is shown plain with a note, and the redline button is not offered", async () => {
  const { host, stop } = await open(documentTask(), guideReview({ text: "not a diff at all\n" }));

  assert.equal(host.byId("diff-mode-redline"), null);
  assert.equal(diffBlock(host)?.textContent, "not a diff at all\n");
  assert.ok(host.textContent.includes("This diff could not be read as a document, so it is shown as a plain diff."));
  stop();
});

test("a line too long to compare word by word still shows the old line struck through and the new line underlined", async () => {
  const many = (prefix: string) => Array.from({ length: 900 }, (_, at) => `${prefix}${at}`).join(" ");
  const text = `diff --git a/l.md b/l.md\n--- a/l.md\n+++ b/l.md\n@@ -1 +1 @@\n-${many("a")}\n+${many("b")}\n`;
  const { host, stop } = await open(documentTask(), guideReview({ text, files: [{ path: "l.md", kind: "modified", added: 1, removed: 1 }] }));

  assert.equal(marks(host, "del").length, 1);
  assert.equal(marks(host, "ins").length, 1);
  stop();
});

test("a new file is plain text under New file, with no mark and no bar, and a deleted file is struck through under Deleted file", async () => {
  const text = [
    "diff --git a/n.md b/n.md\nnew file mode 100644\n--- /dev/null\n+++ b/n.md\n@@ -0,0 +1 @@\n+hello\n",
    "diff --git a/g.md b/g.md\ndeleted file mode 100644\n--- a/g.md\n+++ /dev/null\n@@ -1 +0,0 @@\n-bye\n",
  ].join("");
  const { host, stop } = await open(documentTask(), guideReview({ text, files: [] }));

  for (const said of ["New file", "Deleted file"]) assert.ok(host.textContent.includes(said), said);
  assert.deepEqual(marks(host, "ins"), []);
  assert.deepEqual(marks(host, "del"), [" removed: bye end removed "]);
  const rows = host.find("p").filter((node) => node.className.split(" ").includes("rl"));
  assert.deepEqual(rows.map((node) => [node.textContent.trim(), node.getAttribute("data-change")]), [["hello", "none"], ["removed: bye end removed", "removed"]]);
  stop();
});

test("lines left out between two hunks are counted in a gap line", async () => {
  const text = "diff --git a/g.md b/g.md\n--- a/g.md\n+++ b/g.md\n@@ -1,2 +1,2 @@\n a\n-b\n+c\n@@ -20,2 +20,2 @@\n x\n-y\n+z\n";
  const { host, stop } = await open(documentTask(), guideReview({ text, files: [] }));

  assert.ok(host.find("p").some((node) => node.textContent === "17 unchanged lines not shown"));
  stop();
});

test("a research task that handed in report.md opens as a redline of the report", async () => {
  const text = "diff --git a/report.md b/report.md\nnew file mode 100644\n--- /dev/null\n+++ b/report.md\n@@ -0,0 +1,2 @@\n+# Report\n+Findings.\n";
  const { host, stop } = await open(blankTask("task-1", { goal_id: "g1", kind: "research", state: "done", commit: "d".repeat(40) }), guideReview({ text, files: [{ path: "report.md", kind: "added", added: 2, removed: 0 }] }));

  assert.equal(pressed(host, "diff-mode-redline"), "true");
  stop();
});

test("a real press of Plain diff keeps focus on the button that was pressed, in the new page", async () => {
  const { host, stop } = await open(documentTask(), guideReview());

  const button = host.byId("diff-mode-plain")!;
  page.fake.activeElement = button;
  button.fire("click");
  await page.settle();
  const after = host.byId("diff-mode-plain")!;
  assert.notEqual(after, button, "the page was redrawn");
  assert.equal(page.fake.activeElement, after);
  stop();
});

test("the redline is built once for a review: going to the plain diff and back shows the same element", async () => {
  const { host, stop } = await open(documentTask(), guideReview());

  const first = host.find("div").find((node) => node.className === "redline");
  host.byId("diff-mode-plain")!.fire("click");
  await page.settle();
  host.byId("diff-mode-redline")!.fire("click");
  await page.settle();
  assert.equal(host.find("div").find((node) => node.className === "redline"), first);
  stop();
});

const bigNewFile = (lines: number) => `diff --git a/ids.txt b/ids.txt\nnew file mode 100644\n--- /dev/null\n+++ b/ids.txt\n@@ -0,0 +1,${lines} @@\n${Array.from({ length: lines }, (_, at) => `+${at % 1000}`).join("\n")}\n`;

test("a new file of 130 000 lines opens on a code task as the plain diff, with the page showing and nothing built for the redline", async () => {
  const lines = 130_000;
  const { host, stop } = await open(codeTask(), guideReview({ text: bigNewFile(lines), files: [{ path: "ids.txt", kind: "added", added: lines, removed: 0 }] }));

  assert.ok(host.find("h2").some((node) => node.textContent === "What changed"));
  assert.equal(pressed(host, "diff-mode-plain"), "true");
  assert.equal(diffBlock(host)?.textContent.length, bigNewFile(lines).length);
  assert.equal(host.find("p").filter((node) => node.className.split(" ").includes("rl")).length, 0);
  stop();
});

test("the same file on a document task, or after pressing Redline on a code task, says it is too long and shows the plain diff", async () => {
  const lines = 130_000;
  const review = () => guideReview({ text: bigNewFile(lines), files: [{ path: "ids.txt", kind: "added", added: lines, removed: 0 }] });
  const doc = await open(documentTask(), review());
  assert.ok(doc.host.find("h2").some((node) => node.textContent === "What changed"));
  assert.ok(doc.host.textContent.includes("This change is too long to show as a redline."));
  assert.equal(diffBlock(doc.host)?.textContent.length, bigNewFile(lines).length);
  doc.stop();

  const code = await open(codeTask(), review());
  code.host.byId("diff-mode-redline")!.fire("click");
  await page.settle();
  assert.ok(code.host.textContent.includes("This change is too long to show as a redline."));
  assert.ok(diffBlock(code.host));
  code.stop();
});

test("a cut diff does not show its last file as having no lines changed", async () => {
  const text = `${guide}diff --git a/docs/other.md b/docs/other.md\nindex 1..2 1006`;
  const { host, stop } = await open(documentTask(), guideReview({ text, truncated: true }));

  assert.ok(!host.textContent.includes("No lines changed"));
  assert.ok(!host.textContent.includes("other.md"));
  assert.ok(host.textContent.includes("The diff is cut here"));
  stop();
});

const mixed = `diff --git a/src/a.ts b/src/a.ts
--- a/src/a.ts
+++ b/src/a.ts
@@ -1,2 +1,2 @@
 const total = 1;
-const name = "old";
+const name = "new";
diff --git a/assets/logo.png b/assets/logo.png
new file mode 100644
--- /dev/null
+++ b/assets/logo.png
@@ -0,0 +1 @@
+�PNG\u0000
diff --git a/docs/n.md b/docs/n.md
--- a/docs/n.md
+++ b/docs/n.md
@@ -1,2 +1,2 @@
-## Old title
+## New title
+Run \`npm test\` now
`;

const mixedReview = (): Review => ({ commit: "d".repeat(40), files: [], text: mixed, truncated: false });
const classes = (host: TestElement, name: string) => host.find("*").filter((node) => node.className.split(" ").includes(name));

test("a redline of code is set in monospace with its keywords and strings coloured, and the text itself is unchanged", async () => {
  const { host, stop } = await open(documentTask(), mixedReview());

  const rows = classes(host, "rl-code");
  assert.ok(rows.length > 0);
  assert.deepEqual(classes(host, "cx-kw").map((node) => node.textContent).slice(0, 2), ["const", "const"]);
  assert.ok(classes(host, "cx-str").some((node) => node.textContent === "new"));
  assert.ok(rows.some((row) => row.textContent.includes("const total = 1;")));
  stop();
});

test("a redline of markdown styles headings and marks inline code instead of showing the backticks as text", async () => {
  const { host, stop } = await open(documentTask(), mixedReview());

  assert.ok(classes(host, "rl-heading").length > 0);
  assert.deepEqual(classes(host, "cx-code").map((node) => node.textContent), ["npm test"]);
  stop();
});

test("a binary file says so instead of showing its bytes, in the redline and in the plain diff", async () => {
  const redline = await open(documentTask(), mixedReview());
  assert.ok(redline.host.find("p").some((node) => node.textContent === "Binary file, its bytes are not shown here."));
  assert.equal(redline.host.textContent.includes("PNG"), false);
  redline.stop();

  const plain = await open(codeTask(), mixedReview());
  const text = diffBlock(plain.host)!.textContent;
  assert.equal(text.includes("PNG"), false);
  assert.ok(text.includes("Binary file, its bytes are not shown here."));
  plain.stop();
});

test("the plain diff marks added and removed lines, numbers them from the hunk header, and colours the code in them", async () => {
  const { host, stop } = await open(codeTask(), mixedReview());

  const added = classes(host, "df-add");
  assert.equal(added[0].getAttribute("data-new"), "2");
  assert.equal(classes(host, "df-del")[0].getAttribute("data-old"), "2");
  assert.deepEqual(classes(host, "df-hunk").map((node) => node.textContent.trim()).slice(0, 1), ["@@ -1,2 +1,2 @@"]);
  assert.ok(classes(host, "df-meta").some((node) => node.textContent.startsWith("diff --git")));
  assert.ok(classes(host, "cx-str").some((node) => node.textContent === '"new"'));
  stop();
});

test("a picture the task added is shown from the engine in the redline and in the plain diff, and a deleted one is not", async () => {
  const deletedPng = mixed.replace("new file mode 100644\n--- /dev/null\n+++ b/assets/logo.png", "deleted file mode 100644\n--- a/assets/logo.png\n+++ /dev/null");
  const redline = await open(documentTask(), mixedReview());
  const pictures = (host: TestElement) => classes(host, "diff-image").map((node) => node.getAttribute("src"));
  assert.deepEqual(pictures(redline.host), ["/api/v1/snapshot/task/task-1/image?path=assets%2Flogo.png"]);
  redline.stop();

  const plain = await open(codeTask(), mixedReview());
  assert.deepEqual(pictures(plain.host), ["/api/v1/snapshot/task/task-1/image?path=assets%2Flogo.png"]);
  plain.stop();

  const gone = await open(codeTask(), { ...mixedReview(), text: deletedPng });
  assert.deepEqual(pictures(gone.host), []);
  gone.stop();
});

test("the frontmatter of a markdown file in the redline is set as code with its strings coloured, and the prose after it is not", async () => {
  const text = `diff --git a/notes/a.md b/notes/a.md
new file mode 100644
--- /dev/null
+++ b/notes/a.md
@@ -0,0 +1,6 @@
+---
+id: "notes/a"
+type: "note"
+---
+
+Body text.
`;
  const review = guideReview({ files: [{ path: "notes/a.md", kind: "added", added: 6, removed: 0 }], text });
  const { host, stop } = await open(documentTask(), review);

  const rows = host.find("p").filter((node) => node.className.startsWith("rl"));
  const shapes = rows.map((row) => row.className);
  assert.deepEqual(shapes.slice(0, 4), ["rl rl-code", "rl rl-code", "rl rl-code", "rl rl-code"]);
  assert.equal(shapes[5], "rl");
  assert.ok(rows[1]!.find("span").some((node) => node.className === "cx-str"));
  stop();
});

test("a plain diff of many lines is marked long so the stylesheet caps it, and a short one is not", async () => {
  const many = `diff --git a/main.go b/main.go\n--- a/main.go\n+++ b/main.go\n@@ -0,0 +1,200 @@\n${Array.from({ length: 200 }, (_, i) => `+line ${i}`).join("\n")}\n`;
  const long = await open(codeTask(), { ...guideReview(), files: [{ path: "main.go", kind: "added", added: 200, removed: 0 }], text: many });
  assert.equal(diffBlock(long.host)?.dataset.long, "true");
  assert.equal(diffBlock(long.host)?.getAttribute("tabindex"), "0");
  long.stop();

  const short = await open(codeTask(), { ...guideReview(), files: [{ path: "main.go", kind: "modified", added: 1, removed: 1 }] });
  assert.equal(diffBlock(short.host)?.dataset.long, undefined);
  short.stop();
});

test("a very long diff keeps every line, its number and its text, held in groups the browser can skip", async () => {
  const lines = Array.from({ length: 1500 }, (_, at) => `+line ${at + 1}`);
  const text = `diff --git a/a.txt b/a.txt\nnew file mode 100644\n--- /dev/null\n+++ b/a.txt\n@@ -0,0 +1,1500 @@\n${lines.join("\n")}\n`;
  const { host, stop } = await open(codeTask(), guideReview({ files: [{ path: "a.txt", kind: "added", added: 1500, removed: 0 }], text }));

  const pre = diffBlock(host)!;
  assert.equal(pre.textContent, text);
  assert.ok(pre.children.length < 10);
  assert.deepEqual(pre.find("span").filter((node) => node.getAttribute("data-new") !== null).map((node) => Number(node.getAttribute("data-new"))), lines.map((_, at) => at + 1));
  stop();
});
