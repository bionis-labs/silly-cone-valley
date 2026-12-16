import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { askingText, parseAskList, type Ask, type AskList } from "./askmodel.ts";
import { deskHref, deskName, deskParts, floorOf, type FloorView } from "./floormodel.ts";
import { detailsOf } from "./floornav.ts";
import { showPack } from "./pack.ts";
import { approval, inputOf, run, team } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const list = parseAskList(JSON.parse(readFileSync(new URL("./testdata/asks_wire.json", import.meta.url), "utf8"))) as AskList;
const ask = (id: string): Ask => list.open.find((candidate) => candidate.id === id) as Ask;
const floor = (asks: Ask[], runs = [] as ReturnType<typeof run>[]): FloorView => floorOf({ ...inputOf({ roster, runs }), asks });
const deskOf = (view: FloorView, id: string) => view.desks.find((desk) => desk.personaId === id)!;

test("an open question makes its persona need you, with the question first and its own link", () => {
  const view = floor([ask("ask-db")]);
  const dinesh = deskOf(view, "dinesh");

  assert.equal(dinesh.state.kind, "needs_you");
  assert.deepEqual(deskParts(dinesh), [{ kind: "model", text: "Asks: Database" }]);
  assert.equal(deskHref(dinesh), "#/questions/ask-db");
  assert.deepEqual(dinesh.activity, [{ kind: "app", text: "Asks you 2 questions, waiting for your answer" }]);
  assert.equal(view.waiting, 1);
});

test("a persona's asks come before their requests and are counted", () => {
  const view = floor([ask("ask-name"), ask("ask-db")], [run("r1", "dinesh", { approvals: [approval("a1", { input: JSON.stringify({ command: "go test ./..." }) })] })]);
  const dinesh = deskOf(view, "dinesh");

  assert.deepEqual(dinesh.needs.map((need) => need.key), ["ask:ask-db", "ask:ask-name", "card:a1"]);
  assert.deepEqual(deskParts(dinesh), [{ kind: "model", text: "Asks: Database" }, { kind: "app", text: ", and 2 more" }]);
  assert.deepEqual(dinesh.activity, [{ kind: "app", text: "2 questions, waiting for your answer" }]);
  assert.equal(view.waiting, 3);
  assert.match(deskName(dinesh, "Bullpen"), /^Dinesh, needs you, Asks: Database, and 2 more\./);
});

test("a plan reads as a proposal and an async ask says the persona keeps working", () => {
  const gilfoyle = deskOf(floor([ask("ask-plan")]), "gilfoyle");

  assert.deepEqual(deskParts(gilfoyle), [{ kind: "model", text: "Proposes: Cache layer review plan" }]);
  assert.deepEqual(gilfoyle.activity, [{ kind: "app", text: "Proposes a plan, still working" }]);
});

test("Details names the link by what it opens", () => {
  const view = floor([ask("ask-plan"), ask("ask-name")]);

  assert.deepEqual(detailsOf(deskOf(view, "gilfoyle"), showPack).needs.map((need) => [need.label, need.href]), [["Open the plan", "#/questions/ask-plan"]]);
  assert.deepEqual(detailsOf(deskOf(view, "dinesh"), showPack).needs.map((need) => [need.label, need.href]), [["Open the question", "#/questions/ask-name"]]);
});

test("an ask from someone not on the floor waits on You", () => {
  const view = floor([{ ...ask("ask-name"), personaId: "ghost" }]);

  assert.deepEqual(view.you.map((need) => need.key), ["ask:ask-name"]);
  assert.equal(view.waiting, 1);
});

test("the asking line counts the persona's asks", () => {
  assert.equal(askingText([]), "");
  assert.equal(askingText([ask("ask-name")]), "Asks you a question, still working");
  assert.equal(askingText([ask("ask-name"), ask("ask-plan")]), "2 questions and plans, still working");
  assert.equal(askingText([ask("ask-name"), ask("ask-db")]), "2 questions, waiting for your answer");
  assert.equal(askingText([ask("ask-plan"), { ...ask("ask-plan"), id: "ask-plan-2" }]), "2 plans, still working");
});
