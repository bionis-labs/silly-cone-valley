import type { Goal, Hirable, HireNeed, Persona, TeamNeed } from "./api.ts";
import type { Look } from "./voxel.js";
import { roleFacts } from "./profilemodel.ts";
import { deskCount } from "./teammodel.ts";
import { kindsOfRole, takesLine } from "./kindroles.ts";

const nouns: Record<string, [string, string]> = {
  host: ["host", "hosts"],
  architect: ["architect", "architects"],
  builder: ["builder", "builders"],
  reviewer: ["reviewer", "reviewers"],
  researcher: ["researcher", "researchers"],
  pm: ["PM", "PMs"],
  qa: ["QA person", "QA people"],
  legal: ["legal person", "legal people"],
  growth: ["growth person", "growth people"],
  devops: ["DevOps person", "DevOps people"],
  ux: ["UX person", "UX people"],
};

export const roleNoun = (role: string, count: number): string => {
  const [one, many] = nouns[role] ?? [role, `${role}s`];
  return count === 1 ? one : many;
};

export const capital = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1);

export const hireTitle = (role: string): string => `Needed: ${roleNoun(role, 1)}`;

export function roleLine(role: string): string {
  switch (role) {
    case "host":
      return "Hosts turn your goals into plans.";
    case "architect":
      return "Architects write documents in a task's own git worktree, or in place in a folder.";
    case "builder":
      return "Builders write code in a task's own git worktree, or in place in a folder.";
    case "reviewer":
      return "Reviewers check a task's work before it merges.";
    case "researcher":
      return "Researchers search the web and hand in a report with its sources.";
    default:
      return kindsOfRole(role).length === 0
        ? `${capital(roleNoun(role, 2))} take no tasks. Talk to them, or open a war room with them.`
        : `${capital(roleNoun(role, 2))} take ${takesLine(role)}.`;
  }
}

export const candidatesLabel = (role: string): string => `${capital(roleNoun(role, 2))} you can hire`;

export const listOf = (names: string[]): string => (names.length < 2 ? (names[0] ?? "") : `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`);

export type HireEntry = { id: string; name: string; role: string; roleTitle: string; line: string; sentHome: boolean; label: string; announce: string; look?: Look };

export function entryOf(person: Hirable): HireEntry {
  return {
    id: person.id,
    name: person.name,
    role: person.role,
    roleTitle: roleFacts[person.role]?.title ?? person.role,
    line: roleLine(person.role),
    sentHome: person.dismissed,
    label: `Hire ${person.name}`,
    announce: person.dismissed ? `${person.name} is back on the floor.` : `${person.name} is on the floor.`,
    ...(person.look === undefined ? {} : { look: person.look }),
  };
}

export const sentHomeWords = "Sent home";
export const sentHomeLine = "Their history and memory are kept.";

export const officeFullLine = `The office is full: all ${deskCount} desks are taken. Send someone home from the Team page to make room.`;

export const hireOrder = (hirable: Hirable[]): Hirable[] => [...hirable.filter((person) => !person.dismissed), ...hirable.filter((person) => person.dismissed)];

export function hireFor(role: string, hirable: Hirable[], floorCount: number): HireEntry | null {
  const person = floorCount >= deskCount ? undefined : hireOrder(hirable).find((candidate) => candidate.role === role);
  return person === undefined ? null : entryOf(person);
}

export type HireListView = { entries: HireEntry[]; full: boolean; line: string };

export function hireListOf(hirable: Hirable[], floorCount: number): HireListView {
  const full = floorCount >= deskCount;
  if (full) return { entries: [], full, line: officeFullLine };
  const entries = [...hirable.filter((person) => person.dismissed), ...hirable.filter((person) => !person.dismissed)].map(entryOf);
  if (entries.length === 0) return { entries, full, line: "Everyone is on the floor." };
  const free = deskCount - floorCount;
  return { entries, full, line: `${entries.length} ${entries.length === 1 ? "person" : "people"} can be hired. ${free} ${free === 1 ? "desk is" : "desks are"} free.` };
}

export function hiringNeeded(hires: HireNeed[], goals: Pick<Goal, "state" | "plan">[], roster: Pick<Persona, "role">[]): boolean {
  if (hires.length > 0) return true;
  return goals.some(
    (goal) => goal.state === "proposed" && ((goal.plan.team_needs ?? []).some(({ role, count }) => count > onFloor(roster, role)) || (goal.plan.items ?? []).some(({ role, review }) => onFloor(roster, role) === 0 || (review?.consults ?? []).some((c) => onFloor(roster, c.role) === 0))),
  );
}

export const hireCount = (view: HireListView): string => (view.full ? "Office full" : `${view.entries.length} available`);

const aloneWithHost = (roster: Pick<Persona, "role">[], goalCount: number): boolean => roster.length === 1 && roster[0].role === "host" && goalCount === 0;

export function emptyFloorLine(roster: Pick<Persona, "role">[], goalCount: number, host: string): string {
  if (!aloneWithHost(roster, goalCount)) return "";
  return `Your team is just you and ${host}. Hire people for the empty desks, or let ${host} ask for them when a goal needs them.`;
}

export type EmptySign = { title: string; body: string };

export const emptyFloorSign = (roster: Pick<Persona, "role">[], goalCount: number, host: string): EmptySign | null =>
  aloneWithHost(roster, goalCount) ? { title: `Just you and ${host} so far`, body: `Desks fill as you hire people. ${host} can also ask for them when a goal needs them.` } : null;

export type HireCard = { role: string; title: string; reason: string; waiting: { id: string; title: string }[]; moreWaiting: number; candidates: HireEntry[]; full: boolean; line: string };

const waitingShown = 3;

export function hireCardsOf(needs: HireNeed[], hirable: Hirable[], floorCount: number): HireCard[] {
  const full = floorCount >= deskCount;
  return needs.map((need) => {
    const candidates = full ? [] : need.candidates.flatMap((id) => hirable.filter((person) => person.id === id).map(entryOf));
    const line = full ? officeFullLine : candidates.length === 0 ? "Nobody of this role is left to hire. Add a persona of your own on the Team page." : "";
    return {
      role: need.role,
      title: hireTitle(need.role),
      reason: need.reason,
      waiting: need.tasks.slice(0, waitingShown),
      moreWaiting: Math.max(0, need.tasks.length - waitingShown),
      candidates,
      full,
      line,
    };
  });
}

export type NeedView = { role: string; count: number; reason: string; have: number; missing: number; ask: string; status: string };

export const articled = (noun: string): string => `${/^[aeiou]/i.test(noun) ? "an" : "a"} ${noun}`;

const onFloor = (roster: Pick<Persona, "role">[], role: string): number => roster.filter((person) => person.role === role).length;

export function needsOf(needs: TeamNeed[], roster: Pick<Persona, "role">[], host: string): NeedView[] {
  return needs.map(({ role, count, reason }) => {
    const have = onFloor(roster, role);
    const missing = Math.max(0, count - have);
    const status =
      have === 0
        ? `No ${roleNoun(role, 1)} is on the floor, ${count} ${count === 1 ? "is" : "are"} needed.`
        : missing === 0
          ? `${have} ${roleNoun(role, have)} ${have === 1 ? "is" : "are"} on the floor already.`
          : `${have} ${roleNoun(role, have)} ${have === 1 ? "is" : "are"} on the floor, ${missing} more ${missing === 1 ? "is" : "are"} needed.`;
    return { role, count, reason, have, missing, ask: `${host} would like ${count} ${roleNoun(role, count)}:`, status };
  });
}

export type HireStep = { id: string; name: string; role: string };
export type Unhired = { role: string; count: number };
export type HirePlan = { steps: HireStep[]; desks: Unhired[]; cast: Unhired[]; missing: number };

export function hirePlanOf(needs: TeamNeed[], roster: Pick<Persona, "role">[], hirable: Hirable[]): HirePlan {
  const room = Math.max(0, deskCount - roster.length);
  const ordered = hireOrder(hirable);
  const steps: HireStep[] = [];
  const desks: Unhired[] = [];
  const cast: Unhired[] = [];
  let missing = 0;
  for (const { role, count } of needs) {
    const lacking = Math.max(0, count - onFloor(roster, role));
    missing += lacking;
    const candidates = ordered.filter((person) => person.role === role && !steps.some((step) => step.id === person.id)).slice(0, lacking);
    let noDesk = 0;
    for (const person of candidates) {
      if (steps.length >= room) noDesk += 1;
      else steps.push({ id: person.id, name: person.name, role });
    }
    if (noDesk > 0) desks.push({ role, count: noDesk });
    if (lacking > candidates.length) cast.push({ role, count: lacking - candidates.length });
  }
  return { steps, desks, cast, missing };
}

const gapWords = (gaps: Unhired[]): string => listOf(gaps.map(({ role, count }) => `${count} ${roleNoun(role, count)}`));

export const hireButtonLabel = (plan: HirePlan): string => (plan.desks.length > 0 ? "Hire who fits" : "Approve and hire");

export function hirePreview(plan: HirePlan): string {
  const names = listOf(plan.steps.map((step) => step.name));
  const noCast = plan.cast.length === 0 ? "" : plan.desks.length > 0 ? `Nobody is left in the cast for ${gapWords(plan.cast)} either.` : `Nobody is left in the cast for ${gapWords(plan.cast)}.`;
  if (plan.desks.length > 0) {
    const noDesk = `The office has no free desk for ${gapWords(plan.desks)}, so the plan is not approved and you decide.`;
    if (plan.steps.length > 0) return joined(`Hire who fits brings ${names} onto the floor and stops there.`, noDesk, noCast);
    return joined(`The office has no free desk for ${gapWords(plan.desks)}.`, noCast, "Send someone home on the Team page to make room, or approve the plan and let the work wait.");
  }
  if (plan.steps.length > 0) return joined(`Approve and hire brings ${names} onto the floor, then approves the plan.`, noCast === "" ? "" : `${noCast.slice(0, -1)}, so the plan is approved without them.`);
  return joined(noCast, "Approve the plan and that work waits, or add a persona of your own on the Team page.");
}

export const canApproveAndHire = (plan: HirePlan): boolean => plan.steps.length > 0;

export type HireDeps = {
  hire: (id: string) => Promise<unknown>;
  approve: () => Promise<unknown>;
  onFloor: (id: string) => boolean;
  hireRefusal: (error: unknown) => string;
  approveRefusal: (error: unknown) => string;
};
export type HireOutcome = { kind: "approved"; hired: string[]; unfilled: Unhired[] } | { kind: "stopped"; hired: string[]; sentence: string };

const hiredLine = (hired: string[]): string => (hired.length === 0 ? "" : `${listOf(hired)} ${hired.length === 1 ? "was" : "were"} hired and ${hired.length === 1 ? "stays" : "stay"} on the floor.`);

const joined = (...parts: string[]): string => parts.filter((part) => part !== "").join(" ");

export async function approveAndHire(plan: HirePlan, deps: HireDeps): Promise<HireOutcome> {
  const hired: string[] = [];
  for (const step of plan.steps) {
    if (deps.onFloor(step.id)) continue;
    try {
      await deps.hire(step.id);
    } catch (error) {
      return { kind: "stopped", hired, sentence: joined(deps.hireRefusal(error), hiredLine(hired), "The plan was not approved.") };
    }
    hired.push(step.name);
  }
  if (plan.desks.length > 0) {
    return { kind: "stopped", hired, sentence: joined(hiredLine(hired), `${capital(gapWords(plan.desks))} could not be hired: the office has no free desk.`, "The plan was not approved.") };
  }
  try {
    await deps.approve();
  } catch (error) {
    return { kind: "stopped", hired, sentence: joined(deps.approveRefusal(error), hiredLine(hired), "The plan was not approved.") };
  }
  return { kind: "approved", hired, unfilled: plan.cast };
}

export function approvedLine(outcome: Extract<HireOutcome, { kind: "approved" }>): string {
  const hired = outcome.hired.length === 0 ? "" : `${listOf(outcome.hired)} ${outcome.hired.length === 1 ? "was" : "were"} hired.`;
  const unfilled = outcome.unfilled.length === 0 ? "" : `Nobody was left to hire for ${gapWords(outcome.unfilled)}.`;
  return joined("The plan was approved.", hired, unfilled);
}
