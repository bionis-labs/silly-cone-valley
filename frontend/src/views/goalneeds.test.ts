import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalDetail, Hirable, Persona, TeamNeed } from "../api.ts";
import { decodeEvent } from "../events.ts";
import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";

const page = installPage();
const { region } = page;

const host: Persona = { id: "erlich", name: "Erlich", role: "host" };
const hirable: Hirable[] = [
  { id: "dinesh", name: "Dinesh", role: "builder", dismissed: false },
  { id: "bighead", name: "Big Head", role: "builder", dismissed: false },
  { id: "carla", name: "Carla", role: "builder", dismissed: false },
  { id: "gilfoyle", name: "Gilfoyle", role: "reviewer", dismissed: false },
  { id: "gabe", name: "Gabe", role: "builder", dismissed: true },
];

const item = (key: string) => ({ key, title: `Task ${key}`, objective: "Do it.", criteria: ["It works."], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: "" });

function detailOf(needs: TeamNeed[] | undefined, extra: Partial<Goal> = {}): GoalDetail {
  return {
    goal: blankGoal("g1", { project_id: "p", brief: "Build the limiter", state: "proposed", plan: { rationale: "Because.", items: [item("a"), item("b")], ...(needs === undefined ? {} : { team_needs: needs }) }, ...extra }),
    tasks: [],
    ship: null,
  };
}

type Reply = { status: number; body: unknown };
type Commands = (type: string, payload: Record<string, string>) => Reply;

const accept: Commands = (type, payload) => ({ status: 200, body: { accepted: true, result: type === "persona.hire" ? { id: payload.persona_id, name: hirable.find((person) => person.id === payload.persona_id)?.name ?? "", role: hirable.find((person) => person.id === payload.persona_id)?.role ?? "" } : {} } });

async function open(needs: TeamNeed[] | undefined, options: { people?: Persona[]; away?: Hirable[]; commands?: Commands; extra?: Partial<Goal> } = {}) {
  const commands = options.commands ?? accept;
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detailOf(needs, options.extra) }),
    "/api/v1/commands": () => {
      const call = JSON.parse(page.calls.at(-1)!.body) as { type: string; payload: Record<string, string> };
      return commands(call.type, call.payload);
    },
  });
  const store = new Store();
  store.setPersonas(options.people ?? [host]);
  store.setHirable(options.away ?? hirable);
  const root = new TestElement("section", page.fake);
  const stop = mountGoal(root as unknown as HTMLElement, store, "g1");
  await page.settle();
  return { root, store, stop };
}

const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });
const types = () => sent().map((call) => `${call.type}${call.payload.persona_id === undefined ? "" : ` ${call.payload.persona_id}`}`);
const block = (root: TestElement) => root.byId("goal-team-needs");
const approveHire = (root: TestElement) => root.byId("goal-approve-hire") as (TestElement & { disabled: boolean }) | null;
const alertOf = (root: TestElement) => root.find("p").find((node) => node.getAttribute("role") === "alert" && !node.hidden);
const approve = (root: TestElement) => root.byId("goal-approve") as TestElement & { disabled: boolean };

const twoBuilders: TeamNeed[] = [{ role: "builder", count: 2, reason: "the plan has 2 code tasks" }];

test("a plan with team needs shows them above the buttons in the host's words, the reason as plain text, and how many are on the floor", async () => {
  const { root, stop } = await open(twoBuilders, { people: [host, { id: "carla", name: "Carla", role: "builder" }] });

  const shown = block(root)!;
  assert.ok(shown.textContent.includes("Erlich would like 2 builders: the plan has 2 code tasks"));
  assert.ok(shown.textContent.includes("1 builder is on the floor, 1 more is needed."));
  const decide = root.find("section").find((node) => node.getAttribute("aria-label") === "Decide on the plan")!;
  assert.ok((decide.children as TestElement[]).includes(shown));
  const page = decide.parent as TestElement;
  const siblings = page.children as TestElement[];
  assert.ok(siblings.indexOf(decide) < siblings.findIndex((child) => child.getAttribute("aria-label") === "Plan decision"), "above the buttons");
  stop();
});

test("the host's reason is text and never markup", async () => {
  const { root, stop } = await open([{ role: "builder", count: 1, reason: "<img src=x onerror=alert(1)>" }]);

  assert.equal(root.find("img").filter((node) => node.getAttribute("src") === "x").length, 0);
  assert.ok(block(root)!.textContent.includes("<img src=x onerror=alert(1)>"));
  assert.ok(block(root)!.find("bdi").some((node) => node.textContent === "<img src=x onerror=alert(1)>"));
  stop();
});

test("Approve plan stays and Approve and hire sits next to it as the one primary button, with a line on who would be hired", async () => {
  const { root, stop } = await open(twoBuilders);

  const buttons = (approve(root).parent as TestElement).find("button").map((node) => node.textContent);
  assert.deepEqual(buttons.slice(0, 2), ["Approve plan", "Approve and hire"]);
  assert.equal(approveHire(root)!.className, "primary");
  assert.equal(approve(root).className, "", "one primary per card");
  assert.equal(approveHire(root)!.getAttribute("aria-describedby"), "goal-hire-preview");
  assert.equal(root.byId("goal-hire-preview")!.textContent, "Approve and hire brings Dinesh and Big Head onto the floor, then approves the plan.");
  stop();
});

test("plain Approve plan approves without hiring anyone", async () => {
  const { root, stop } = await open(twoBuilders);

  approve(root).fire("click");
  await page.settle();

  assert.deepEqual(types(), ["goal.approve"]);
  stop();
});

test("Approve and hire hires each missing person one by one in order and only then approves", async () => {
  const { root, store, stop } = await open(twoBuilders);

  approveHire(root)!.fire("click");
  await page.settle();

  assert.deepEqual(types(), ["persona.hire dinesh", "persona.hire bighead", "goal.approve"]);
  assert.equal(store.personaOf("dinesh")?.name, "Dinesh");
  assert.equal(store.personaOf("bighead")?.name, "Big Head");
  assert.equal(region.textContent, "The plan was approved. Dinesh and Big Head were hired.");
  stop();
});

test("with some of the role on the floor it hires only the rest", async () => {
  const { root, stop } = await open(twoBuilders, { people: [host, { id: "dinesh", name: "Dinesh", role: "builder" }], away: hirable.filter((person) => person.id !== "dinesh") });

  approveHire(root)!.fire("click");
  await page.settle();

  assert.deepEqual(types(), ["persona.hire bighead", "goal.approve"]);
  stop();
});

test("when a hire fails it stops, approves nothing and shows the engine's sentence with who stays hired", async () => {
  const { root, stop } = await open(twoBuilders, {
    commands: (type, payload) => (payload.persona_id === "bighead" ? { status: 409, body: { error: { code: "conflict", message: "Big Head is already on the floor." } } } : accept(type, payload)),
  });

  approveHire(root)!.fire("click");
  await page.settle();

  assert.deepEqual(types(), ["persona.hire dinesh", "persona.hire bighead"]);
  const failure = alertOf(root)!;
  assert.equal(failure.textContent, "Big Head is already on the floor. Dinesh was hired and stays on the floor. The plan was not approved.");
  assert.ok(!block(root)!.contains(failure), "it is the page's alert, so it stays visible when the card is gone");
  assert.equal(approve(root).disabled, false, "the owner can still approve without hiring");
  assert.equal(page.fake.activeElement?.id, "goal-approve-hire", "focus returns to the button that was pressed");
  stop();
});

test("a refused approval after the hires says so and keeps the hires", async () => {
  const { root, stop } = await open(twoBuilders, {
    commands: (type, payload) => (type === "goal.approve" ? { status: 409, body: { error: { code: "conflict", message: "The plan changed." } } } : accept(type, payload)),
  });

  approveHire(root)!.fire("click");
  await page.settle();

  assert.deepEqual(types(), ["persona.hire dinesh", "persona.hire bighead", "goal.approve"]);
  assert.match(alertOf(root)!.textContent, /Dinesh and Big Head were hired and stay on the floor\. The plan was not approved\.$/);
  stop();
});

test("when the office cannot take everyone it hires what fits, says what could not be hired and does not approve", async () => {
  const people = Array.from({ length: 15 }, (_, index) => ({ id: `p${index}`, name: `P${index}`, role: index === 0 ? "host" : "qa" }));
  const { root, stop } = await open([{ role: "builder", count: 3, reason: "r" }], { people });

  assert.ok(root.byId("goal-hire-preview")!.textContent.includes("The office has no free desk for 2 builders"));
  assert.equal(approveHire(root)!.textContent, "Hire who fits", "it is known that this will not approve, so the button does not say it will");
  assert.ok(!root.byId("goal-hire-preview")!.textContent.includes("then approves"));
  approveHire(root)!.fire("click");
  await page.settle();

  assert.deepEqual(types(), ["persona.hire dinesh"]);
  assert.equal(alertOf(root)!.textContent, "Dinesh was hired and stays on the floor. 2 builders could not be hired: the office has no free desk. The plan was not approved.");
  stop();
});

test("a full office offers no Approve and hire, and says why on the card", async () => {
  const people = Array.from({ length: 16 }, (_, index) => ({ id: `p${index}`, name: `P${index}`, role: index === 0 ? "host" : "qa" }));
  const { root, stop } = await open(twoBuilders, { people });

  assert.equal(approveHire(root), null);
  assert.ok(root.byId("goal-hire-preview")!.textContent.startsWith("The office has no free desk for 2 builders."));
  assert.ok(approve(root));
  stop();
});

test("needs the floor already meets show their status and no Approve and hire", async () => {
  const people = [host, { id: "dinesh", name: "Dinesh", role: "builder" }, { id: "bighead", name: "Big Head", role: "builder" }];
  const { root, stop } = await open(twoBuilders, { people });

  assert.ok(block(root)!.textContent.includes("2 builders are on the floor already."));
  assert.equal(approveHire(root), null);
  assert.equal(root.byId("goal-hire-preview"), null);
  stop();
});

test("a plan with an empty needs list or none at all shows no block and no Approve and hire", async () => {
  for (const needs of [[], undefined]) {
    const { root, stop } = await open(needs);

    assert.equal(block(root), null);
    assert.equal(approveHire(root), null);
    assert.ok(approve(root));
    stop();
  }
});

test("a double click on Approve and hire sends each command once, and the buttons are off while it runs", async () => {
  const { root, stop } = await open(twoBuilders);
  let release: () => void = () => {};
  page.gate = new Promise((resolve) => void (release = resolve));

  approveHire(root)!.fire("click");
  assert.equal(approveHire(root)!.disabled, true);
  assert.equal(approve(root).disabled, true);
  approveHire(root)!.fire("click");
  release();
  await page.settle();

  assert.deepEqual(types(), ["persona.hire dinesh", "persona.hire bighead", "goal.approve"]);
  stop();
});

test("a plan whose tasks need a role nobody holds still shows the engine's reason and plain Approve", async () => {
  const reason = "The plan has a builder task and nobody on the floor is a builder; hiring is your call, so the plan waits for you";
  const { root, stop } = await open(undefined, { extra: { auto_approval: { checked: true, reason, held_until: null, approved_by: "", note: "" } } });

  assert.ok(root.textContent.includes(`${reason}.`));
  assert.ok(approve(root));
  stop();
});

test("a held plan has no Approve and hire, because a plan that waits for hires is never held", async () => {
  const until = new Date(Date.now() + 120000).toISOString();
  const { root, stop } = await open(twoBuilders, { extra: { auto_approval: { checked: true, reason: "", held_until: until, approved_by: "", note: "" } } });

  assert.equal(approveHire(root), null);
  stop();
});

test("with nobody left in the cast it hires everyone it can, approves, and the announcement says who was hired and which need stayed open", async () => {
  const { root, stop } = await open([{ role: "builder", count: 1, reason: "r" }, { role: "reviewer", count: 2, reason: "r" }], { away: hirable.filter((person) => person.role !== "builder" || person.id === "dinesh") });

  assert.ok(root.byId("goal-hire-preview")!.textContent.includes("Nobody is left in the cast for 1 reviewer, so the plan is approved without them."));
  approveHire(root)!.fire("click");
  await page.settle();

  assert.deepEqual(types(), ["persona.hire dinesh", "persona.hire gilfoyle", "goal.approve"]);
  assert.equal(region.textContent, "The plan was approved. Dinesh and Gilfoyle were hired. Nobody was left to hire for 1 reviewer.");
  assert.equal(alertOf(root), undefined);
  stop();
});

test("someone hired in another window while the card was open is skipped and the rest goes on", async () => {
  const { root, store, stop } = await open(twoBuilders);
  store.hired({ id: "dinesh", name: "Dinesh", role: "builder" });
  const afterOtherWindow = approveHire(root)!;

  afterOtherWindow.fire("click");
  await page.settle();

  assert.deepEqual(types(), ["persona.hire bighead", "goal.approve"]);
  stop();
});

test("the sentence of a stopped sequence stays through a reload of the same plan and goes when the plan changes", async () => {
  const { root, store, stop } = await open(twoBuilders, { commands: (type, payload) => (payload.persona_id === "bighead" ? { status: 409, body: { error: { code: "conflict", message: "Big Head is already on the floor." } } } : accept(type, payload)) });
  approveHire(root)!.fire("click");
  await page.settle();
  const at = "2026-12-03T12:00:00Z";
  assert.ok(alertOf(root));

  store.ingest(decodeEvent({ seq: 1, type: "goal.auto_approval_stopped", v: 1, at, data: { goal_id: "g1" } })!);
  await page.settle();
  assert.ok(alertOf(root), "the same plan, so the sentence stays");

  page.answers["/api/v1/snapshot/goal/"] = () => ({ status: 200, body: detailOf(twoBuilders, { plan: { rationale: "Changed.", items: [item("a")], team_needs: twoBuilders } }) });
  store.ingest(decodeEvent({ seq: 2, type: "goal.auto_approval_stopped", v: 1, at, data: { goal_id: "g1" } })!);
  await page.settle();

  assert.equal(alertOf(root), undefined);
  stop();
});

test("when the goal left the proposed state while the hires ran, the sentence stays visible even though the plan card is gone", async () => {
  const { root, stop } = await open(twoBuilders, { commands: (type, payload) => (type === "goal.approve" ? { status: 409, body: { error: { code: "conflict", message: "The goal was cancelled." } } } : accept(type, payload)) });
  page.answers["/api/v1/snapshot/goal/"] = () => ({ status: 200, body: detailOf(twoBuilders, { state: "cancelled" }) });

  approveHire(root)!.fire("click");
  await page.settle();

  assert.equal(approveHire(root), null, "the plan card is gone");
  assert.match(alertOf(root)!.textContent, /The plan was not approved\.$/);
  stop();
});
