import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import {
  deskStatus,
  describeDesk,
  draftOf,
  hasDressing,
  isDirty,
  isPropId,
  knownProps,
  maxProps,
  maxTitle,
  normalTitle,
  propChoices,
  propCount,
  propIds,
  propsFull,
  savePlan,
  titleCounter,
  titleLength,
  titleProblem,
  titleSentences,
  withProp,
  withTitleText,
} from "./deskmodel.ts";

type Case = { title: string; stored?: string; refused?: string };

const golden = JSON.parse(readFileSync(new URL("../../domain/testdata/title_cases.json", import.meta.url), "utf8")) as Case[];

test("the page checks a title exactly as the engine does, case for case", () => {
  assert.ok(golden.length > 50);
  for (const entry of golden) {
    const problem = titleProblem(entry.title);
    if (entry.refused !== undefined) assert.equal(problem, entry.refused, JSON.stringify(entry.title));
    else {
      assert.equal(problem, null, JSON.stringify(entry.title));
      assert.equal(normalTitle(entry.title), entry.stored, JSON.stringify(entry.title));
    }
  }
});

test("the page and the engine say the same four sentences", () => {
  const said = new Set(golden.flatMap((entry) => (entry.refused === undefined ? [] : [entry.refused])));
  const { plain: _plain, ...refusals } = titleSentences;
  assert.deepEqual([...said].sort(), Object.values(refusals).sort());
});

test("a lone surrogate is a hidden character, as the engine reads it", () => {
  assert.equal(titleProblem("Chief\ud800Vibes"), titleSentences.hidden);
});

test("a decomposed letter and a compatibility letter are composed before they are checked and sent", () => {
  assert.equal(normalTitle("Cafe\u0301"), "Caf\u00e9");
  assert.equal(titleProblem("Cafe\u0301 Lead"), null);
  assert.equal(titleLength("Cafe\u0301"), 4);
  assert.equal(normalTitle("\u212a"), "K", "the Kelvin sign is a K");
  assert.equal(titleProblem("\u212a\u212b"), null);
});

test("the length is counted in code points and the counter says how far over", () => {
  assert.equal(titleLength("é".repeat(40)), 40);
  assert.equal(titleProblem("é".repeat(40)), null);
  assert.equal(titleProblem("é".repeat(41)), titleSentences.long);
  assert.equal(titleCounter(""), "0 of 40");
  assert.equal(titleCounter("Chief of Vibes"), "14 of 40");
  assert.equal(titleCounter("a".repeat(45)), "45 of 40, 5 too many");
  assert.equal(maxTitle, 40);
});

test("the prop list is the engine's, in the engine's order, and at most four may be picked", () => {
  assert.deepEqual(propIds, ["plant", "mug", "lamp", "figurine", "frame", "stickers", "books"]);
  assert.equal(maxProps, 4);
  assert.ok(isPropId("mug"));
  assert.ok(!isPropId("rocket"));
  assert.equal(propChoices.length, 7);
  for (const choice of propChoices) assert.ok(choice.label.length > 0);
});

test("known props keep the engine's order, drop strangers and repeats and stop at four", () => {
  assert.deepEqual(knownProps(["books", "rocket", "plant", "plant"]), ["plant", "books"]);
  assert.deepEqual(knownProps(undefined), []);
  assert.deepEqual(knownProps(["books", "stickers", "frame", "figurine", "lamp"]), ["lamp", "figurine", "frame", "stickers"]);
});

test("ticking a prop adds it in the engine's order, unticking removes it, and a full desk takes no more", () => {
  let draft = draftOf({});
  draft = withProp(draft, "books", true);
  draft = withProp(draft, "plant", true);
  assert.deepEqual(draft.props, ["plant", "books"]);
  draft = withProp(draft, "plant", false);
  assert.deepEqual(draft.props, ["books"]);
  assert.equal(withProp(draft, "books", true), draft, "ticking what is ticked changes nothing");
  assert.equal(withProp(draft, "mug", false), draft);
  for (const id of ["plant", "mug", "lamp"] as const) draft = withProp(draft, id, true);
  assert.ok(propsFull(draft));
  assert.equal(withProp(draft, "frame", true), draft, "a fifth prop is refused");
  assert.equal(propCount(draft), "4 of 4 props");
});

test("a draft starts from the stored title and the props this page knows", () => {
  const draft = draftOf({ title: "Chief of Vibes", props: ["books", "telescope", "mug"] });
  assert.equal(draft.title, "Chief of Vibes");
  assert.deepEqual(draft.props, ["mug", "books"]);
});

test("dirty means the trimmed title or the props differ from what is stored", () => {
  const stored = { title: "Chief of Vibes", props: ["plant", "mug"] };
  const draft = draftOf(stored);
  assert.ok(!isDirty(draft, stored));
  assert.ok(!isDirty(withTitleText(draft, "  Chief of Vibes  "), stored), "padding is not a change");
  assert.ok(isDirty(withTitleText(draft, "Chief"), stored));
  assert.ok(isDirty(withProp(draft, "lamp", true), stored));
  assert.ok(!isDirty(draftOf({}), {}));
  assert.ok(!isDirty(withTitleText(draftOf({}), "   "), {}), "a blank title over no title is no change");
});

test("a stored prop this page does not know is not a change, and is dropped only when the props are saved for another reason", () => {
  const stored = { props: ["plant", "telescope"] };
  const draft = draftOf(stored);
  assert.ok(!isDirty(draft, stored), "opening the page is not an edit");
  assert.deepEqual(savePlan(draft, stored), {});
  assert.deepEqual(savePlan(withProp(draft, "mug", true), stored), { props: ["plant", "mug"] });
});

test("the save plan sends only what changed and a blank title or no props as null", () => {
  const stored = { title: "Chief of Vibes", props: ["plant"] };
  const draft = draftOf(stored);
  assert.deepEqual(savePlan(draft, stored), {});
  assert.deepEqual(savePlan(withTitleText(draft, " Head of Snacks "), stored), { title: "Head of Snacks" });
  assert.deepEqual(savePlan(withTitleText(draft, "   "), stored), { title: null });
  assert.deepEqual(savePlan(withProp(draft, "plant", false), stored), { props: null });
  assert.deepEqual(savePlan(withProp(withTitleText(draft, "X"), "mug", true), stored), { title: "X", props: ["plant", "mug"] });
});

test("the status says what is wrong, what is saved and what is not", () => {
  const none = deskStatus(draftOf({}), {});
  assert.deepEqual(none, { canSave: false, canClear: false, problem: null, text: "No title and no props yet." });

  const typing = deskStatus(withTitleText(draftOf({}), "Chief"), {});
  assert.deepEqual(typing, { canSave: true, canClear: false, problem: null, text: "Not saved yet." });

  const bad = deskStatus(withTitleText(draftOf({}), "Chief\u200bVibes"), {});
  assert.equal(bad.canSave, false);
  assert.equal(bad.problem, titleSentences.hidden);
  assert.equal(bad.text, "Fix the title to save.");

  const saved = { title: "Chief of Vibes", props: ["plant", "mug"] };
  const clean = deskStatus(draftOf(saved), saved);
  assert.equal(clean.canSave, false);
  assert.equal(clean.canClear, true);
  assert.equal(clean.text, "Saved: title Chief of Vibes, 2 props (plant, mug).");
});

test("someone with a problem title can still clear what is stored", () => {
  const saved = { title: "Chief", props: [] };
  assert.equal(deskStatus(withTitleText(draftOf(saved), "<b>"), saved).canClear, true);
  assert.ok(hasDressing(saved));
  assert.ok(!hasDressing({ title: "", props: [] }));
});

test("describing a desk names the title and the props in words", () => {
  assert.equal(describeDesk({}), "no title, no props");
  assert.equal(describeDesk({ title: "Head of Snacks", props: ["lamp"] }), "title Head of Snacks, 1 prop (desk lamp)");
});
