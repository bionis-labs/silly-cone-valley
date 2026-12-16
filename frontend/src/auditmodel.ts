import { ApiError, messageOf, type LogCheck } from "./api.ts";
import { dateTime } from "./format.ts";
import { onceKey, type AttemptKey } from "./idempotency.ts";

export type LogCheckPhase = "idle" | "checking";

export type LogCheckOutcome = { kind: "checked"; result: LogCheck } | { kind: "busy" } | { kind: "ignored" } | { kind: "failed"; error: unknown };

export type LogCheckState =
  | { kind: "fresh" }
  | { kind: "intact"; line: string; time: string }
  | { kind: "broken"; line: string; time: string }
  | { kind: "busy"; line: string }
  | { kind: "failed"; error: unknown };

export type LogCheckButton = { label: string; busy: boolean };

export const logCheckLimits =
  "This check finds an event in the middle of the log that was changed or deleted. It reads the events only: it does not check the tables the app reads its current state from, or which run, task, goal or war room an event is filed under. It cannot find events cut off the end of the log. Someone who can write the database can add events at the end that pass, or rewrite the log and recompute the chain. The vault is not covered: its history is in git, not in this log.";

export const logCheckIntro = "Every change the engine records goes into one event log, and each event is chained to the one before it, so a change in the middle shows.";

export const logCheckBusyText = "A check is already running. Try again in a moment.";

export const logCheckRunningText = "Verifying the log…";

export const logCheckStoppedText = "The check stopped after 2 minutes before the end of the log.";

const count = new Intl.NumberFormat("en-US");

export const eventCount = (n: number): string => `${count.format(n)} ${n === 1 ? "event" : "events"}`;

const reasonWords: Record<string, string> = {
  hash_mismatch: "this event was changed after it was written",
  link_broken: "it does not follow from the event before it, so one of them was changed or replaced",
  sequence_gap: "one or more events are missing just before it",
};

export const reasonText = (reason: string | undefined): string => reasonWords[reason ?? ""] ?? "it does not match the chain";

export function verdictLine(result: LogCheck): string {
  if (result.ok) {
    return result.events === 0 ? "The log is empty, so there is nothing to check yet." : `Checked ${eventCount(result.events)}. The chain is intact.`;
  }
  const breaks = `The chain breaks at event ${count.format(result.first_bad_seq ?? 0)}: ${reasonText(result.reason)}.`;
  return result.events === 0 ? breaks : `${breaks} Events before it still check out.`;
}

export const checkedAtText = (result: Pick<LogCheck, "checked_at">): string => `Checked ${dateTime(result.checked_at)}.`;

const sentence = (text: string): string => {
  const capital = text.charAt(0).toUpperCase() + text.slice(1);
  return /[.!?]$/.test(capital) ? capital : `${capital}.`;
};

export function failureText(error: unknown): string {
  if (error instanceof ApiError && error.code === "audit_stopped") return logCheckStoppedText;
  return `Could not check the log. ${sentence(messageOf(error))}`;
}

export function stateOf(outcome: LogCheckOutcome | null): LogCheckState {
  if (outcome === null || outcome.kind === "ignored") return { kind: "fresh" };
  if (outcome.kind === "busy") return { kind: "busy", line: logCheckBusyText };
  if (outcome.kind === "failed") return { kind: "failed", error: outcome.error };
  const { result } = outcome;
  return { kind: result.ok ? "intact" : "broken", line: verdictLine(result), time: checkedAtText(result) };
}

export function buttonFor(phase: LogCheckPhase, state: LogCheckState): LogCheckButton {
  if (phase === "checking") return { label: logCheckRunningText, busy: true };
  if (state.kind === "busy" || state.kind === "failed") return { label: "Try again", busy: false };
  if (state.kind === "intact" || state.kind === "broken") return { label: "Verify again", busy: false };
  return { label: "Verify the log", busy: false };
}

export type LogChecker = { readonly phase: LogCheckPhase; click(): Promise<LogCheckOutcome> };

export function logChecker(verify: (key: string) => Promise<LogCheck>, attempt: AttemptKey = onceKey()): LogChecker {
  let checking = false;
  return {
    get phase(): LogCheckPhase {
      return checking ? "checking" : "idle";
    },
    async click(): Promise<LogCheckOutcome> {
      if (checking) return { kind: "ignored" };
      checking = true;
      try {
        const result = await verify(attempt.for("verify"));
        attempt.done();
        return { kind: "checked", result };
      } catch (error) {
        if (error instanceof ApiError && error.code === "audit_busy") {
          attempt.done();
          return { kind: "busy" };
        }
        return { kind: "failed", error };
      } finally {
        checking = false;
      }
    },
  };
}
