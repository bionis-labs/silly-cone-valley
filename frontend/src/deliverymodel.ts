import type { Landing, PullPhase, PullRequestInfo } from "./api.ts";

export type DeliveryStage = "local" | "pushed" | "draft_pr" | "open_pr" | "merged";
export type DeliveryTarget = Exclude<DeliveryStage, "merged">;

export const deliveryStages: readonly DeliveryStage[] = ["local", "pushed", "draft_pr", "open_pr", "merged"];

export const defaultDeliveryTarget: DeliveryTarget = "draft_pr";

export const stageButton: Record<DeliveryStage, string> = {
  local: "Commit",
  pushed: "Push",
  draft_pr: "Draft PR",
  open_pr: "Open PR",
  merged: "Merge",
};

export const targetOptions: readonly { value: DeliveryTarget; label: string }[] = [
  { value: "local", label: "Commit locally" },
  { value: "pushed", label: "Push to remote" },
  { value: "draft_pr", label: "Draft pull request" },
  { value: "open_pr", label: "Open pull request" },
];

export const stageStatus: Record<DeliveryStage, string> = {
  local: "Committed locally",
  pushed: "Pushed",
  draft_pr: "Draft pull request",
  open_pr: "Open pull request",
  merged: "Merged",
};

export const stageDone: Record<DeliveryStage, string> = {
  local: "The work stays on its branch here.",
  pushed: "The branch was pushed.",
  draft_pr: "The draft pull request is open.",
  open_pr: "The pull request is open for review.",
  merged: "The pull request was merged.",
};

export const isDeliveryTarget = (value: string): value is DeliveryTarget => targetOptions.some((option) => option.value === value);

const rank = (stage: DeliveryStage): number => deliveryStages.indexOf(stage);

export function stageOfLanding(landing: Landing, phase: PullPhase | undefined): DeliveryStage {
  if (landing.pull_request !== "") {
    if (phase === "merged") return "merged";
    if (phase === "open") return "open_pr";
    if (phase === "closed") return "pushed";
    return "draft_pr";
  }
  return landing.pushed ? "pushed" : "local";
}

export function stageOfLandings(landings: readonly Landing[], pulls: readonly PullRequestInfo[]): DeliveryStage | null {
  if (landings.length === 0) return null;
  const phases = new Map(pulls.map((info) => [info.root, info.phase]));
  return landings.map((landing) => stageOfLanding(landing, phases.get(landing.root))).reduce((low, stage) => (rank(stage) < rank(low) ? stage : low));
}

export type DeliveryStep = { stage: DeliveryStage; label: string; reached: boolean; preferred: boolean };

export function stepsOf(current: DeliveryStage | null, preferred: DeliveryTarget): DeliveryStep[] {
  return deliveryStages.map((stage) => ({ stage, label: stageButton[stage], reached: current !== null && rank(stage) <= rank(current), preferred: stage === preferred }));
}

export const hasStepsLeft = (current: DeliveryStage | null): boolean => current === null || current !== "merged";
