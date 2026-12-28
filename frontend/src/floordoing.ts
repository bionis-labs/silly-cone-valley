import type { AnyEvent } from "./events.ts";
import type { LinePart } from "./floormodel.ts";
import { visible } from "./format.ts";

export const DOING_MS = 90_000;
export const MAX_MARKS = 32;
export const NAME_LIMIT = 28;
const MAX_INPUT = 20_000;

export type ActivityMark = { runId: string; at: number; parts: LinePart[] };

const app = (text: string): LinePart => ({ kind: "app", text });

const named: Record<string, string> = { Read: "Reading", Edit: "Editing", MultiEdit: "Editing", Write: "Writing" };

const plainWords: Record<string, string> = {
  NotebookEdit: "Editing a notebook",
  Grep: "Searching the code",
  Glob: "Looking for files",
  WebSearch: "Searching the web",
  WebFetch: "Reading a web page",
  Task: "Asking a helper",
  Agent: "Asking a helper",
  mcp__scv__web_fetch: "Reading a web page",
  mcp__scv__work_submit: "Handing in the work",
  mcp__scv__work_note: "Leaving a note",
  mcp__scv__work_block: "Reporting a block",
  mcp__scv__memory_save: "Saving a note",
  mcp__scv__memory_recall: "Reading notes",
  mcp__scv__records_read: "Reading a record",
  mcp__scv__history_search: "Searching past decisions",
  mcp__scv__history_read: "Reading a past decision",
  mcp__scv__commit_read: "Reading a commit",
  mcp__scv__review_diff: "Reading the change",
  mcp__scv__review_context: "Reading the change",
  mcp__scv__review_verdict: "Giving a verdict",
  mcp__scv__plan_propose: "Proposing a plan",
  mcp__scv__research_submit: "Handing in the research",
  mcp__scv__goal_suggest: "Suggesting a goal",
  mcp__scv__owner_ask: "Asking you a question",
  mcp__scv__owner_ask_withdraw: "Withdrawing a question",
  mcp__scv__owner_propose: "Proposing a plan to you",
  mcp__scv__task_progress: "Updating the checklist",
  mcp__scv__knowledge_save: "Keeping a knowledge entry",
  mcp__scv__knowledge_retire: "Retiring a knowledge entry",
  mcp__scv__projects_read: "Looking at the projects",
  mcp__scv__project_add: "Adding a project",
  mcp__scv__project_change: "Changing a project",
  mcp__scv__app_read: "Looking around the app",
  mcp__scv__app_change: "Changing the app for you",
};

const SECRET_PART = /^(\.env.*|\.netrc|\.npmrc|\.pypirc|\.pgpass|\.git-credentials|\.ssh|\.aws|\.gnupg|\.kube|\.docker|id_(rsa|dsa|ecdsa|ed25519).*|.*\.(pem|key|p12|pfx|keystore|jks|kdbx|gpg|asc|ppk|p8|keychain|keychain-db)|service-account.*\.json|.*(secret|token|credential|passwd|password|apikey|api[-_]key|private[-_]?key).*)$/i;

const PLAIN_COMMAND = /^\s*(?:cd\s+[^\s;|&#$`()<>]+\s*&&\s*)?[^;|&#$`()<>]*$/;

const TEST_RUN = /^\s*(?:cd\s+[^\s;|&#$`()<>]+\s*&&\s*)?(?:go test|npm (?:run )?(?:test|check)|npx (?:vitest|jest)|vitest|jest|pytest|cargo test|make (?:test|check)|node --test|(?:\.\/)?scripts\/gate\.sh)(?:\s|$)/;

export const isTestRun = (command: string): boolean => command.length <= MAX_INPUT && PLAIN_COMMAND.test(command) && TEST_RUN.test(command);

function fieldsOf(input: string): Record<string, unknown> | null {
  if (input.length > MAX_INPUT) return null;
  try {
    const parsed: unknown = JSON.parse(input);
    return typeof parsed === "object" && parsed !== null && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : null;
  } catch {
    return null;
  }
}

const unmarked = (part: string): string => part.replace(/[\p{Cc}\p{Cf}]/gu, "").replace(/\s+/g, " ").trim();

export function shownName(raw: string, limit = NAME_LIMIT): string {
  let out = "";
  let used = 0;
  for (const mark of raw.replace(/\s+/g, " ").trim()) {
    const text = visible(mark);
    const width = Array.from(text).length;
    if (used + width > limit) return `${out}…`;
    out += text;
    used += width;
  }
  return out;
}

export function baseNameOf(path: string): string | null {
  const parts = path.split(/[\\/]/).filter((part) => part.trim() !== "");
  const last = parts[parts.length - 1];
  if (last === undefined || parts.some((part) => SECRET_PART.test(unmarked(part)))) return null;
  const name = shownName(last);
  return name === "" ? null : name;
}

export function doingOf(tool: string, input: string): LinePart[] | null {
  const verb = Object.hasOwn(named, tool) ? named[tool] : undefined;
  if (verb !== undefined) {
    const path = fieldsOf(input)?.file_path;
    const name = typeof path === "string" ? baseNameOf(path) : null;
    return name === null ? [app(`${verb} a file`)] : [app(`${verb} `), { kind: "model", text: name }];
  }
  if (tool === "Bash") {
    const command = fieldsOf(input)?.command;
    return [app(typeof command === "string" && isTestRun(command) ? "Running tests" : "Running a command")];
  }
  if (tool.startsWith("mcp__claude-in-chrome__")) return [app("Looking at a page in Chrome")];
  const words = Object.hasOwn(plainWords, tool) ? plainWords[tool] : undefined;
  return words === undefined ? null : [app(words)];
}

const without = (marks: ActivityMark[], runId: string): ActivityMark[] => marks.filter((mark) => mark.runId !== runId);

const marking: ReadonlySet<string> = new Set(["allow", "left_to_runtime"]);

export function noteActivity(marks: ActivityMark[], event: AnyEvent): ActivityMark[] {
  switch (event.type) {
    case "tool.requested": {
      const parts = marking.has(event.data.verdict) ? doingOf(event.data.tool, event.data.input) : null;
      const at = Date.parse(event.at);
      if (parts === null || Number.isNaN(at)) return marks;
      return [...without(marks, event.data.run_id), { runId: event.data.run_id, at, parts }].slice(-MAX_MARKS);
    }
    case "run.ended":
    case "run.interrupted":
    case "run.hibernated":
      return marks.some((mark) => mark.runId === event.data.run_id) ? without(marks, event.data.run_id) : marks;
    default:
      return marks;
  }
}

const fresh = (mark: ActivityMark, now: number): boolean => now - mark.at < DOING_MS;

export function activityFor(marks: ActivityMark[], runIds: ReadonlySet<string>, now: number): LinePart[] {
  const latest = marks.filter((mark) => runIds.has(mark.runId) && fresh(mark, now)).reduce<ActivityMark | null>((best, mark) => (best === null || mark.at >= best.at ? mark : best), null);
  return latest === null ? [] : latest.parts;
}

export function activityDue(marks: ActivityMark[], now: number): number | null {
  const live = marks.filter((mark) => fresh(mark, now));
  return live.length === 0 ? null : Math.min(...live.map((mark) => mark.at + DOING_MS));
}
