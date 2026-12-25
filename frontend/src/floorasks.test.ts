import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { askingText, parseAskList, type Ask, type AskList } from "./askmodel.ts";
import { deskHref, deskName, deskParts, floorOf, type FloorView } from "./floormodel.ts";
import { detailsOf } from "./floornav.ts";
import { parseConfirmation } from "./confirmmodel.ts";
import { showPack } from "./pack.ts";
import { confirmationWire, parked } from "./testing/confirmkit.ts";
import { approval, inputOf, run, task, team } from "./testing/floorkit.ts";
import { installFloorPage } from "./testing/floorpage.ts";
import { TestElement } from "./testing/testdom.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const floorPage = installFloorPage(roster);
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

const bashRun = run("r1", "dinesh", { approvals: [approval("a1", { input: JSON.stringify({ command: "make ship" }) })] });
const pushTask = task("t1", { title: "Ship it", persona_id: "dinesh", state: "verified" });

test("the popup of a person with a request shows the card in place of its link, and other needs keep theirs", () => {
  const h = floorPage.open([bashRun], [pushTask]);
  h.tag("dinesh").fire("click");
  const details = h.popup("details");

  assert.match(details.textContent, /command: make ship/);
  assert.ok(h.button("details", "Allow once"));
  assert.ok(h.button("details", "Deny"));
  assert.ok(h.button("details", "Snooze"));
  const links = details.find("a").map((link) => link.textContent);
  assert.equal(links.includes("Open the request"), false);
  assert.ok(links.includes("Open the task"));
  assert.equal(details.find("section").find((node) => node.className === "floor-asks")!.getAttribute("aria-label"), "Requests, questions, plans and confirmations");
  h.stop();
});

test("Allow once in the popup sends one decision, keeps the popup open and ends on their name", async () => {
  const h = floorPage.open([bashRun]);
  h.tag("dinesh").fire("click");
  h.button("details", "Allow once")!.focus();
  h.button("details", "Allow once")!.fire("click");
  await floorPage.page.settle();

  assert.deepEqual(
    floorPage.page.commands().map((call) => JSON.parse(call.body) as unknown),
    [{ type: "approval.decide", payload: { approval_id: "a1", decision: "allow", note: "" } }],
  );
  assert.equal(h.popup("details").hidden, false);
  assert.equal(floorPage.page.fake.activeElement, h.popup("details").find("h2")[0]);

  h.load([run("r1", "dinesh")]);
  assert.equal(h.popup("details").find("article").length, 0);
  assert.equal(h.popup("details").hidden, false);
  h.stop();
});

for (const answer of ["Allow", "Deny"]) {
  test(`${answer} on the confirmation keeps the popup's card, ${answer === "Allow" ? "not to be pressed again" : "usable again with its note"}`, async () => {
    const h = floorPage.open([bashRun]);
    const extra = { command: "approval.decide", text: "Push.", persona_id: "dinesh", approval_id: "a1" };
    floorPage.page.answers["/api/v1/commands"] = () => (JSON.parse(floorPage.page.calls.at(-1)!.body).type === "approval.decide" ? parked(extra)() : { status: 200, body: { accepted: true, result: {} } });
    floorPage.page.answers["/api/v1/snapshot/confirmations"] = () => ({ status: 200, body: { as_of_seq: 2, open: [], recent: [] } });
    h.store.confirmations = { asOfSeq: 1, open: [], recent: [] };
    h.tag("dinesh").fire("click");
    const card = h.popup("details").find("article")[0];
    card.find("textarea")[0].value = "only this once";
    h.button("details", "Allow once")!.fire("click");
    await floorPage.page.settle();
    h.store.confirmations = { asOfSeq: 1, open: [parseConfirmation(confirmationWire(extra))!], recent: [] };
    h.store.setConnection(h.store.connection);
    h.flush();
    assert.equal(card.hidden, true);

    floorPage.page.body.find("dialog")[0].find("button").find((button) => button.textContent === answer)!.fire("click");
    await floorPage.page.settle();
    h.flush();

    assert.equal(h.popup("details").find("article")[0], card);
    assert.equal(h.button("details", "Allow once")!.disabled, answer === "Allow");
    if (answer === "Allow") assert.equal(floorPage.page.fake.activeElement, h.popup("details").find("h2")[0]);
    else assert.equal(card.find("textarea")[0].value, "only this once");
    h.stop();
  });
}

test("Show the list stops the popup card's timer, and going back to the map starts it again", (t) => {
  const live = new Set<number>();
  let made = 0;
  const h = floorPage.open([bashRun]);
  t.mock.method(window, "setInterval", (_run: () => void, delay: number) => {
    made += 1;
    if (delay === 15_000) live.add(made);
    return made;
  });
  t.mock.method(window, "clearInterval", (id: number) => void live.delete(id));
  h.tag("dinesh").fire("click");
  assert.equal(live.size, 1);
  const toList = h.host.find("button").find((button) => button.directText().join("") === "Show the list")!;
  toList.fire("click");
  assert.equal(live.size, 0);
  h.store.setConnection(h.store.connection);
  h.flush();
  assert.equal(live.size, 0);
  h.host.find("button").find((button) => button.textContent === "Show the map")!.fire("click");
  h.flush();
  assert.equal(live.size, 1);
  h.stop();
});

test("Escape on the confirmation gives the focus to the confirmation's heading in the popup, not to the hidden card", async (t) => {
  const focus = TestElement.prototype.focus;
  t.mock.method(TestElement.prototype, "focus", function (this: TestElement, options?: unknown) {
    if (this.closest("[hidden]") === null) focus.call(this, options);
  });
  const h = floorPage.open([bashRun]);
  const extra = { command: "approval.decide", text: "Push.", persona_id: "dinesh", approval_id: "a1" };
  floorPage.page.answers["/api/v1/commands"] = () => parked(extra)();
  floorPage.page.answers["/api/v1/snapshot/confirmations"] = () => ({ status: 200, body: { as_of_seq: 2, open: [confirmationWire(extra)], recent: [] } });
  h.store.confirmations = { asOfSeq: 1, open: [], recent: [] };
  h.tag("dinesh").fire("click");
  h.button("details", "Allow once")!.fire("click");
  await floorPage.page.settle();
  h.store.confirmations = { asOfSeq: 1, open: [parseConfirmation(confirmationWire(extra))!], recent: [] };
  h.store.setConnection(h.store.connection);
  h.flush();

  floorPage.page.body.find("dialog")[0].close();
  await floorPage.page.settle();

  const heading = h.popup("details").find("section").find((node) => node.getAttribute("data-confirmation") === "c1")!.find("h3")[0];
  assert.equal(floorPage.page.fake.activeElement, heading);
  h.stop();
});
