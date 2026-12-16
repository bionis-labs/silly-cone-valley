import type { Receipt, Review, Task } from "./api.ts";
import type { AnyEvent } from "./events.ts";
import { duration, gateLabel } from "./format.ts";
import { splitReceipts } from "./goalmodel.ts";
import { levelOf } from "./reviewmodel.ts";
import { andList, changedRoots, inPlaceRoots } from "./rootsmodel.ts";

export type TaskRun = {
  personaId: string;
  attempts: number;
  bounces: number;
  startedAt: number | null;
  endedAt: number | null;
  gates: string[];
  noReview: boolean;
  changed: string[];
  inPlace: string[];
  files: number | null;
  filesCut: boolean;
  research: boolean;
  recorded: boolean;
};

export type TaskFacts = {
  task: Pick<Task, "state" | "attempts" | "kind" | "delivery" | "commit" | "record" | "review" | "state_since" | "persona_id">;
  receipts: Receipt[];
  events: AnyEvent[];
  review: Pick<Review, "files" | "truncated"> | null;
};

export type Stat = { value: string; label: string };
export type Card = { personaIds: string[]; stats: Stat[]; gates: string; where: string };

const settled = new Set(["verified", "done"]);

const count = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;

const timeOf = (iso: string): number | null => {
  const stamp = Date.parse(iso);
  return Number.isNaN(stamp) ? null : stamp;
};

function gateName(gate: string): string {
  if (gate.startsWith("consult-")) return `${gate.slice("consult-".length)} consult`;
  return gateLabel(gate).toLowerCase();
}

export function taskRunOf({ task, receipts, events, review }: TaskFacts): TaskRun | null {
  if (!settled.has(task.state)) return null;
  const split = splitReceipts(receipts, task.commit, task.delivery);
  const level = levelOf(task.review);
  const reviewed = split.review !== undefined && split.reviewIsCurrent && split.review.verdict === "pass" ? [`review (${level})`] : [];
  const checks = [...split.own, ...split.consults].filter((receipt) => receipt.verdict === "pass").map((receipt) => gateName(receipt.gate));
  const gates = [...new Set([...checks, ...reviewed])];
  const started = events.find((event) => event.type === "task.started");
  const verified = events.findLast((event) => event.type === "task.verified");
  const endedAt = verified !== undefined ? timeOf(verified.at) : task.state === "verified" ? timeOf(task.state_since) : null;
  return {
    personaId: task.persona_id,
    attempts: Math.max(task.attempts, 1),
    bounces: receipts.filter((receipt) => receipt.gate === "review" && receipt.verdict !== "pass").length,
    startedAt: started === undefined ? null : timeOf(started.at),
    endedAt,
    gates,
    noReview: level === "none",
    changed: changedRoots(task),
    inPlace: inPlaceRoots(task),
    files: review === null ? null : review.files.length,
    filesCut: review?.truncated ?? false,
    research: task.kind === "research",
    recorded: (task.record ?? "") !== "",
  };
}

function elapsedOf(runs: readonly TaskRun[]): string | null {
  const starts = runs.flatMap((run) => (run.startedAt === null ? [] : [run.startedAt]));
  const ends = runs.flatMap((run) => (run.endedAt === null ? [] : [run.endedAt]));
  if (starts.length === 0 || ends.length === 0) return null;
  const seconds = (Math.max(...ends) - Math.min(...starts)) / 1000;
  return seconds > 0 ? duration(seconds) : null;
}

function whereOf(runs: readonly TaskRun[], rootCount: number): string {
  if (runs.every((run) => run.research)) return runs.every((run) => run.recorded) ? "The report is in Records." : "It changed no files.";
  const roots = new Set(runs.flatMap((run) => [...run.changed, ...run.inPlace]));
  if (roots.size === 0) return "It changed no files.";
  const inRoots = rootCount > 1 ? ` in ${count(roots.size, "root", "roots")}` : "";
  const files = runs.length === 1 ? runs[0].files : null;
  const folders = new Set(runs.flatMap((run) => run.inPlace));
  const inPlace = folders.size === 0 ? "" : ` ${folders.size === 1 ? "A folder was" : "Folders were"} changed in place.`;
  if (files === null) return inRoots === "" ? inPlace.trim() : `Files changed${inRoots}.${inPlace}`;
  return `${runs[0].filesCut ? "At least " : ""}${count(files, "file", "files")} changed${inRoots}.${inPlace}`;
}

function gatesOf(runs: readonly TaskRun[]): string {
  const common = runs[0].gates.filter((gate) => runs.every((run) => run.gates.includes(gate)));
  const none = runs.some((run) => run.noReview);
  const passed = common.length === 0 ? "" : `${runs.length > 1 ? "Every task passed" : "Passed"} ${andList(common)}.`;
  const unread = none ? (runs.length > 1 ? "Some tasks had no review." : "It had no review.") : "";
  return [passed, unread].filter((part) => part !== "").join(" ");
}

export function cardOf(runs: readonly TaskRun[], rootCount: number): Card | null {
  if (runs.length === 0) return null;
  const attempts = runs.reduce((sum, run) => sum + run.attempts, 0);
  const bounces = runs.reduce((sum, run) => sum + run.bounces, 0);
  const time = elapsedOf(runs);
  const stats: Stat[] = [
    ...(runs.length > 1 ? [{ value: String(runs.length), label: runs.length === 1 ? "task" : "tasks" }] : []),
    { value: String(attempts), label: attempts === 1 ? "attempt" : "attempts" },
    { value: String(bounces), label: bounces === 1 ? "bounce" : "bounces" },
    ...(time === null ? [] : [{ value: time, label: "elapsed" }]),
  ];
  const personaIds = [...new Set(runs.map((run) => run.personaId).filter((id) => id !== ""))].slice(0, 5);
  return { personaIds, stats, gates: gatesOf(runs), where: whereOf(runs, rootCount) };
}

export const cardLine = (card: Card): string => card.stats.map((stat) => `${stat.value} ${stat.label}`).join(", ");
