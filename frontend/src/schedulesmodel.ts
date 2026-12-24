import { dateTime, duration, visible, wallTime } from "./format.ts";

export type ScheduleMeasure = "count" | "sum" | "avg" | "min" | "max" | "silence";
export type ScheduleOperator = ">" | ">=" | "<" | "<=" | "=" | "!=";
export type ScheduleMatch = "all" | "any";
export type ScheduleRepeat = "once" | "every" | "no_open_goal" | "pause";
export type ScheduleAction = "tell" | "goal";
export type ScheduleState = "waiting" | "firing" | "paused" | "off" | "host_busy" | "failed";

export type ScheduleRule = { measure: ScheduleMeasure; field?: string; minus?: string; where?: string; within?: number; operator: ScheduleOperator; number: number };

export type ScheduleDefinition = {
  name: string; project?: string; every?: number; days?: string[]; time?: string;
  path?: string; rules?: ScheduleRule[]; match?: ScheduleMatch; repeat?: ScheduleRepeat; pause?: number;
  action: ScheduleAction; instructions: string;
};

export type RuleReading = { value: number | null; holds: boolean };
export type ScheduleReading = { rules: RuleReading[]; lines: number; skipped: number; holds: boolean };

export type Schedule = ScheduleDefinition & {
  id: string; on: boolean; made_by: "owner" | "host"; state: ScheduleState; failure: string;
  next_at: string | null; last_check_at: string | null; last_run_at: string | null; last_goal: string; readings: ScheduleReading | null;
};

export type ScheduleList = { as_of_seq: number; signals_folder: string; schedules: Schedule[] };
export type SchedulePreview = Pick<ScheduleDefinition, "path" | "rules" | "match">;
export type ScheduleCard = { id: string; name: string; change: "made" | "changed" | "removed"; was?: string; current: Schedule | null };

export const weekDays = [
  { value: "mon", short: "Mon", long: "Monday" },
  { value: "tue", short: "Tue", long: "Tuesday" },
  { value: "wed", short: "Wed", long: "Wednesday" },
  { value: "thu", short: "Thu", long: "Thursday" },
  { value: "fri", short: "Fri", long: "Friday" },
  { value: "sat", short: "Sat", long: "Saturday" },
  { value: "sun", short: "Sun", long: "Sunday" },
] as const;

export const measureOptions: { value: ScheduleMeasure; label: string }[] = [
  { value: "count", label: "Count of lines" },
  { value: "sum", label: "Sum of a field" },
  { value: "avg", label: "Average of a field" },
  { value: "min", label: "Lowest of a field" },
  { value: "max", label: "Highest of a field" },
  { value: "silence", label: "Time with no new line" },
];

export const operatorOptions: { value: ScheduleOperator; label: string }[] = [
  { value: ">", label: "More than" },
  { value: ">=", label: "At least" },
  { value: "<", label: "Less than" },
  { value: "<=", label: "At most" },
  { value: "=", label: "Exactly" },
  { value: "!=", label: "Not" },
];

export const repeatOptions = (action: ScheduleAction): { value: ScheduleRepeat; label: string }[] => [
  { value: "once", label: "Once, until the rules stop holding" },
  { value: "every", label: "At every check" },
  ...(action === "goal" ? [{ value: "no_open_goal" as const, label: "When its last goal is finished" }] : []),
  { value: "pause", label: "Once, then skip some checks" },
];

export const readsField = (measure: ScheduleMeasure): boolean => measure === "sum" || measure === "avg" || measure === "min" || measure === "max";
export const readsWithin = (measure: ScheduleMeasure): boolean => measure !== "silence";

export const baseName = (path: string): string => visible(path.split("/").filter((part) => part !== "").at(-1) ?? path);

function listed(names: string[]): string {
  return names.length < 2 ? names.join("") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;
}

export function whenWords(schedule: Pick<ScheduleDefinition, "every" | "days" | "time" | "path">): string {
  const file = schedule.path ? `, checks ${baseName(schedule.path)}` : "";
  if (schedule.every) return `${schedule.every === 1 ? "Every minute" : `Every ${schedule.every} minutes`}${file}`;
  const days = weekDays.filter((day) => (schedule.days ?? []).includes(day.value));
  const which =
    days.length === weekDays.length ? "day" : days.length === 5 && days.every((day) => day.value !== "sat" && day.value !== "sun") ? "weekday" : listed(days.map((day) => day.long));
  return `Every ${which} at ${schedule.time ? wallTime(schedule.time) : ""}${file}`;
}

export const actionWords = (schedule: Pick<ScheduleDefinition, "action" | "project">, projectName: (id: string) => string): string =>
  schedule.action === "goal" ? `Starts a goal in ${projectName(schedule.project ?? "")}` : "Tells the host";

const sized = (measure: ScheduleMeasure, value: number): string => (measure === "silence" ? duration(value) : String(value));

function read(rule: ScheduleRule, value: number): string {
  if (rule.measure === "silence") return duration(value);
  const short = Math.round(value * 100) / 100;
  return Math.sign(short - rule.number) === Math.sign(value - rule.number) ? String(short) : String(value);
}

export function ruleLabel(rule: ScheduleRule): string {
  const where = rule.where ? visible(rule.where) : "";
  const field = rule.field ? visible(rule.minus ? `${rule.field} − ${rule.minus}` : rule.field) : "";
  const within = rule.within ? `, last ${rule.within} min` : "";
  if (rule.measure === "count") return `${where === "" ? "Lines" : `Lines with ${where}`}${within}`;
  if (rule.measure === "silence") return where === "" ? "No new line for" : `No line with ${where} for`;
  const word = { sum: "Sum", avg: "Average", min: "Lowest", max: "Highest" }[rule.measure];
  return `${word} of ${field}${where === "" ? "" : ` where ${where}`}${within}`;
}

export function neededWords(rule: ScheduleRule): string {
  const word = operatorOptions.find((option) => option.value === rule.operator)!.label.toLowerCase();
  return `${word} ${sized(rule.measure, rule.number)}`;
}

export function readingWords(rule: ScheduleRule, reading: RuleReading | undefined): string {
  if (reading === undefined) return `Not read yet, needs ${neededWords(rule)}`;
  if (reading.holds) return reading.value === null ? "Holds: no line yet" : `Holds: ${read(rule, reading.value)}, ${neededWords(rule)}`;
  if (reading.value === null) return `Does not hold: no value, needs ${neededWords(rule)}`;
  if (rule.measure === "count" && rule.operator === ">=" && reading.value <= rule.number) return `Does not hold: ${read(rule, reading.value)} of ${rule.number}`;
  return `Does not hold: ${read(rule, reading.value)}, needs ${neededWords(rule)}`;
}

export function repeatWords(schedule: Pick<ScheduleDefinition, "repeat" | "pause">): string {
  switch (schedule.repeat) {
    case "every":
      return "At every check";
    case "no_open_goal":
      return "When its last goal is finished";
    case "pause":
      return `Once, then skips ${schedule.pause === 1 ? "1 check" : `${schedule.pause} checks`}`;
    default:
      return "Once, until the rules stop holding";
  }
}

export const matchWords = (match: ScheduleMatch | undefined): string => (match === "any" ? "Any rule" : "All rules");

const stateChips: Record<ScheduleState, { label: string; tone: string }> = {
  waiting: { label: "Waiting", tone: "idle" },
  firing: { label: "Rules hold", tone: "live" },
  paused: { label: "Skipping checks", tone: "warning" },
  off: { label: "Off", tone: "idle" },
  host_busy: { label: "Host is busy", tone: "warning" },
  failed: { label: "Failed", tone: "danger" },
};

export const stateChip = (state: ScheduleState): { label: string; tone: string } => stateChips[state];

export const lastRunWords = (schedule: Pick<Schedule, "last_run_at">): string => (schedule.last_run_at ? dateTime(schedule.last_run_at) : "Never");

export const nextWords = (schedule: Pick<Schedule, "next_at">): string => (schedule.next_at ? dateTime(schedule.next_at) : "Off");

export const nextLabel = (schedule: Pick<Schedule, "path">): string => (schedule.path ? "Next check" : "Next run");

export type RuleDraft = { measure: ScheduleMeasure; field: string; minus: string; where: string; within: string; operator: ScheduleOperator; number: string };

export type ScheduleDraft = {
  name: string; cadence: "at" | "every"; every: string; days: string[]; time: string;
  watch: boolean; path: string; rules: RuleDraft[]; match: ScheduleMatch; repeat: ScheduleRepeat; pause: string;
  action: ScheduleAction; project: string; instructions: string;
};

export const newRule = (): RuleDraft => ({ measure: "count", field: "", minus: "", where: "", within: "", operator: ">=", number: "1" });

export function draftOf(schedule: ScheduleDefinition | null): ScheduleDraft {
  return {
    name: schedule?.name ?? "",
    cadence: schedule?.every ? "every" : "at",
    every: schedule?.every ? String(schedule.every) : "15",
    days: [...(schedule?.days ?? [])],
    time: schedule?.time ?? "09:00",
    watch: Boolean(schedule?.path),
    path: schedule?.path ?? "",
    rules: schedule?.rules?.map((rule) => ({
      measure: rule.measure, field: rule.field ?? "", minus: rule.minus ?? "", where: rule.where ?? "", within: rule.within ? String(rule.within) : "", operator: rule.operator, number: String(rule.number),
    })) ?? [newRule()],
    match: schedule?.match ?? "all",
    repeat: schedule?.repeat ?? "once",
    pause: schedule?.pause ? String(schedule.pause) : "4",
    action: schedule?.action ?? "tell",
    project: schedule?.project ?? "",
    instructions: schedule?.instructions ?? "",
  };
}

const whole = (text: string): number | null => (/^\s*\d+\s*$/.test(text) ? Number(text) : null);

export type Problem = { field: string; message: string };

export function draftProblem(draft: ScheduleDraft, part: "all" | "watch" = "all"): Problem | null {
  if (part === "all" && draft.cadence === "every" && !whole(draft.every)) return { field: "every", message: "Enter a whole number of minutes from 1 to 1440." };
  if (!draft.watch) return null;
  if (draft.path.trim() === "") return { field: "path", message: "Choose a .jsonl file." };
  for (const [i, rule] of draft.rules.entries()) {
    if (readsField(rule.measure) && rule.field.trim() === "") return { field: `rules[${i}].field`, message: "Enter a field." };
    if (readsWithin(rule.measure) && rule.within.trim() !== "" && !whole(rule.within)) return { field: `rules[${i}].within`, message: "Enter whole minutes, or leave it empty." };
    if (rule.number.trim() === "" || !Number.isFinite(Number(rule.number))) return { field: `rules[${i}].number`, message: "Enter a number." };
  }
  if (part === "all" && draft.repeat === "pause" && !whole(draft.pause)) return { field: "pause", message: "Enter how many checks to skip." };
  return null;
}

function ruleOf(rule: RuleDraft): ScheduleRule {
  const field = readsField(rule.measure);
  return {
    measure: rule.measure,
    ...(field && rule.field.trim() !== "" ? { field: rule.field.trim() } : {}),
    ...(field && rule.minus.trim() !== "" ? { minus: rule.minus.trim() } : {}),
    ...(rule.where.trim() !== "" ? { where: rule.where.trim() } : {}),
    ...(readsWithin(rule.measure) && whole(rule.within) ? { within: whole(rule.within)! } : {}),
    operator: rule.operator,
    number: Number(rule.number),
  };
}

export const previewOf = (draft: ScheduleDraft): SchedulePreview => ({ path: draft.path.trim(), rules: draft.rules.map(ruleOf), match: draft.match });

export function definitionOf(draft: ScheduleDraft): ScheduleDefinition {
  const repeat = draft.repeat === "no_open_goal" && draft.action !== "goal" ? "once" : draft.repeat;
  return {
    name: draft.name.trim(),
    ...(draft.cadence === "every" ? { every: whole(draft.every) ?? 0 } : { days: weekDays.map((day) => day.value).filter((day) => draft.days.includes(day)), time: draft.time }),
    ...(draft.watch ? { ...previewOf(draft), repeat, ...(repeat === "pause" ? { pause: whole(draft.pause) ?? 0 } : {}) } : {}),
    action: draft.action,
    ...(draft.action === "goal" && draft.project !== "" ? { project: draft.project } : {}),
    instructions: draft.instructions.trim(),
  };
}

const fieldPrefix = /^(?:rules\[\d+\]\.)?[a-z_]+: /;

export const failureText = (failure: string): string => visible(failure.replace(fieldPrefix, ""));

export const scheduleGoneText = "This schedule was removed.";

export const problemText = (message: string): string => {
  const text = message.replace(/^invalid: /, "").replace(fieldPrefix, "");
  return `${text.charAt(0).toUpperCase()}${text.slice(1).replace(/\.$/, "")}.`;
};
