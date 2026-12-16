import type { RuntimeCheck, FirstRunState, Goal, Project } from "./api.ts";
import { checkBlocked, runtimeChoice, runtimeInfoOf, runtimeKinds } from "./runtimemodel.ts";
import { APP_NAME } from "./format.ts";
import { firstLine } from "./goalmodel.ts";
import { homeOf, isFolder } from "./rootsmodel.ts";

export const steps = ["welcome", "runtime", "project", "host", "done"] as const;
export type Step = (typeof steps)[number];

export type SetupFacts = {
  loaded: boolean;
  state: FirstRunState;
  runtimes: Record<string, RuntimeCheck | undefined>;
  projects: Project[];
  goals: Goal[];
};

export const exampleGoals = [
  "Add a README section that explains how to run the tests.",
  "Find the three biggest risks in this codebase and write them up in a document.",
  "Add a test for the function that has the least coverage.",
];

export function parseStep(segment: string | undefined): Step | null {
  return steps.find((step) => step === segment) ?? null;
}

export const stepCount = (step: Step): string => `Step ${steps.indexOf(step) + 1} of ${steps.length}`;

export const runtimeReady = (facts: SetupFacts, kind: string): boolean => facts.runtimes[kind] !== undefined && !checkBlocked(facts.runtimes[kind]);

export const agentReady = (facts: SetupFacts): boolean => runtimeKinds.some((kind) => runtimeReady(facts, kind));

export const useForEveryone = (facts: SetupFacts): string[] => (runtimeReady(facts, runtimeKinds[0]) ? [] : runtimeKinds.filter((kind) => runtimeReady(facts, kind)));

export const hasProject = (facts: SetupFacts): boolean => facts.projects.length > 0;

export const hasGoal = (facts: SetupFacts): boolean => facts.goals.length > 0;

export const needsFirstProject = (facts: SetupFacts): boolean => facts.loaded && !hasProject(facts);

export const redirectsToSetup = (facts: SetupFacts): boolean => facts.loaded && facts.state === "open" && !hasProject(facts) && !hasGoal(facts);

export type SetupGate = { left: () => void; opens: (facts: SetupFacts) => boolean };

export function setupGate(openedOn: string): SetupGate {
  let decided = false;
  let navigated = false;
  return {
    left() {
      navigated = true;
    },
    opens(facts) {
      if (decided || !facts.loaded) return false;
      decided = true;
      return !navigated && openedOn === "floor" && redirectsToSetup(facts);
    },
  };
}

export function entryStep(facts: SetupFacts): Step {
  if (facts.state !== "open" || (!hasProject(facts) && !hasGoal(facts))) return "welcome";
  if (!agentReady(facts)) return "runtime";
  if (!hasProject(facts)) return "project";
  if (!hasGoal(facts)) return "host";
  return "done";
}

export function canContinue(step: Step, facts: SetupFacts): boolean {
  switch (step) {
    case "runtime":
      return agentReady(facts);
    case "project":
      return hasProject(facts);
    case "host":
      return hasGoal(facts);
    default:
      return true;
  }
}

export const nextOf = (step: Step): Step | null => steps[steps.indexOf(step) + 1] ?? null;

export const previousOf = (step: Step): Step | null => steps[steps.indexOf(step) - 1] ?? null;

export function stepTitle(step: Step, host: string, facts: SetupFacts): string {
  switch (step) {
    case "welcome":
      return `Welcome to ${APP_NAME}`;
    case "runtime":
      return "Connect an agent";
    case "project":
      return "Add a project";
    case "host":
      return `Meet ${host}`;
    case "done":
      return allDone(facts) ? "You are set" : "Setup is not finished";
  }
}

export const allDone = (facts: SetupFacts): boolean => agentReady(facts) && hasProject(facts) && hasGoal(facts);

export function runtimeStatus(facts: SetupFacts, kind: string): string {
  const { label, optional } = runtimeInfoOf(kind);
  if (facts.runtimes[kind] === undefined) return `Checking ${label}.`;
  if (runtimeReady(facts, kind)) return `${label} is ready.`;
  return optional ? `${label} is not set up. It is optional.` : `${label} is not ready yet.`;
}

export type StartBlock = { text: string; fix: Step | null };

export function startBlock(facts: SetupFacts, host: string, canSubmit: boolean): StartBlock {
  if (!agentReady(facts)) return { text: `${host} cannot plan until ${runtimeChoice()} works.`, fix: "runtime" };
  if (!hasProject(facts)) return { text: "Add a project first. A goal needs a repository or a folder to work on.", fix: "project" };
  if (!canSubmit) return { text: "This engine does not accept goals.", fix: null };
  return { text: "", fix: null };
}

export const stepLabels: Record<Step, string> = { welcome: "Welcome", runtime: "Connect an agent", project: "Add a project", host: "Meet the host", done: "You are set" };

export type StepState = "done" | "current" | "next";

export function stepStates(step: Step): StepState[] {
  const here = steps.indexOf(step);
  return steps.map((_, index) => (index < here ? "done" : index === here ? "current" : "next"));
}

export const waitText: Partial<Record<Step, string>> = {
  runtime: `Continue opens once ${runtimeChoice()} is ready.`,
  project: "Continue opens once a project is added.",
  host: "Continue opens once your first goal starts.",
};

export const fixText: Record<Step, string> = {
  welcome: "Go to Welcome",
  runtime: "Go to Connect an agent",
  project: "Go to Add a project",
  host: "Go to Meet the host",
  done: "Go to You are set",
};

export const teamStartsSmallText = (host: string): string =>
  `The team starts small: just you and ${host}. When a plan needs builders or a reviewer, ${host} asks you to hire them, and you can hire anyone from the cast on the Floor or the Team page at any time. Anyone you hire can be sent home again.`;

export const teamHiringDoneText = (host: string): string =>
  `Your team starts small. When a goal needs a builder or a reviewer, the plan asks you for them: choose Approve and hire, or hire from the card that appears in the Inbox. You can also hire from the Floor and send people home from the Team page, and ${host} never hires on their own.`;

export const emptyGoalText = (host: string): string => `Write the goal first, so ${host} has something to plan.`;

export const firstGoal = (facts: SetupFacts): Goal | undefined => facts.goals[0];

export type SummaryLine = { label: string; done: boolean; text: string; fix: Step | null };

function placeText(project: Project): string {
  const home = homeOf(project);
  return home !== undefined && isFolder(home) ? "a folder changed in place" : `branch ${home?.branch ?? ""}`;
}

export function summaryOf(facts: SetupFacts): SummaryLine[] {
  const project = facts.projects[0];
  const goal = firstGoal(facts);
  return [
    { label: "Agent", done: agentReady(facts), text: agentReady(facts) ? readyText(facts) : "Not ready.", fix: agentReady(facts) ? null : "runtime" },
    { label: "Project", done: project !== undefined, text: project === undefined ? "None yet." : `${project.name}, ${placeText(project)}.`, fix: project === undefined ? "project" : null },
    { label: "First goal", done: goal !== undefined, text: goal === undefined ? "Not started." : `Started: ${firstLine(goal.brief)}`, fix: goal === undefined ? "host" : null },
  ];
}

export const showsLoginNote = (facts: SetupFacts): boolean => !runtimeKinds.some((kind) => facts.runtimes[kind]?.state === "not_signed_in");

const readyText = (facts: SetupFacts): string => {
  const ready = runtimeKinds.filter((kind) => runtimeReady(facts, kind)).map((kind) => runtimeInfoOf(kind).label);
  return `${ready.join(" and ")} ${ready.length === 1 ? "is" : "are"} ready.`;
};
