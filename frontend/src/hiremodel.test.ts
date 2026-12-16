import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Goal, Hirable, HireNeed, Persona } from "./api.ts";
import { approvedLine, approveAndHire, candidatesLabel, canApproveAndHire, hireButtonLabel, emptyFloorLine, emptyFloorSign, entryOf, hireCardsOf, hireListOf, hirePlanOf, hiringNeeded, hirePreview, listOf, needsOf, officeFullLine, roleLine, roleNoun, hireCount } from "./hiremodel.ts";
import { team } from "./testing/floorkit.ts";

const cast = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const hirableOf = (...ids: string[]): Hirable[] => ids.map((id) => ({ id, name: cast.find((person) => person.id === id)!.name, role: cast.find((person) => person.id === id)!.role, dismissed: false }));
const sentHome = (...ids: string[]): Hirable[] => hirableOf(...ids).map((person) => ({ ...person, dismissed: true }));
const floorOf = (count: number, role = "builder"): Persona[] => Array.from({ length: count }, (_, index) => ({ id: `p${index}`, name: `P${index}`, role: index === 0 ? "host" : role }));

test("the list puts the people sent home first, because they are the likelier hire, then the people never hired, each in the order the engine gave", () => {
  const view = hireListOf([...sentHome("richard"), ...hirableOf("dinesh", "bighead"), ...sentHome("carla"), ...hirableOf("gilfoyle")], 2);

  assert.deepEqual(view.entries.map((entry) => entry.id), ["richard", "carla", "dinesh", "bighead", "gilfoyle"]);
  assert.deepEqual(view.entries.map((entry) => entry.sentHome), [true, true, false, false, false]);
});

test("a card says who it is: a verb-first label with the name, the role in words and one line on what that role does", () => {
  const entry = entryOf({ id: "bighead", name: "Big Head", role: "builder", dismissed: false });

  assert.equal(entry.label, "Hire Big Head");
  assert.equal(entry.roleTitle, "Builder");
  assert.equal(entry.line, "Builders write code in a task's own git worktree, or in place in a folder.");
  assert.equal(entry.announce, "Big Head is on the floor.");
  assert.equal(entryOf({ id: "bighead", name: "Big Head", role: "builder", dismissed: true }).announce, "Big Head is back on the floor.");
});

test("every role of the cast has its own plain line, and the roles that take no tasks say so, and the rest say which kinds", () => {
  const roles = [...new Set(cast.map((person) => person.role))];

  assert.equal(new Set(roles.map(roleLine)).size, roles.length);
  assert.equal(roleLine("reviewer"), "Reviewers check a task's work before it merges.");
  assert.equal(roleLine("pm"), "PMs take document and research tasks.");
  assert.equal(roleLine("qa"), "QA people take code and document tasks.");
  assert.equal(roleLine("someone-new"), "Someone-news take no tasks. Talk to them, or open a war room with them.");
  for (const role of roles) assert.doesNotMatch(roleLine(role), /!|\$/);
});

test("the summary counts who can be hired and the desks that are free", () => {
  assert.equal(hireListOf(hirableOf("dinesh", "bighead"), 3).line, "2 people can be hired. 13 desks are free.");
  assert.equal(hireListOf(hirableOf("dinesh"), 15).line, "1 person can be hired. 1 desk is free.");
  assert.equal(hireListOf([], 4).line, "Everyone is on the floor.");
});

test("a full office offers nobody and says so in one line", () => {
  const view = hireListOf(hirableOf("dinesh", "bighead"), 16);

  assert.deepEqual(view.entries, []);
  assert.equal(view.full, true);
  assert.equal(view.line, officeFullLine);
  assert.equal(officeFullLine, "The office is full: all 16 desks are taken. Send someone home from the Team page to make room.");
  assert.equal(hireListOf(hirableOf("dinesh"), 15).full, false);
});

test("the hire count says how many can be hired, or that the office is full", () => {
  assert.equal(hireCount(hireListOf(hirableOf("dinesh", "bighead"), 2)), "2 available");
  assert.equal(hireCount(hireListOf(hirableOf("dinesh"), 2)), "1 available");
  assert.equal(hireCount(hireListOf(hirableOf("dinesh"), 16)), "Office full");
  assert.equal(hireCount(hireListOf([], 2)), "0 available");
});

test("hiring is needed while the board has a role waiting for someone, or a plan awaiting approval asks for people nobody on the floor is", () => {
  const roster = [{ role: "host" }];
  const need = { role: "builder", count: 1, reason: "to build" };
  const plan = (state: string, needs: typeof need[]) => ({ state, plan: { team_needs: needs } }) as Pick<Goal, "state" | "plan">;
  const hire: HireNeed = { role: "reviewer", reason: "", tasks: [], candidates: [] };

  assert.equal(hiringNeeded([], [], roster), false);
  assert.equal(hiringNeeded([hire], [], roster), true);
  assert.equal(hiringNeeded([], [plan("proposed", [need])], roster), true);
  assert.equal(hiringNeeded([], [plan("proposed", [need])], [...roster, { role: "builder" }]), false, "the builder is already on the floor");
  assert.equal(hiringNeeded([], [plan("running", [need])], roster), false, "a plan that already runs is not asking");
  assert.equal(hiringNeeded([], [plan("proposed", [])], roster), false);
  const unstaffed = { state: "proposed", plan: { items: [{ role: "builder" }] } } as unknown as Pick<Goal, "state" | "plan">;
  assert.equal(hiringNeeded([], [unstaffed], roster), true, "a task for a role nobody holds is an unmet need even when the plan did not list it");
  assert.equal(hiringNeeded([], [unstaffed], [...roster, { role: "builder" }]), false);
  const consulted = { state: "proposed", plan: { items: [{ role: "builder", review: { level: "full", by: "host", reason: "", consults: [{ role: "ux", ask: "Empty state?" }] } }] } } as unknown as Pick<Goal, "state" | "plan">;
  assert.equal(hiringNeeded([], [consulted], [...roster, { role: "builder" }]), true, "a consult role nobody holds is an unmet need");
  assert.equal(hiringNeeded([], [consulted], [...roster, { role: "builder" }, { role: "ux" }]), false);
});

test("the empty Floor names the host and says how people get hired, and only for a team of the host alone with no goals", () => {
  const host = { role: "host" };

  assert.equal(emptyFloorLine([host], 0, "Erlich"), "Your team is just you and Erlich. Hire people for the empty desks, or let Erlich ask for them when a goal needs them.");
  assert.equal(emptyFloorLine([host], 1, "Erlich"), "");
  assert.equal(emptyFloorLine([host, { role: "builder" }], 0, "Erlich"), "");
  assert.equal(emptyFloorLine([], 0, "Erlich"), "");
  assert.equal(emptyFloorLine([{ role: "builder" }], 0, "Erlich"), "");
});

test("the Map's sign for an empty office names the host, says the desks fill by hiring, and shows for exactly the team the List's line shows for", () => {
  const host = { role: "host" };

  assert.deepEqual(emptyFloorSign([host], 0, "Celeste"), { title: "Just you and Celeste so far", body: "Desks fill as you hire people. Celeste can also ask for them when a goal needs them." });
  for (const [roster, goals] of [[[host], 1], [[host, { role: "builder" }], 0], [[], 0], [[{ role: "builder" }], 0]] as const) {
    assert.equal(emptyFloorSign([...roster], goals, "Erlich"), null);
    assert.equal(emptyFloorLine([...roster], goals, "Erlich"), "");
  }
});

test("role words are singular and plural, with the odd ones spelled out", () => {
  assert.equal(roleNoun("builder", 1), "builder");
  assert.equal(roleNoun("builder", 2), "builders");
  assert.equal(roleNoun("qa", 1), "QA person");
  assert.equal(roleNoun("qa", 3), "QA people");
  assert.equal(roleNoun("pm", 2), "PMs");
  assert.equal(listOf([]), "");
  assert.equal(listOf(["A"]), "A");
  assert.equal(listOf(["A", "B"]), "A and B");
  assert.equal(listOf(["A", "B", "C"]), "A, B and C");
});

test("a plan's need reads as the host asks for it and says how many are on the floor already", () => {
  const roster = [{ role: "host" }, { role: "builder" }];
  const [two, three, none] = needsOf(
    [{ role: "builder", count: 2, reason: "the plan has 3 code tasks" }, { role: "builder", count: 1, reason: "r" }, { role: "reviewer", count: 1, reason: "to read it" }],
    roster,
    "Erlich",
  );

  assert.equal(two.ask, "Erlich would like 2 builders:");
  assert.equal(two.reason, "the plan has 3 code tasks");
  assert.equal(two.status, "1 builder is on the floor, 1 more is needed.");
  assert.equal(two.missing, 1);
  assert.equal(three.status, "1 builder is on the floor already.");
  assert.equal(three.missing, 0);
  assert.equal(none.ask, "Erlich would like 1 reviewer:");
  assert.equal(none.status, "No reviewer is on the floor, 1 is needed.");
  assert.deepEqual(needsOf([], roster, "Erlich"), []);
});

test("the hiring plan takes the first cast members of the role, then the people sent home, until the count is met", () => {
  const plan = hirePlanOf([{ role: "builder", count: 3, reason: "r" }], [{ role: "host" }, { role: "builder" }], [...sentHome("carla"), ...hirableOf("dinesh", "bighead", "gilfoyle")]);

  assert.deepEqual(plan.steps.map((step) => step.id), ["dinesh", "bighead"]);
  assert.deepEqual([plan.desks, plan.cast], [[], []]);
  assert.equal(plan.missing, 2);

  const back = hirePlanOf([{ role: "builder", count: 3, reason: "r" }], [{ role: "host" }], [...sentHome("carla"), ...hirableOf("dinesh", "bighead")]);
  assert.deepEqual(back.steps.map((step) => step.id), ["dinesh", "bighead", "carla"]);
});

test("a plan with several roles hires each in turn, never picks anyone twice, and says the cast ran out", () => {
  const plan = hirePlanOf(
    [{ role: "builder", count: 2, reason: "r" }, { role: "reviewer", count: 1, reason: "r" }, { role: "builder", count: 2, reason: "again" }],
    [{ role: "host" }],
    hirableOf("dinesh", "bighead", "carla", "gilfoyle"),
  );

  assert.deepEqual(plan.steps.map((step) => step.id), ["dinesh", "bighead", "gilfoyle", "carla"]);
  assert.deepEqual(plan.cast, [{ role: "builder", count: 1 }]);
  assert.deepEqual(plan.desks, []);
});

test("an empty needs list and needs already met plan no hires", () => {
  assert.deepEqual(hirePlanOf([], [{ role: "host" }], hirableOf("dinesh")), { steps: [], desks: [], cast: [], missing: 0 });
  assert.equal(canApproveAndHire(hirePlanOf([{ role: "builder", count: 1, reason: "r" }], [{ role: "host" }, { role: "builder" }], hirableOf("dinesh"))), false);
});

test("the 16 desk limit hires as many as fit, and the preview says it stops there", () => {
  const plan = hirePlanOf([{ role: "builder", count: 4, reason: "r" }], floorOf(14, "qa"), hirableOf("dinesh", "bighead", "carla", "gabe"));

  assert.deepEqual(plan.steps.map((step) => step.id), ["dinesh", "bighead"]);
  assert.deepEqual(plan.desks, [{ role: "builder", count: 2 }]);
  assert.deepEqual(plan.cast, []);
  assert.equal(
    hirePreview(plan),
    "Hire who fits brings Dinesh and Big Head onto the floor and stops there. The office has no free desk for 2 builders, so the plan is not approved and you decide.",
  );
  assert.equal(hireButtonLabel(plan), "Hire who fits", "the button says what it will do, and it will not approve");
  assert.doesNotMatch(hirePreview(plan), /then approves/);
  assert.equal(hireButtonLabel(hirePlanOf([{ role: "builder", count: 1, reason: "r" }], [{ role: "host" }], hirableOf("dinesh"))), "Approve and hire");
});

test("when the cast has nobody left the preview says so and says the plan is approved without them", () => {
  const plan = hirePlanOf([{ role: "builder", count: 1, reason: "r" }, { role: "reviewer", count: 2, reason: "r" }], [{ role: "host" }], hirableOf("dinesh", "gilfoyle"));

  assert.deepEqual(plan.steps.map((step) => step.id), ["dinesh", "gilfoyle"]);
  assert.deepEqual(plan.cast, [{ role: "reviewer", count: 1 }]);
  assert.equal(canApproveAndHire(plan), true);
  assert.equal(hirePreview(plan), "Approve and hire brings Dinesh and Gilfoyle onto the floor, then approves the plan. Nobody is left in the cast for 1 reviewer, so the plan is approved without them.");
});

test("when both limits apply the preview names both, and says nobody is left in the cast either", () => {
  const plan = hirePlanOf([{ role: "builder", count: 3, reason: "r" }, { role: "reviewer", count: 1, reason: "r" }], floorOf(15, "qa"), hirableOf("dinesh", "bighead"));

  assert.deepEqual(plan.desks, [{ role: "builder", count: 1 }]);
  assert.deepEqual(plan.cast, [{ role: "builder", count: 1 }, { role: "reviewer", count: 1 }]);
  assert.equal(
    hirePreview(plan),
    "Hire who fits brings Dinesh onto the floor and stops there. The office has no free desk for 1 builder, so the plan is not approved and you decide. Nobody is left in the cast for 1 builder and 1 reviewer either.",
  );
});

test("a full office plans nothing and the preview points to the Team page", () => {
  const plan = hirePlanOf([{ role: "reviewer", count: 1, reason: "r" }], floorOf(16, "qa"), hirableOf("gilfoyle"));

  assert.deepEqual(plan.steps, []);
  assert.equal(canApproveAndHire(plan), false);
  assert.equal(hirePreview(plan), "The office has no free desk for 1 reviewer. Send someone home on the Team page to make room, or approve the plan and let the work wait.");
});

test("nobody at all in the cast plans nothing and says to approve and let the work wait", () => {
  const plan = hirePlanOf([{ role: "reviewer", count: 1, reason: "r" }], [{ role: "host" }], []);

  assert.deepEqual(plan.steps, []);
  assert.equal(hirePreview(plan), "Nobody is left in the cast for 1 reviewer. Approve the plan and that work waits, or add a persona of your own on the Team page.");
  assert.doesNotMatch(hirePreview(plan), /is approved/, "nothing is approved by this plan, so the text must not read as if it were");
});

function deps(overrides: { hire?: (id: string) => Promise<unknown>; approve?: () => Promise<unknown>; onFloor?: (id: string) => boolean } = {}) {
  const calls: string[] = [];
  return {
    calls,
    deps: {
      hire: async (id: string) => {
        calls.push(`hire ${id}`);
        await overrides.hire?.(id);
      },
      approve: async () => {
        calls.push("approve");
        await overrides.approve?.();
      },
      onFloor: overrides.onFloor ?? (() => false),
      hireRefusal: (error: unknown) => (error as Error).message,
      approveRefusal: (error: unknown) => `approve: ${(error as Error).message}`,
    },
  };
}

const twoBuilders = hirePlanOf([{ role: "builder", count: 2, reason: "r" }, { role: "reviewer", count: 1, reason: "r" }], [{ role: "host" }], hirableOf("dinesh", "bighead", "gilfoyle"));

test("Approve and hire hires one by one in order and approves only after the last hire", async () => {
  const { calls, deps: run } = deps();

  const outcome = await approveAndHire(twoBuilders, run);

  assert.deepEqual(calls, ["hire dinesh", "hire bighead", "hire gilfoyle", "approve"]);
  assert.deepEqual(outcome, { kind: "approved", hired: ["Dinesh", "Big Head", "Gilfoyle"], unfilled: [] });
});

test("someone already hired in another window is skipped, and the sequence goes on", async () => {
  const { calls, deps: run } = deps({ onFloor: (id) => id === "bighead" });

  const outcome = await approveAndHire(twoBuilders, run);

  assert.deepEqual(calls, ["hire dinesh", "hire gilfoyle", "approve"]);
  assert.deepEqual(outcome, { kind: "approved", hired: ["Dinesh", "Gilfoyle"], unfilled: [] });
});

test("a hire that fails stops the sequence, approves nothing and says who stays hired", async () => {
  const { calls, deps: run } = deps({
    hire: async (id) => {
      if (id === "bighead") throw new Error("Big Head is already on the floor.");
    },
  });

  const outcome = await approveAndHire(twoBuilders, run);

  assert.deepEqual(calls, ["hire dinesh", "hire bighead"]);
  assert.deepEqual(outcome, { kind: "stopped", hired: ["Dinesh"], sentence: "Big Head is already on the floor. Dinesh was hired and stays on the floor. The plan was not approved." });
});

test("a first hire that fails says only the engine's sentence and that nothing was approved", async () => {
  const { calls, deps: run } = deps({
    hire: async () => {
      throw new Error("The office has no free desk.");
    },
  });

  const outcome = await approveAndHire(twoBuilders, run);

  assert.deepEqual(calls, ["hire dinesh"]);
  assert.deepEqual(outcome, { kind: "stopped", hired: [], sentence: "The office has no free desk. The plan was not approved." });
});

test("with the office too small it hires what fits, names what could not be hired and does not approve", async () => {
  const plan = hirePlanOf([{ role: "builder", count: 4, reason: "r" }], floorOf(14, "qa"), hirableOf("dinesh", "bighead", "carla", "gabe"));
  const { calls, deps: run } = deps();

  const outcome = await approveAndHire(plan, run);

  assert.deepEqual(calls, ["hire dinesh", "hire bighead"]);
  assert.deepEqual(outcome, { kind: "stopped", hired: ["Dinesh", "Big Head"], sentence: "Dinesh and Big Head were hired and stay on the floor. 2 builders could not be hired: the office has no free desk. The plan was not approved." });
});

test("with nobody left in the cast it hires everyone it can, approves anyway and says which need stayed open", async () => {
  const plan = hirePlanOf([{ role: "builder", count: 1, reason: "r" }, { role: "reviewer", count: 2, reason: "r" }], [{ role: "host" }], hirableOf("dinesh", "gilfoyle"));
  const { calls, deps: run } = deps();

  const outcome = await approveAndHire(plan, run);

  assert.deepEqual(calls, ["hire dinesh", "hire gilfoyle", "approve"]);
  assert.deepEqual(outcome, { kind: "approved", hired: ["Dinesh", "Gilfoyle"], unfilled: [{ role: "reviewer", count: 1 }] });
  assert.equal(approvedLine(outcome), "The plan was approved. Dinesh and Gilfoyle were hired. Nobody was left to hire for 1 reviewer.");
});

test("the success line says who was hired, or only that the plan was approved when nobody was", () => {
  assert.equal(approvedLine({ kind: "approved", hired: ["Dinesh"], unfilled: [] }), "The plan was approved. Dinesh was hired.");
  assert.equal(approvedLine({ kind: "approved", hired: [], unfilled: [] }), "The plan was approved.");
});

test("a refused approval after the hires keeps the hires and says the plan was not approved", async () => {
  const { calls, deps: run } = deps({
    approve: async () => {
      throw new Error("The plan changed.");
    },
  });

  const outcome = await approveAndHire(twoBuilders, run);

  assert.equal(calls.at(-1), "approve");
  assert.deepEqual(outcome, { kind: "stopped", hired: ["Dinesh", "Big Head", "Gilfoyle"], sentence: "approve: The plan changed. Dinesh, Big Head and Gilfoyle were hired and stay on the floor. The plan was not approved." });
});

test("a Hire need becomes a card with its reason, the first three waiting tasks and the candidates in the engine's order", () => {
  const need: HireNeed = {
    role: "builder",
    reason: "4 tasks are waiting for a builder.",
    tasks: [1, 2, 3, 4].map((n) => ({ id: `t${n}`, title: `Task ${n}` })),
    candidates: ["dinesh", "carla", "ghost"],
  };

  const [card] = hireCardsOf([need], [...hirableOf("carla", "dinesh"), ...sentHome("richard")], 3);

  assert.equal(card.title, "Needed: builder");
  assert.equal(card.reason, "4 tasks are waiting for a builder.");
  assert.deepEqual(card.waiting.map((task) => task.title), ["Task 1", "Task 2", "Task 3"]);
  assert.equal(card.moreWaiting, 1);
  assert.deepEqual(card.candidates.map((entry) => entry.label), ["Hire Dinesh", "Hire Carla"], "someone who is no longer hirable is left out");
  assert.equal(card.line, "");
});

test("a Hire card for a full office offers nobody and says so, and one with nobody left says that", () => {
  const need: HireNeed = { role: "reviewer", reason: "1 task is waiting for a reviewer.", tasks: [{ id: "t", title: "T" }], candidates: ["gilfoyle"] };

  const [full] = hireCardsOf([need], hirableOf("gilfoyle"), 16);
  const [nobody] = hireCardsOf([need], [], 5);

  assert.deepEqual(full.candidates, []);
  assert.equal(full.full, true);
  assert.equal(full.line, officeFullLine);
  assert.deepEqual(nobody.candidates, []);
  assert.equal(nobody.line, "Nobody of this role is left to hire. Add a persona of your own on the Team page.");
});

test("the candidates of a Hire card are named by role in plain words", () => {
  assert.equal(candidatesLabel("builder"), "Builders you can hire");
  assert.equal(candidatesLabel("qa"), "QA people you can hire");
});
