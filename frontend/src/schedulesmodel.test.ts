import assert from "node:assert/strict";
import { test } from "node:test";

import { definitionOf, draftOf, draftProblem, failureText, neededWords, newRule, problemText, readingWords, repeatOptions, repeatWords, ruleLabel, whenWords, type ScheduleDefinition, type ScheduleRule } from "./schedulesmodel.ts";

const clock = (hours: number, minutes: number) => new Intl.DateTimeFormat(undefined, { timeStyle: "short" }).format(new Date(2000, 0, 1, hours, minutes));

test("when a schedule runs reads as a sentence for every trigger", () => {
  const cases: [Partial<ScheduleDefinition>, string][] = [
    [{ every: 1 }, "Every minute"],
    [{ every: 15, path: "/a/signals/errors.jsonl" }, "Every 15 minutes, checks errors.jsonl"],
    [{ days: ["fri"], time: "16:00" }, `Every Friday at ${clock(16, 0)}`],
    [{ days: ["mon", "fri"], time: "08:30" }, `Every Monday and Friday at ${clock(8, 30)}`],
    [{ days: ["mon", "wed", "fri"], time: "08:30" }, `Every Monday, Wednesday and Friday at ${clock(8, 30)}`],
    [{ days: ["mon", "tue", "wed", "thu", "fri"], time: "09:00" }, `Every weekday at ${clock(9, 0)}`],
    [{ days: ["sun", "sat", "fri", "thu", "wed", "tue", "mon"], time: "09:00" }, `Every day at ${clock(9, 0)}`],
  ];
  for (const [schedule, words] of cases) assert.equal(whenWords(schedule), words);
});

const rule = (extra: Partial<ScheduleRule>): ScheduleRule => ({ measure: "count", operator: ">=", number: 3, ...extra });

test("every measure names what it reads and what it needs", () => {
  const cases: [Partial<ScheduleRule>, string, string][] = [
    [{ where: "level=error" }, "Lines with level=error", "at least 3"],
    [{ within: 15, operator: "=" }, "Lines, last 15 min", "exactly 3"],
    [{ measure: "sum", field: "bytes", operator: ">" }, "Sum of bytes", "more than 3"],
    [{ measure: "avg", field: "ended", minus: "started", operator: "<" }, "Average of ended − started", "less than 3"],
    [{ measure: "min", field: "free", operator: "<=" }, "Lowest of free", "at most 3"],
    [{ measure: "max", field: "ms", where: "route=/a", operator: "!=" }, "Highest of ms where route=/a", "not 3"],
    [{ measure: "silence", operator: ">", number: 600 }, "No new line for", "more than 10 min"],
    [{ measure: "silence", where: "kind=beat", operator: ">", number: 90 }, "No line with kind=beat for", "more than 1 min 30 s"],
  ];
  for (const [given, label, needs] of cases) {
    assert.equal(ruleLabel(rule(given)), label);
    assert.equal(neededWords(rule(given)), needs);
  }
});

test("a reading says what is there against what is needed", () => {
  assert.equal(readingWords(rule({}), { value: 2, holds: false }), "Does not hold: 2 of 3");
  assert.equal(readingWords(rule({ number: 1 }), { value: 3, holds: true }), "Holds: 3, at least 1");
  assert.equal(readingWords(rule({ measure: "silence", operator: ">", number: 600 }), { value: 0, holds: false }), "Does not hold: 0 s, needs more than 10 min");
  assert.equal(readingWords(rule({ measure: "avg", field: "ms", operator: ">", number: 30 }), { value: 41.666666, holds: true }), "Holds: 41.67, more than 30");
  assert.equal(readingWords(rule({ measure: "max", field: "ms" }), { value: null, holds: false }), "Does not hold: no value, needs at least 3");
  assert.equal(readingWords(rule({}), undefined), "Not read yet, needs at least 3");
});

test("every repeat mode has its words, and only a goal can wait for its last goal", () => {
  assert.equal(repeatWords({ repeat: "once" }), "Once, until the rules stop holding");
  assert.equal(repeatWords({ repeat: "every" }), "At every check");
  assert.equal(repeatWords({ repeat: "no_open_goal" }), "When its last goal is finished");
  assert.equal(repeatWords({ repeat: "pause", pause: 4 }), "Once, then skips 4 checks");
  assert.equal(repeatWords({ repeat: "pause", pause: 1 }), "Once, then skips 1 check");
  assert.deepEqual(repeatOptions("tell").map((option) => option.value), ["once", "every", "pause"]);
  assert.deepEqual(repeatOptions("goal").map((option) => option.value), ["once", "every", "no_open_goal", "pause"]);
});

test("a saved definition goes into the form and comes out unchanged", () => {
  const definitions: ScheduleDefinition[] = [
    { name: "Weekly", days: ["fri"], time: "16:00", action: "goal", project: "p1", instructions: "Summarise." },
    { name: "Errors", every: 15, path: "/s/errors.jsonl", rules: [{ measure: "count", where: "level=error", operator: ">=", number: 3 }], match: "all", repeat: "once", action: "tell", instructions: "Look." },
    {
      name: "Slow", every: 5, path: "/s/calls.jsonl", match: "any", repeat: "pause", pause: 4, action: "tell", instructions: "Look.",
      rules: [{ measure: "avg", field: "ended", minus: "started", within: 60, operator: ">", number: 30.5 }, { measure: "silence", operator: ">", number: 600 }],
    },
  ];
  for (const definition of definitions) assert.deepEqual(definitionOf(draftOf(definition)), definition);
});

test("the form sends only what the chosen trigger, measure, repeat and action use", () => {
  const draft = draftOf(null);
  Object.assign(draft, { name: " Brief ", instructions: " Say it. ", days: ["fri", "mon"], project: "p1", path: "/s/a.jsonl", repeat: "no_open_goal" });
  assert.deepEqual(definitionOf(draft), { name: "Brief", days: ["mon", "fri"], time: "09:00", action: "tell", instructions: "Say it." });
  draft.watch = true;
  draft.rules = [{ ...newRule(), measure: "silence", field: "x", minus: "y", within: "5", number: "60" }];
  assert.deepEqual(definitionOf(draft).rules, [{ measure: "silence", operator: ">=", number: 60 }]);
  assert.equal(definitionOf(draft).repeat, "once");
});

test("a number the engine could not receive is named at its field before anything is sent", () => {
  const draft = draftOf(null);
  draft.cadence = "every";
  draft.every = "1.5";
  assert.equal(draftProblem(draft)?.field, "every");
  draft.every = "15";
  assert.equal(draftProblem(draft), null);
  draft.watch = true;
  assert.equal(draftProblem(draft)?.field, "path");
  draft.path = "/s/a.jsonl";
  draft.rules = [{ ...newRule(), number: "" }];
  assert.equal(draftProblem(draft)?.field, "rules[0].number");
  draft.rules = [{ ...newRule(), within: "soon" }];
  assert.equal(draftProblem(draft)?.field, "rules[0].within");
  draft.rules = [newRule()];
  draft.repeat = "pause";
  draft.pause = "";
  assert.equal(draftProblem(draft)?.field, "pause");
  assert.equal(draftProblem(draft, "watch"), null);
});

test("engine sentences drop the field name they start with", () => {
  assert.equal(problemText("invalid: rules[0].where: is not a query"), "Is not a query.");
  assert.equal(failureText("path: broken.jsonl is not a file"), "broken.jsonl is not a file");
  assert.equal(failureText("3 goals of this schedule are not finished. Finish or cancel one."), "3 goals of this schedule are not finished. Finish or cancel one.");
});

test("a silence rule that holds on a file with no lines says it holds", () => {
  const silence = rule({ measure: "silence", operator: ">", number: 600 });
  assert.equal(readingWords(silence, { value: null, holds: true }), "Holds: no line yet");
});

test("rounding never makes a reading contradict what it needs", () => {
  assert.equal(readingWords(rule({}), { value: 2.996, holds: false }), "Does not hold: 2.996 of 3");
  assert.equal(readingWords(rule({ measure: "avg", field: "ms", operator: ">=", number: 3 }), { value: 2.996, holds: false }), "Does not hold: 2.996, needs at least 3");
  assert.equal(readingWords(rule({ measure: "avg", field: "ms", operator: ">", number: 30 }), { value: 30.004, holds: true }), "Holds: 30.004, more than 30");
  assert.equal(readingWords(rule({ measure: "avg", field: "ms", operator: ">", number: 3.001 }), { value: 3.0014, holds: true }), "Holds: 3.0014, more than 3.001");
});

test("a measure that reads a field asks for it before anything is sent", () => {
  const draft = draftOf(null);
  draft.watch = true;
  draft.path = "/s/a.jsonl";
  draft.rules = [{ ...newRule(), measure: "avg" }];
  assert.deepEqual(draftProblem(draft, "watch"), { field: "rules[0].field", message: "Enter a field." });
});
