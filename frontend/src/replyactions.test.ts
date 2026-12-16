import assert from "node:assert/strict";
import { test } from "node:test";
import type { ThreadItem } from "./api.ts";
import { canSave, isDirty, payloadOf, problemOf, TEXT_LIMIT, TITLE_LIMIT } from "./knowledgemodel.ts";
import { goalLabel, keepLabel, keepState, projectOfThread, replyTextOf, titleOfReply } from "./replyactions.ts";

const item = (kind: "persona" | "owner" | "queued" | "compaction", text: string): ThreadItem => ({ seq: 1, at: null, run_id: "r", message_id: "m", text, kind, goal: null, task: null });

test("only a finished reply with words in it can be kept or made a goal", () => {
  assert.equal(replyTextOf(item("persona", "Use the retry wrapper.")), "Use the retry wrapper.");
  assert.equal(replyTextOf(item("persona", "  \n ")), null);
  assert.equal(replyTextOf(item("owner", "Use the retry wrapper.")), null);
  assert.equal(replyTextOf(item("queued", "Use the retry wrapper.")), null);
  assert.equal(replyTextOf(item("compaction", "done")), null);
});

test("the title is the first line without its Markdown marks", () => {
  assert.equal(titleOfReply("Retries live in the client.\nThe server never retries."), "Retries live in the client.");
  assert.equal(titleOfReply("\n\n## Where retries live\nBody"), "Where retries live");
  assert.equal(titleOfReply("> - **Prefer the client**\nBody"), "Prefer the client");
  assert.equal(titleOfReply("3. Run `make gate` first"), "Run `make gate` first");
  assert.equal(titleOfReply("a\u0000b‮c"), "a b c");
});

test("a first line over the title limit is cut on a word with an ellipsis and still fits", () => {
  const long = `${"word ".repeat(30)}end`;
  const title = titleOfReply(long);

  assert.ok([...title].length <= TITLE_LIMIT);
  assert.ok(title.endsWith("…"));
  assert.match(title, /word…$/);
  assert.equal(problemOf({ title, when: "", text: "x" }), null);
});

test("a title with no spaces is cut at the limit, counting characters not bytes", () => {
  const title = titleOfReply("é".repeat(200));

  assert.equal([...title].length, TITLE_LIMIT);
  assert.ok(title.endsWith("…"));
});

test("a short reply opens as a savable entry at the all-projects level, with nothing changed yet", () => {
  const state = keepState("Retries live in the client.\n\nThe server never retries.");

  assert.equal(state.draft.title, "Retries live in the client.");
  assert.equal(state.draft.text, "Retries live in the client.\n\nThe server never retries.");
  assert.equal(state.draft.place.level, "global");
  assert.equal(state.id, null);
  assert.equal(isDirty(state), false);
  assert.equal(canSave(state), true);
  assert.equal(payloadOf(state).text, "Retries live in the client.\n\nThe server never retries.");
});

test("a reply over the text limit opens whole and cannot be saved until it is trimmed", () => {
  const reply = `Long answer.\n${"x".repeat(TEXT_LIMIT + 334)}`;
  const state = keepState(reply);

  assert.equal(state.draft.text, reply);
  assert.equal(canSave(state), false);
  assert.match(problemOf(state.draft)?.text ?? "", /it may have at most 1,500/);
});

test("the buttons name whose reply they act on", () => {
  assert.equal(keepLabel("Dinesh"), "Keep this, reply from Dinesh");
  assert.equal(goalLabel("Dinesh"), "Make it a goal, reply from Dinesh");
});

const reply = (seq: number): ThreadItem => ({ ...item("persona", `reply ${seq}`), seq });
const goalCard = (seq: number, project: string): ThreadItem => ({ seq, at: null, run_id: "r", message_id: "", text: "", kind: "goal", task: null, goal: { id: `g${seq}`, project_id: project } as never });
const taskCard = (seq: number, goalId: string): ThreadItem => ({ seq, at: null, run_id: "r", message_id: "", text: "", kind: "task", goal: null, task: { id: `t${seq}`, goal_id: goalId } as never });
const projectOfGoal = (id: string): string => (id === "g1" ? "p1" : id === "g9" ? "p9" : "");

test("a reply is kept at the project of the nearest card before it, else the nearest after, else nowhere", () => {
  const first = reply(2);
  const later = reply(6);
  const items = [goalCard(1, "p1"), first, taskCard(3, "g9"), later];

  assert.equal(projectOfThread(items, first, projectOfGoal), "p1");
  assert.equal(projectOfThread(items, later, projectOfGoal), "p9");
  assert.equal(projectOfThread([first, goalCard(3, "p4")], first, projectOfGoal), "p4");
  assert.equal(projectOfThread([first, reply(3)], first, projectOfGoal), "");
  assert.equal(projectOfThread([taskCard(1, "unknown"), first], first, projectOfGoal), "");
});

test("keeping a reply opens at the whole project when the thread has one, else at all projects", () => {
  assert.deepEqual(keepState("Body", "p1").draft.place, { level: "project", project_id: "p1", root_id: "" });
  assert.deepEqual(keepState("Body").draft.place, { level: "global", project_id: "", root_id: "" });
});
