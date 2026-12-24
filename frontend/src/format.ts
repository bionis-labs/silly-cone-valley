import type { Run } from "./api.ts";

const stateLabels: Record<string, string> = {
  starting: "Starting",
  live: "Live",
  resuming: "Resuming",
  hibernated: "Away",
  interrupted: "Interrupted",
  ended: "Ended",
};

const outcomeLabels: Record<string, string> = {
  stopped: "Stopped",
  handed_in: "Work handed in",
  replaced: "Replaced by a newer conversation run",
  start_failed: "Did not start",
  auth_failed: "Claude login failed",
  completed: "Finished",
  crashed: "Process crashed",
};

const interruptLabels: Record<string, string> = {
  engine_restart: "The engine restarted",
  process_exit: "The process exited",
  escalated: "The interrupt did not stop the turn, so the process was stopped",
  resume_failed: "The run could not be resumed",
};

const closeLabels: Record<string, string> = {
  expired: "Expired and denied",
  turn_ended: "The turn ended first",
  process_exited: "The process exited first",
  stopped: "The run was stopped",
  drained: "The engine shut down",
  engine_restart: "The engine restarted",
};

export const isActive = (run: Pick<Run, "state">) => run.state === "live" || run.state === "starting" || run.state === "resuming";

export const stateLabel = (state: string) => stateLabels[state] ?? state;
export const outcomeLabel = (outcome: string) => outcomeLabels[outcome] ?? outcome;
export const interruptLabel = (reason: string) => interruptLabels[reason] ?? reason;
export const closeLabel = (reason: string) => closeLabels[reason] ?? reason;

export function duration(totalSeconds: number): string {
  const seconds = Math.max(0, Math.round(totalSeconds));
  if (seconds < 60) return `${seconds} s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return seconds % 60 === 0 ? `${minutes} min` : `${minutes} min ${seconds % 60} s`;
  const hours = Math.floor(minutes / 60);
  return minutes % 60 === 0 ? `${hours} h` : `${hours} h ${minutes % 60} min`;
}

export function expiresIn(isoTime: string, nowMs: number): string {
  const left = (Date.parse(isoTime) - nowMs) / 1000;
  if (left <= 0) return "Expired";
  const minutes = Math.ceil(left / 60);
  if (minutes < 60) return `Expires in ${minutes} min`;
  const hours = Math.floor(minutes / 60);
  return minutes % 60 === 0 ? `Expires in ${hours} h` : `Expires in ${hours} h ${minutes % 60} min`;
}

export function timeOfDay(isoTime: string): string {
  return new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit" }).format(new Date(isoTime));
}

export function minuteOfDay(isoTime: string): string {
  return new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit" }).format(new Date(isoTime));
}

export function fullDateTime(isoTime: string): string {
  return new Intl.DateTimeFormat(undefined, { dateStyle: "full", timeStyle: "medium" }).format(new Date(isoTime));
}

const DAY_MS = 86_400_000;
const midnightOf = (at: Date): number => new Date(at.getFullYear(), at.getMonth(), at.getDate()).getTime();

export function dayKey(isoTime: string): string {
  const at = new Date(isoTime);
  return `${at.getFullYear()}-${at.getMonth()}-${at.getDate()}`;
}

export function dayLabel(isoTime: string, nowMs: number): string {
  const at = new Date(isoTime);
  const now = new Date(nowMs);
  const daysAgo = Math.round((midnightOf(now) - midnightOf(at)) / DAY_MS);
  if (daysAgo === 0 || daysAgo === 1) {
    const word = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" }).format(-daysAgo, "day");
    return word.slice(0, 1).toLocaleUpperCase() + word.slice(1);
  }
  return new Intl.DateTimeFormat(undefined, { weekday: "long", month: "long", day: "numeric", ...(at.getFullYear() === now.getFullYear() ? {} : { year: "numeric" }) }).format(at);
}

const keyOfTool: Record<string, string> = {
  Bash: "command",
  Read: "file_path",
  Write: "file_path",
  Edit: "file_path",
  "mcp__scv__web_fetch": "url",
};

const searchVerb: Record<string, string> = { Grep: "Search for", Glob: "Match" };

const unseen = /[\u007f-\u009f\u061c\u200b-\u200f\u2028-\u202e\u2060-\u2069\ufeff]/g;

export const plain = (text: string): string => JSON.stringify(text).slice(1, -1).replace(unseen, (mark) => `\\u${mark.charCodeAt(0).toString(16).padStart(4, "0")}`);

function fieldsOf(input: string): Record<string, unknown> | null {
  try {
    const parsed: unknown = JSON.parse(input);
    return typeof parsed === "object" && parsed !== null ? (parsed as Record<string, unknown>) : null;
  } catch {
    return null;
  }
}

const hiddenChars = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Cs}]/gu;

const codePointText = (mark: string): string => `<U+${(mark.codePointAt(0) ?? 0).toString(16).toUpperCase().padStart(4, "0")}>`;

export const visible = (text: string): string => text.replace(hiddenChars, (mark) => (mark === "\n" || mark === "\t" ? mark : codePointText(mark)));

const proseJoiners = new Set(["\u200c", "\u200d", "\u00ad"]);

export const visibleProse = (text: string): string => text.replace(hiddenChars, (mark) => (mark === "\n" || mark === "\t" || proseJoiners.has(mark) ? mark : codePointText(mark)));

export function noteParts(note: string): { headline: string; detail: string } {
  const [headline, ...rest] = note.split("\n\n");
  return { headline, detail: rest.join("\n\n") };
}

const TITLE_LIMIT = 80;
export const APP_NAME = "Silly-Cone Valley";

export function tabTitle(heading: string): string {
  const text = visible(heading).replace(/["\u201c\u201d\u201e\u201f]/g, "").replace(/\s+/g, " ").trim();
  if (text === "") return APP_NAME;
  if (text.length <= TITLE_LIMIT) return `${text} \u00b7 ${APP_NAME}`;
  const cut = text.lastIndexOf(" ", TITLE_LIMIT);
  const head = cut > TITLE_LIMIT / 2 ? text.slice(0, cut) : Array.from(text).slice(0, TITLE_LIMIT).join("");
  return `${head.replace(/[\s,;:]+$/, "")}\u2026 \u00b7 ${APP_NAME}`;
}

export function targetOf(tool: string, input: string): string {
  return visible(rawTargetOf(tool, input));
}

function rawTargetOf(tool: string, input: string): string {
  const fields = fieldsOf(input);
  if (fields === null) return input;
  if (searchVerb[tool] !== undefined && typeof fields.pattern === "string") return `${plain(fields.pattern)} in ${typeof fields.path === "string" ? plain(fields.path) : "the task's folder"}`;
  const key = keyOfTool[tool];
  if (key !== undefined && typeof fields[key] === "string") return ["Read", "Write", "Edit"].includes(tool) ? plain(fields[key]) : (fields[key] as string).split("\n")[0];
  return JSON.stringify(fields, null, 2).split("\n")[0];
}

export const webFetchTool = "mcp__scv__web_fetch";

export function addressAsked(tool: string, input: string): string {
  if (tool !== webFetchTool) return "";
  try {
    const parsed: unknown = JSON.parse(input);
    const url = typeof parsed === "object" && parsed !== null ? (parsed as Record<string, unknown>).url : undefined;
    return typeof url === "string" ? url : "";
  } catch {
    return "";
  }
}

export const wrapsInList = (tool: string, input: string): boolean => addressAsked(tool, input) !== "" || ["Read", "Grep", "Glob"].includes(tool);

export function askedLine(tool: string, input: string): string {
  const address = visible(addressAsked(tool, input));
  return address !== "" ? `wants to open ${address}.` : `${visible(tool)}: ${targetOf(tool, input)}`;
}

export function askTitle(name: string, tool: string, input: string): string {
  const address = visible(addressAsked(tool, input));
  if (address !== "") return `${name} wants to open ${address}.`;
  return `${name} asks to ${tool === "Bash" ? "run a command" : `use ${visible(tool)}`}`;
}

export const whatItDoes = (tool: string, input: string): string => visible(describe(tool, input));

export function everyField(input: string): string {
  const fields = fieldsOf(input);
  if (fields === null) return visible(input);
  const lines = Object.entries(fields).map(([key, value]) => {
    if (typeof value !== "string") return `${visible(key)}: ${visible(JSON.stringify(value))}`;
    return value.includes("\n") ? `${visible(key)}:\n${visible(value).replace(/^/gm, "  ")}` : `${visible(key)}: ${visible(value)}`;
  });
  return lines.length > 0 ? lines.join("\n") : "(no fields)";
}

function describe(tool: string, input: string): string {
  try {
    const parsed: unknown = JSON.parse(input);
    const key = keyOfTool[tool];
    const search = typeof parsed === "object" && parsed !== null ? (parsed as Record<string, unknown>) : null;
    if (search !== null && searchVerb[tool] !== undefined && typeof search.pattern === "string") {
      return `${searchVerb[tool]}: ${plain(search.pattern)}\nIn: ${typeof search.path === "string" ? plain(search.path) : "the task's folder"}`;
    }
    if (key && typeof parsed === "object" && parsed !== null && typeof (parsed as Record<string, unknown>)[key] === "string") {
      const fields = parsed as Record<string, unknown>;
      const path = ["Read", "Write", "Edit"].includes(tool) ? plain(fields[key] as string) : (fields[key] as string);
      if (tool === "Write" && typeof fields.content === "string") return `${path}\n\n${fields.content}`;
      if (tool === "Edit" && typeof fields.old_string === "string" && typeof fields.new_string === "string") {
        return `${path}\n\n- ${fields.old_string}\n+ ${fields.new_string}`;
      }
      return path;
    }
    return JSON.stringify(parsed, null, 2);
  } catch {
    return input;
  }
}

export function bytes(value: number): string {
  const units = ["B", "KB", "MB", "GB"];
  let size = value;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit += 1;
  }
  return `${new Intl.NumberFormat(undefined, { maximumFractionDigits: unit === 0 ? 0 : 1 }).format(size)} ${units[unit]}`;
}

export function wallTime(time: string): string {
  const [hours, minutes] = time.split(":").map(Number);
  return new Intl.DateTimeFormat(undefined, { timeStyle: "short" }).format(new Date(2000, 0, 1, hours, minutes));
}

export function dateTime(isoTime: string): string {
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(new Date(isoTime));
}

export function perHour(value: number | null): string {
  if (value === null) return "Not enough run time yet";
  return new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(value);
}

export const taskStateLabels: Record<string, string> = {
  draft: "Draft",
  ready: "Ready",
  active: "Working",
  verifying: "Checking",
  changes_requested: "Needs changes",
  verified: "Ready to push",
  done: "Pushed",
  frozen: "Frozen",
  deferred: "Deferred",
  cancelled: "Cancelled",
};

const attentionLabels: Record<string, string> = {
  blocked: "Blocked",
  frozen: "Frozen",
  approve: "Needs your approval",
  stalled: "A check could not finish",
};

const gateLabels: Record<string, string> = {
  guard: "Protected files",
  checklist: "Acceptance checklist",
  artifact: "Documents and links",
  review: "Review",
  integrate: "Merge",
};

const verdictLabels: Record<string, string> = {
  pass: "Passed",
  fail: "Failed",
};

const windowLabels: Record<string, string> = {
  five_hour: "5-hour window",
  seven_day: "Weekly window",
  seven_day_opus: "Weekly window, Opus",
  seven_day_sonnet: "Weekly window, Sonnet",
  antigravity_5_hour: "Antigravity 5-hour window",
  antigravity_weekly: "Antigravity weekly window",
};

const laneLabels: Record<string, string> = {
  login: "New runs are paused until you confirm a new Claude login.",
  owner: "New runs are paused until you resume them.",
  usage_limit: "A usage limit was reached.",
};

export const taskStateLabel = (state: string) => taskStateLabels[state] ?? state;
export const attentionLabel = (attention: string) => attentionLabels[attention] ?? attention;
export const gateLabel = (gate: string) => gateLabels[gate] ?? gate;
export const verdictLabel = (verdict: string) => verdictLabels[verdict] ?? verdict;
const modelWeek = /^seven_day_(.+)$/;
export const windowLabel = (kind: string) => {
  const model = modelWeek.exec(kind)?.[1];
  return windowLabels[kind] ?? (model ? `Weekly window, ${model.charAt(0).toUpperCase()}${model.slice(1).replaceAll("_", " ")}` : kind);
};
export const laneLabel = (reason: string) => laneLabels[reason] ?? reason;

export function percent(fraction: number): string {
  return `${Math.round(fraction * 100)}%`;
}

export function tokens(value: number): string {
  return new Intl.NumberFormat(undefined, { notation: value >= 10000 ? "compact" : "standard", maximumFractionDigits: 1 }).format(value);
}

export function clockTime(isoTime: string, nowMs: number = Date.now()): string {
  const at = new Date(isoTime);
  const sameDay = at.toDateString() === new Date(nowMs).toDateString();
  return new Intl.DateTimeFormat(undefined, sameDay ? { hour: "2-digit", minute: "2-digit" } : { dateStyle: "medium", timeStyle: "short" }).format(at);
}

export const noRemoteText = "This repository has no origin remote to push to. Add one with git remote add origin, then approve the push again.";
export const conflictText = (what: "goal" | "task") => `The ${what} changed while you were looking at it. Reload and try again.`;

const goalFailures: Record<string, string> = {
  no_remote: noRemoteText,
  base_missing: "The base branch of this project can't be read. Check that the branch exists in the repository, then submit the goal again.",
  conflict: conflictText("goal"),
};

export const goalFailureText = (code: string, message: string) => goalFailures[code] ?? message;

export const httpsOnly = (address: string): string => (address.startsWith("https://") ? address : "");

export function shortHash(hash: string): string {
  return hash.slice(0, 12);
}

export function lines(text: string): string[] {
  return text.split("\n").map((line) => line.trim()).filter((line) => line !== "");
}

export function sessionText(run: { id: string; session: string; resumes_session: boolean }): string {
  if (run.session === run.id) return "Its own session";
  return `Conversation ${run.session.slice(0, 8)}, ${run.resumes_session ? "continued" : "opened here"}`;
}
