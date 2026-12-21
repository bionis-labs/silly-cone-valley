import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, Hirable, HireNeed, Persona } from "../api.ts";
import { bustUrl } from "../bust.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { withCanvases } from "../testing/canvas.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";

const page = installPage();
const { fake, region } = page;

const host: Persona = { id: "erlich", name: "Erlich", role: "host" };
const hirable: Hirable[] = [
  { id: "dinesh", name: "Dinesh", role: "builder", dismissed: false },
  { id: "bighead", name: "Big Head", role: "builder", dismissed: false },
  { id: "gilfoyle", name: "Gilfoyle", role: "reviewer", dismissed: false },
  { id: "richard", name: "Richard", role: "architect", dismissed: true },
];
const builderNeed: HireNeed = {
  role: "builder",
  reason: "2 tasks are waiting for a builder.",
  tasks: [{ id: "t1", title: "Add a limiter" }, { id: "t2", title: "Write the docs" }],
  candidates: ["dinesh", "bighead"],
};
const reviewerNeed: HireNeed = { role: "reviewer", reason: "1 task is waiting for a reviewer.", tasks: [{ id: "t3", title: "Add a limiter" }], candidates: ["gilfoyle"] };

type Answer = () => { status: number; body: unknown };
type Button = TestElement & { disabled: boolean };

function open(options: { needs?: HireNeed[]; people?: Persona[]; away?: Hirable[]; answer?: Answer; after?: HireNeed[] } = {}) {
  page.reset({ "/api/v1/commands": options.answer ?? (() => ({ status: 200, body: { result: { id: "dinesh", name: "Dinesh", role: "builder" } } })), "/api/v1/snapshot/board": () => ({ status: 200, body: { ...boardOf([]), as_of_seq: 9, hires: options.after ?? [] } }) });
  const store = new Store();
  store.setPersonas(options.people ?? [host]);
  store.setHirable(options.away ?? hirable);
  store.setCapabilities(["persona.hire"]);
  const board: Board = { ...boardOf([]), hires: options.needs ?? [builderNeed, reviewerNeed] };
  store.load(deskOf([]), null, { board, usage: {} as never, goals: [] });
  const root = new TestElement("section", fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);
  return { store, root, stop };
}

const needs = (root: TestElement) => root.find("li").filter((node) => node.className === "row hire-need");
const buttonOf = (root: TestElement, role: string, id: string) => root.byId(`hire-need-${role}-${id}`) as Button;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });

test("each need is a card with its role, its reason, the waiting tasks as links and the candidates with their busts", () => {
  const { root, stop } = open();
  const [builder, reviewer] = needs(root);

  assert.equal(needs(root).length, 2);
  assert.equal(builder.find("h3")[0].textContent, "Needed: builder");
  assert.ok(builder.textContent.includes("2 tasks are waiting for a builder."));
  assert.ok(builder.textContent.includes("Waiting: Add a limiter, Write the docs."));
  assert.deepEqual(builder.find("a").map((link) => [link.textContent, link.getAttribute("href")]), [["Add a limiter", "#/tasks/t1"], ["Write the docs", "#/tasks/t2"]]);
  assert.equal(builder.find("li").filter((node) => node.className === "hire-candidate").length, 2);
  assert.equal(builder.find("img").length, 2);
  assert.equal(reviewer.find("h3")[0].textContent, "Needed: reviewer");
  stop();
});

test("a candidate who was sent home in a look the owner gave them is drawn in it on the card", () => {
  const restore = withCanvases(fake);
  const dressed = { ...showPack.looks.richard, style: "bun", outfit: "blazer", hair: "#c0392b" };
  const need: HireNeed = { role: "architect", reason: "1 task is waiting for an architect.", tasks: [{ id: "t4", title: "Plan it" }], candidates: ["richard"] };
  const { root, stop } = open({ needs: [need], away: [{ id: "richard", name: "Richard", role: "architect", dismissed: true, look: dressed }] });
  const src = needs(root)[0].find("img")[0].getAttribute("src");
  const expected = bustUrl(dressed, "sm");
  restore();

  assert.equal(src, expected);
  stop();
});

test("the first candidate's Hire button is the primary action, on the card itself, and each says Hire and the name", () => {
  const { root, stop } = open();

  assert.equal(buttonOf(root, "builder", "dinesh").textContent, "Hire Dinesh");
  assert.equal(buttonOf(root, "builder", "dinesh").className, "primary");
  assert.equal(buttonOf(root, "builder", "bighead").textContent, "Hire Big Head");
  assert.equal(buttonOf(root, "builder", "bighead").className, "");
  assert.equal(buttonOf(root, "reviewer", "gilfoyle").className, "primary");
  stop();
});

test("a person sent home is offered with a plain mark", () => {
  const { root, stop } = open({ needs: [{ role: "architect", reason: "1 task is waiting for an architect.", tasks: [], candidates: ["richard"] }] });

  assert.ok(needs(root)[0].textContent.includes("Richard"));
  assert.ok(needs(root)[0].textContent.includes("Sent home"));
  stop();
});

test("Hire sends persona.hire for that candidate, announces it, and the card goes when the board answers", async () => {
  const { root, store, stop } = open({ after: [reviewerNeed] });

  buttonOf(root, "builder", "dinesh").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.hire", payload: { persona_id: "dinesh" } }]);
  assert.equal(region.textContent, "Dinesh is on the floor.");
  assert.equal(store.personaOf("dinesh")?.name, "Dinesh");
  assert.equal(needs(root).length, 1, "the builder card went with the refreshed board");
  assert.equal(needs(root)[0].find("h3")[0].textContent, "Needed: reviewer");
  stop();
});

test("hiring the second candidate sends that person and not the first", async () => {
  const { root, stop } = open();

  buttonOf(root, "builder", "bighead").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.hire", payload: { persona_id: "bighead" } }]);
  stop();
});

test("the engine's refusal is shown on the card it belongs to and announced, and the card stays", async () => {
  const { root, stop } = open({ answer: () => ({ status: 409, body: { error: { code: "conflict", message: "Dinesh is already on the floor." } } }) });

  buttonOf(root, "builder", "dinesh").fire("click");
  await page.settle();

  const [builder, reviewer] = needs(root);
  assert.ok(builder.find("p").some((node) => node.className === "field-error" && node.textContent === "Dinesh was not hired. Dinesh is already on the floor."));
  assert.equal(reviewer.find("p").filter((node) => node.className === "field-error" && !node.hidden).length, 0);
  assert.equal(region.textContent, "Dinesh is already on the floor.");
  assert.equal(needs(root).length, 2);
  stop();
});

test("a double click sends one hire and the button says it is working", async () => {
  const { root, stop } = open();
  let release: () => void = () => {};
  page.gate = new Promise((resolve) => void (release = resolve));

  buttonOf(root, "builder", "dinesh").fire("click");
  assert.equal(buttonOf(root, "builder", "dinesh").textContent, "Hiring…");
  buttonOf(root, "builder", "dinesh").fire("click");
  release();
  await page.settle();

  assert.equal(sent().length, 1);
  stop();
});

test("when the office is full the need says so and offers nobody to hire", () => {
  const people = Array.from({ length: 16 }, (_, index) => ({ id: `p${index}`, name: `P${index}`, role: index === 0 ? "host" : "qa" }));
  const { root, stop } = open({ people });

  assert.equal(needs(root).length, 2);
  for (const card of needs(root)) {
    assert.equal(card.find("button").filter((button) => button.className !== "snooze-button" && button.getAttribute("role") !== "menuitem").length, 0);
    assert.ok(card.textContent.includes("The office is full: all 16 desks are taken."));
  }
  stop();
});

test("a need with nobody left to hire says so and points at the Team page", () => {
  const { root, stop } = open({ away: [] });

  assert.ok(needs(root)[0].textContent.includes("Nobody of this role is left to hire."));
  assert.deepEqual(needs(root)[0].find("a").filter((link) => link.getAttribute("href") === "#/team").map((link) => link.textContent), ["Open the team"]);
  stop();
});

test("only three waiting tasks are named and the rest are counted", () => {
  const tasks = [1, 2, 3, 4, 5].map((n) => ({ id: `t${n}`, title: `Task ${n}` }));
  const { root, stop } = open({ needs: [{ ...builderNeed, tasks }] });

  assert.ok(needs(root)[0].textContent.includes("Waiting: Task 1, Task 2, Task 3 and 2 more."));
  stop();
});

test("task titles and names from the engine stay text", () => {
  const title = "<img src=x onerror=alert(1)>";
  const { root, stop } = open({ needs: [{ ...builderNeed, tasks: [{ id: "t1", title }] }] });

  assert.equal(root.find("img").filter((node) => node.getAttribute("src") === "x").length, 0);
  assert.ok(root.textContent.includes(title));
  stop();
});

test("the People to hire heading and list show only while there is a need, and the Inbox is not empty while there is one", () => {
  const withNeeds = open();
  const heading = (root: TestElement) => root.find("h2").find((node) => node.textContent.startsWith("People to hire"))!;
  assert.equal(heading(withNeeds.root).hidden, false);
  withNeeds.stop();

  const without = open({ needs: [] });
  assert.equal(heading(without.root).hidden, true);
  without.stop();
});

test("when the button that had focus goes with its card, focus lands on another button of the Inbox and is not lost", async () => {
  const { root, stop } = open({ needs: [builderNeed] });
  buttonOf(root, "builder", "dinesh").focus();

  buttonOf(root, "builder", "dinesh").fire("click");
  await page.settle();

  assert.equal(needs(root).length, 0);
  assert.notEqual(fake.activeElement, null);
  stop();
});

test("the candidates are named by role in plain words", () => {
  const { root, stop } = open();

  assert.deepEqual(root.find("ul").filter((node) => node.className === "hire-candidates").map((node) => node.getAttribute("aria-label")), ["Builders you can hire", "Reviewers you can hire"]);
  stop();
});

test("when the button that had focus goes with its card, focus lands on the next card's button and not on the first one", async () => {
  const third: HireNeed = { role: "architect", reason: "1 task is waiting for an architect.", tasks: [], candidates: ["richard"] };
  const { root, stop } = open({ needs: [builderNeed, reviewerNeed, third], after: [builderNeed, third] });
  buttonOf(root, "reviewer", "gilfoyle").focus();

  buttonOf(root, "reviewer", "gilfoyle").fire("click");
  await page.settle();

  assert.deepEqual(needs(root).map((card) => card.find("h3")[0].textContent), ["Needed: builder", "Needed: architect"]);
  assert.equal(fake.activeElement?.id, "hire-need-architect-richard", "the next card's button, not the first one on the page");
  stop();
});

test("when focus was on a waiting task's link and its card goes, focus lands on a Hire button and not on nothing", async () => {
  const { root, stop } = open({ needs: [builderNeed, reviewerNeed], after: [reviewerNeed] });
  const link = needs(root)[0].find("a").find((anchor) => anchor.getAttribute("href") === "#/tasks/t1")!;
  (link as unknown as { focus: () => void }).focus();

  buttonOf(root, "builder", "dinesh").fire("click");
  await page.settle();

  assert.deepEqual(needs(root).map((card) => card.find("h3")[0].textContent), ["Needed: reviewer"]);
  assert.equal(fake.activeElement?.id, "hire-need-reviewer-gilfoyle");
  stop();
});

test("when focus was on a link and no card is left at all, focus goes to the heading", async () => {
  const { root, stop } = open({ needs: [builderNeed], after: [] });
  const link = needs(root)[0].find("a").find((anchor) => anchor.getAttribute("href") === "#/tasks/t1")!;
  (link as unknown as { focus: () => void }).focus();

  buttonOf(root, "builder", "dinesh").fire("click");
  await page.settle();

  assert.equal(needs(root).length, 0);
  assert.equal(fake.activeElement?.tag, "h1");
  stop();
});
