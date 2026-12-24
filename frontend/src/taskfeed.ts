import { colleagueWord } from "./askmodel.ts";
import { decodeEvent, type AnyEvent, type DeliveryRef, type LineComment } from "./events.ts";
import { changeLine, verifiedLine } from "./reviewmodel.ts";
import { andList, changedRoots, inPlaceRoots, pushedFeedText } from "./rootsmodel.ts";

export function blockBanner(blocker: string): string {
  if (blocker.startsWith("Stopped: ")) return `${blocker}. The engine stopped the run. Read its feed, then edit the contract or start the task again.`;
  return `Blocked: ${blocker}. Edit the contract or start it again when the question is answered.`;
}

export type TaskLine = { seq: number; at: string; text: string; who?: { personaId: string; name: string }; comments?: LineComment[] };

const releaseReasons: Record<string, string> = {
  run_stopped: "The run stopped",
  run_failed: "The run ended without handing its work in",
  run_not_started: "The run could not start, so the attempt was given back",
};

const onlyInPlace = (delivery: DeliveryRef[] = []): boolean => changedRoots({ delivery }).length === 0 && inPlaceRoots({ delivery }).length > 0;

function handedIn(commit: string, delivery: DeliveryRef[] = []): string {
  if (onlyInPlace(delivery)) return "Work handed in: changes recorded in place";
  if (delivery.length < 2) return `Work handed in as ${commit.slice(0, 12)}`;
  const changed = delivery.filter((d) => d.commit || d.changes).map((d) => d.root);
  return changed.length === 0 ? "Work handed in with no changes" : `Work handed in with changes in ${andList(changed)}`;
}

function describeEvent(event: AnyEvent, nameOf: (personaId: string) => string, inPlace: boolean): string | undefined {
  switch (event.type) {
    case "task.created":
      return "Task created";
    case "task.goal_created":
      return "Task created from the plan";
    case "task.sent_back":
      return "Sent back with your comments";
    case "task.merged":
      return inPlace ? "Done: its changes stay in place, with nothing to merge" : "Merged into the goal branch";
    case "task.published":
      return `Published to Records as ${event.data.record}`;
    case "task.merge_failed":
      return "Sent back: it did not merge cleanly with the other tasks";
    case "task.edited":
      return event.data.role ? `Contract edited, and the task moved to ${event.data.role}` : "Contract edited";
    case "task.ready":
      return "Made ready";
    case "task.started":
      return `${nameOf(event.data.persona_id)} started attempt ${event.data.attempt}`;
    case "task.submitted":
      return handedIn(event.data.commit, event.data.delivery);
    case "task.blocked":
      return `Blocked: ${event.data.reason}`;
    case "task.released":
      return releaseReasons[event.data.reason] ?? "The run ended";
    case "task.noted":
      return `Note: ${event.data.text}`;
    case "receipt.recorded":
      return `Check ${event.data.root ? `${event.data.gate} in ${event.data.root}` : event.data.gate} ${event.data.verdict === "pass" ? "passed" : "failed"}`;
    case "task.changes_requested":
      return `Needs changes: ${event.data.gate} failed`;
    case "task.review_waiting":
      return event.data.role === "reviewer" ? "Waiting for a reviewer" : `Waiting for ${colleagueWord(event.data.role)} to consult`;
    case "task.check_stalled":
      return `Check ${event.data.gate} could not finish: ${event.data.reason}`;
    case "task.verified":
      return verifiedLine(event.data.review);
    case "task.review_set":
      return changeLine(event.data);
    case "task.landed":
      return pushedFeedText(event.data.landings);
    case "task.delivered":
      return pushedFeedText(event.data.landings);
    case "task.frozen":
      return `Frozen: ${event.data.reason}`;
    case "task.unfrozen":
      return "Unfrozen";
    case "task.breaker_tripped":
      return event.data.enforced ? undefined : `A circuit breaker would have acted, the breakers are off: ${event.data.detail}`;
    case "task.deferred":
      return "Deferred";
    case "task.undeferred":
      return "Back from deferred";
    case "task.cancelled":
      return "Cancelled";
    default:
      return undefined;
  }
}

export function lineOf(event: AnyEvent, nameOf: (personaId: string) => string = (id) => id, inPlace = false): TaskLine | undefined {
  const text = describeEvent(event, nameOf, inPlace);
  if (text === undefined) return undefined;
  const line: TaskLine = { seq: event.seq, at: event.at, text };
  if (event.type === "task.sent_back") line.comments = event.data.comments;
  if (event.type === "task.started") line.who = { personaId: event.data.persona_id, name: nameOf(event.data.persona_id) };
  return line;
}

export type TaskHistory = { lines: TaskLine[]; stalledReason: string; earlierMerge: string };

export function historyOf(raw: unknown[], nameOf?: (personaId: string) => string): TaskHistory {
  const history: TaskHistory = { lines: [], stalledReason: "", earlierMerge: "" };
  let inPlace = false;
  for (const item of raw) {
    try {
      const event = decodeEvent(item);
      if (event?.type === "task.submitted") inPlace = onlyInPlace(event.data.delivery);
      const line = event && lineOf(event, nameOf, inPlace);
      if (line) history.lines.push(line);
      if (event?.type === "task.check_stalled") history.stalledReason = event.data.reason;
      if (event?.type === "task.merge_failed") history.earlierMerge = event.data.report;
    } catch {
      continue;
    }
  }
  return history;
}
