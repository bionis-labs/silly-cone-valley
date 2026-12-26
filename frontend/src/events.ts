import type { Look } from "./voxel.js";

const shapes = {
  "persona.created": { persona_id: "string", name: "string", role: "string", custom: "boolean" },
  "persona.dismissed": { persona_id: "string" },
  "persona.rehired": { persona_id: "string", name: "string", role: "string", custom: "boolean" },
  "persona.updated": { persona_id: "string", from: "string", to: "string" },
  "persona.role_changed": { persona_id: "string", from: "string", to: "string" },
  "persona.brief_set": { persona_id: "string" },
  "persona.look_set": { persona_id: "string", look: "look" },
  "persona.title_set": { persona_id: "string", title: "string_or_null" },
  "persona.props_set": { persona_id: "string", props: "string[]" },
  "persona.desk_set": { persona_id: "string", from: "string_or_null", to: "string_or_null" },
  "persona.model_set": { persona_id: "string", from: "string_or_null", to: "string_or_null" },
  "persona.memory_set": { persona_id: "string", notes_enabled: "boolean", proposals: "boolean" },
  "persona.runtime_set": { persona_id: "string", runtime: "string" },
  "persona.setup_set": { persona_id: "string", own_setup: "boolean" },
  "persona.chrome_set": { persona_id: "string", chrome: "string_or_null" },
  "persona.send_home_pending": { persona_id: "string" },
  "persona.send_home_dropped": { persona_id: "string", reason: "string" },
  "persona.host_swap_pending": { persona_id: "string", old_host_role: "string" },
  "persona.host_swap_dropped": { persona_id: "string", reason: "string", note: "string" },
  "persona.role_pending": { persona_id: "string", role: "string" },
  "persona.role_dropped": { persona_id: "string", reason: "string" },
  "memory.proposed": { proposal_id: "string", persona_id: "string", run_id: "string", title: "string" },
  "memory.accepted": { proposal_id: "string", persona_id: "string", record_id: "string" },
  "memory.rejected": { proposal_id: "string", persona_id: "string", reason: "string" },
  "ask.opened": {
    ask_id: "string", kind: "string", persona_id: "string", run_id: "string", task_id: "string", goal_id: "string", room_id: "string", asked_in: "string",
    body: "ask_body", why: "string", blocking: "boolean", decide_by: "string_or_null", to: "string",
  },
  "ask.answered": { ask_id: "string", answers: "ask_picks", verdict: "string", note: "string", by: "string" },
  "ask.dismissed": { ask_id: "string", note: "string" },
  "ask.withdrawn": { ask_id: "string", run_id: "string", reason: "string" },
  "ask.delivered": { ask_id: "string", run_id: "string", route: "string", persona_id: "string" },
  "share.added": { share_id: "string", persona_id: "string", run_id: "string", task_id: "string", title: "string", note: "string", files: "share_files" },
  "share.removed": { share_id: "string" },
  "need.snoozed": { key: "string", until: "string" },
  "need.woken": { key: "string" },
  "schedule.saved": { schedule_id: "string", name: "string", by: "string" },
  "schedule.switched": { schedule_id: "string", on: "boolean" },
  "schedule.removed": { schedule_id: "string" },
  "schedule.fired": { schedule_id: "string" },
  "progress.set": { persona_id: "string", run_id: "string", task_id: "string", items: "progress_items" },
  "confirmation.requested": { confirmation_id: "string", command: "string", persona_id: "string", approval_id: "string" },
  "confirmation.decided": { confirmation_id: "string", decision: "string" },
  "confirmation.finished": { confirmation_id: "string", outcome: "string", reason: "string" },
  "settings.changed": { key: "string", from: "string_or_null", to: "string_or_null" },
  "persona.conversation_started": { persona_id: "string", session: "string" },
  "persona.conversation_ended": { persona_id: "string", session: "string" },
  "persona.message_queued": { persona_id: "string", message_id: "string", text: "string" },
  "persona.message_delivered": { persona_id: "string", message_id: "string", run_id: "string" },
  "persona.goal_suggested": { persona_id: "string", suggestion_id: "string", brief: "string" },
  "persona.suggestion_resolved": { persona_id: "string", suggestion_id: "string", outcome: "string", goal_id: "string" },
  "run.started": { run_id: "string", persona_id: "string", workspace: "string", model: "string", confined: "boolean" },
  "run.init.validated": { run_id: "string", cli_version: "string", tools: "string[]", permission_mode: "string" },
  "run.message": { run_id: "string", role: "string", text: "string" },
  "run.turn.completed": {
    run_id: "string", is_error: "boolean", terminal_reason: "string", turns: "number",
    input: "number", output: "number", cache_read: "number", cache_write: "number", cost_usd: "number", context_tokens: "number",
  },
  "run.compacted": { run_id: "string", result: "string", pre_tokens: "number", detail: "string" },
  "run.background_changed": { run_id: "string", work: "background_work" },
  "run.breaker_tripped": { run_id: "string", breaker: "string", action: "string", tool: "string", count: "number", detail: "string", enforced: "boolean" },
  "run.turn.interrupted": { run_id: "string", escalated: "boolean" },
  "run.interrupted": { run_id: "string", reason: "string" },
  "run.hibernated": { run_id: "string" },
  "run.resumed": { run_id: "string", cli_version: "string" },
  "run.ended": { run_id: "string", outcome: "string", exit_code: "number", swept: "number" },
  "tool.requested": { run_id: "string", tool_use_id: "string", tool: "string", input: "string", input_hash: "string", verdict: "string", tier: "string" },
  "tool.completed": { run_id: "string", tool_use_id: "string", is_error: "boolean", size: "number", preview: "string" },
  "approval.opened": {
    run_id: "string", approval_id: "string", tool_use_id: "string", tool: "string",
    input: "string", hash: "string", tier: "string", reason: "string", rules: "string[]", keeps: "string[]", expires_at: "string",
  },
  "approval.decided": { run_id: "string", approval_id: "string", tool_use_id: "string", decision: "string", keep: "string", rules: "string[]", note: "string" },
  "approval.expired": { run_id: "string", approval_id: "string", tool_use_id: "string", reason: "string" },
  "runtime.unknown_event": { run_id: "string", raw: "string" },
  "project.added": { project_id: "string", name: "string", root: "string", kind: "string", repository: "string", base_branch: "string" },
  "project.root_added": { project_id: "string", root: "string", kind: "string", repository: "string", branch: "string" },
  "project.root_changed": { project_id: "string", root: "string", branch: "string" },
  "project.root_removed": { project_id: "string", root: "string" },
  "task.created": { task_id: "string", project_id: "string", contract: "contract" },
  "task.edited": { task_id: "string", contract: "contract" },
  "task.ready": { task_id: "string" },
  "task.started": { task_id: "string", run_id: "string", persona_id: "string", attempt: "number" },
  "task.submitted": { task_id: "string", run_id: "string", commit: "string", tree: "string", checklist: "checklist" },
  "task.blocked": { task_id: "string", run_id: "string", reason: "string" },
  "task.released": { task_id: "string", run_id: "string", reason: "string" },
  "task.noted": { task_id: "string", run_id: "string", text: "string" },
  "task.changes_requested": { task_id: "string", gate: "string", commit: "string" },
  "task.sent_back": { task_id: "string", commit: "string", comments: "line_comments" },
  "task.review_waiting": { task_id: "string", commit: "string", role: "string" },
  "task.check_stalled": { task_id: "string", gate: "string", commit: "string", reason: "string" },
  "task.verified": { task_id: "string", commit: "string" },
  "task.review_set": { task_id: "string", from: "string", to: "string", by: "string", reason: "string" },
  "task.landed": { task_id: "string", landings: "landings" },
  "task.delivered": { task_id: "string", landings: "landings" },
  "task.frozen": { task_id: "string", reason: "string" },
  "task.unfrozen": { task_id: "string" },
  "task.breaker_tripped": { task_id: "string", breaker: "string", action: "string", count: "number", detail: "string", enforced: "boolean" },
  "task.deferred": { task_id: "string" },
  "task.undeferred": { task_id: "string" },
  "task.cancelled": { task_id: "string" },
  "receipt.recorded": { task_id: "string", receipt_id: "string", gate: "string", commit: "string", verdict: "string" },
  "firstrun.closed": { state: "string" },
  "owner.look_set": { look: "look" },
  "goal.submitted": { goal_id: "string", project_id: "string", brief: "string" },
  "goal.plan_proposed": { goal_id: "string", plan: "plan" },
  "goal.plan_failed": { goal_id: "string", problem: "string" },
  "goal.root_added": { goal_id: "string", root: "string", commit: "string" },
  "goal.replied": { goal_id: "string", answer: "string" },
  "goal.plan_sent_back": { goal_id: "string", note: "string" },
  "goal.approved": { goal_id: "string", task_ids: "string[]", approved_by: "string", note: "string" },
  "goal.auto_approval_held": { goal_id: "string", until: "string" },
  "goal.auto_approval_stopped": { goal_id: "string" },
  "goal.amendment_proposed": { goal_id: "string", amendment: "amendment" },
  "goal.amendment_rejected": { goal_id: "string", note: "string" },
  "goal.amended": { goal_id: "string", amendment: "amendment", task_ids: "string[]", approved_by: "string", note: "string" },
  "project.auto_approval_set": { project_id: "string", auto_approval: "auto_approval" },
  "goal.replanning": { goal_id: "string" },
  "goal.ready": { goal_id: "string" },
  "goal.shipped": { goal_id: "string", landings: "landings" },
  "goal.delivered": { goal_id: "string", landings: "landings" },
  "goal.published": { goal_id: "string" },
  "goal.cancelled": { goal_id: "string" },
  "task.goal_created": {
    task_id: "string", project_id: "string", goal_id: "string", deps: "string[]", role: "string", size: "string", priority: "number", contract: "contract",
  },
  "task.merged": { task_id: "string", goal_id: "string", commit: "string" },
  "task.published": { task_id: "string", goal_id: "string", record: "string", commit: "string" },
  "task.merge_failed": { task_id: "string", report: "string", base: "string" },
  "task.page_fetched": { task_id: "string", run_id: "string", requested: "string", final: "string", status: "number" },
  "task.review_page_fetched": { task_id: "string", run_id: "string", requested: "string", final: "string", status: "number" },
  "room.opened": {
    room_id: "string", trigger: "room_trigger", parties: "string[]", moderator: "string", topic: "string", facts: "string", state: "string", ending: "string",
  },
  "room.said": {
    room_id: "string", turn: "number", part: "string", persona_id: "string", run_id: "string", round: "number", stance: "string",
    text: "string", rationale: "string", refs: "string[]",
  },
  "room.turn_failed": { room_id: "string", turn: "number", run_id: "string", reason: "string" },
  "room.decided": { room_id: "string", decision: "string", rationale: "string", by: "string", replaces: "string" },
  "room.escalated": { room_id: "string", reason: "string" },
  "room.closed": { room_id: "string", by: "string", reason: "string" },
} as const;

const optionalShapes = {
  "persona.goal_suggested": { from: "string", project_id: "string" },
  "run.started": { skills: "skill_refs" },
  "run.init.validated": { note: "string" },
  "run.resumed": { note: "string" },
  "task.created": { work_type: "string", owner: "string", size: "string", review: "review" },
  "task.edited": { role: "string" },
  "task.goal_created": { kind: "string", review: "review" },
  "task.verified": { review: "string" },
  "task.review_set": { consults: "consults" },
  "task.merge_failed": { conflicts: "string[]" },
  "task.submitted": { delivery: "deliveries" },
  "receipt.recorded": { root: "string" },
  "persona.model_set": { from_model: "string", model: "string" },
  "goal.submitted": { schedule_id: "string" },
  "schedule.fired": { goal_id: "string" },
} as const;

export type ShareFileRef = { n: number; name: string; kind: string; media: string; size: number; hash: string; table: boolean; url: string; pair?: number; side?: string; label?: string };
export type LineComment = { path: string; side: string; line: number; quote: string; text: string };
export type TaskContract = { title: string; objective: string; criteria: string[]; constraints: string[]; scope: string[] };
export type ChecklistEntry = { criterion: string; met: boolean; evidence: string };
export type Consult = { role: string; ask: string };
export type ReviewChoice = { level: string; by: string; reason: string; consults?: Consult[] };
export type PlanItem = { key: string; contract: TaskContract; kind?: string; role: string; size: string; depends_on: string[]; review?: ReviewChoice };
export type Plan = { rationale: string; items: PlanItem[] };
export type AmendmentWire = { reason: string; brief: string; add: PlanItem[]; drop: string[] };
export type AutoApproval = { on: boolean; max_items: number; max_size: string; kinds: string[]; hold_seconds: number };
export type SkillRef = { id: string; hash: string };
export type LandingRef = { root: string; branch: string; pushed: boolean; pull_request: string; compare: string };
export type DeliveryRef = { root: string; commit?: string; tree?: string; changes?: { added: string[]; changed: string[]; removed: string[]; left: number } };
export type AskOption = { label: string; description: string; preview: string };
export type AskItem = { header: string; question: string; options: AskOption[]; recommended: string[]; multi_select: boolean };
export type AskBody = { questions: AskItem[]; title: string; plan: string };
export type AskPick = { picked: string[]; other: string };
export type ProgressItem = { text: string; state: string };
export type RoomTrigger = { kind: string; task_id: string; other_task_id: string; goal_id: string; project_id: string; attempt: number };

type Kinds = {
  string: string;
  number: number;
  boolean: boolean;
  "string[]": string[];
  contract: TaskContract;
  checklist: ChecklistEntry[];
  plan: Plan;
  amendment: AmendmentWire;
  auto_approval: AutoApproval;
  room_trigger: RoomTrigger;
  skill_refs: SkillRef[];
  landings: LandingRef[];
  deliveries: DeliveryRef[];
  look: Look | null;
  string_or_null: string | null;
  ask_body: AskBody;
  ask_picks: AskPick[];
  progress_items: ProgressItem[];
  background_work: { id: string; description: string; started_at: string }[];
  share_files: ShareFileRef[];
  review: ReviewChoice;
  consults: Consult[];
  line_comments: LineComment[];
};
type Shapes = typeof shapes;

export type EventType = keyof Shapes;
type OptionalShapes = typeof optionalShapes;
type Optional<T extends EventType> = T extends keyof OptionalShapes
  ? { [K in keyof OptionalShapes[T]]?: Kinds[OptionalShapes[T][K] & keyof Kinds] }
  : unknown;
export type EventData<T extends EventType> = { -readonly [K in keyof Shapes[T]]: Kinds[Shapes[T][K] & keyof Kinds] } & Optional<T>;
export type WireEvent<T extends EventType = EventType> = { seq: number; type: T; v: number; at: string; data: EventData<T> };
export type AnyEvent = { [T in EventType]: WireEvent<T> }[EventType];

export const eventTypes = Object.keys(shapes) as EventType[];

const checks: Record<keyof Kinds, (value: unknown) => boolean> = {
  string: (value) => typeof value === "string",
  number: (value) => typeof value === "number" && Number.isFinite(value),
  boolean: (value) => typeof value === "boolean",
  "string[]": (value) => isStrings(value),
  contract: (value) => isContract(value),
  checklist: (value) =>
    Array.isArray(value) &&
    value.every((entry) => isRecord(entry) && typeof entry.criterion === "string" && typeof entry.met === "boolean" && typeof entry.evidence === "string"),
  plan: (value) => isRecord(value) && typeof value.rationale === "string" && Array.isArray(value.items) && value.items.every(isPlanItem),
  amendment: (value) =>
    isRecord(value) && typeof value.reason === "string" && typeof value.brief === "string" && Array.isArray(value.add) && value.add.every(isPlanItem) && isStrings(value.drop),
  review: (value) => isReview(value),
  line_comments: (value) =>
    Array.isArray(value) &&
    value.every((c) => isRecord(c) && typeof c.path === "string" && typeof c.side === "string" && typeof c.line === "number" && typeof c.quote === "string" && typeof c.text === "string"),
  consults: (value) => isConsults(value),
  auto_approval: (value) =>
    isRecord(value) && typeof value.on === "boolean" && typeof value.max_items === "number" && typeof value.max_size === "string" && isStrings(value.kinds) && typeof value.hold_seconds === "number",
  skill_refs: (value) => Array.isArray(value) && value.every((ref) => isRecord(ref) && typeof ref.id === "string" && typeof ref.hash === "string"),
  landings: (value) =>
    Array.isArray(value) &&
    value.every((item) => isRecord(item) && typeof item.root === "string" && typeof item.branch === "string" && typeof item.pushed === "boolean" && typeof item.pull_request === "string" && typeof item.compare === "string"),
  deliveries: (value) =>
    Array.isArray(value) &&
    value.every(
      (item) =>
        isRecord(item) &&
        typeof item.root === "string" &&
        (item.commit === undefined || typeof item.commit === "string") &&
        (item.tree === undefined || typeof item.tree === "string") &&
        (item.changes === undefined || (isRecord(item.changes) && isStrings(item.changes.added) && isStrings(item.changes.changed) && isStrings(item.changes.removed) && typeof item.changes.left === "number")),
    ),
  look: (value) => value === null || isLook(value),
  string_or_null: (value) => value === null || typeof value === "string",
  ask_body: (value) =>
    isRecord(value) &&
    typeof value.title === "string" &&
    typeof value.plan === "string" &&
    Array.isArray(value.questions) &&
    value.questions.every(
      (item) =>
        isRecord(item) &&
        typeof item.header === "string" &&
        typeof item.question === "string" &&
        typeof item.multi_select === "boolean" &&
        isStrings(item.recommended) &&
        Array.isArray(item.options) &&
        item.options.every((option) => isRecord(option) && typeof option.label === "string" && typeof option.description === "string" && typeof option.preview === "string"),
    ),
  ask_picks: (value) => Array.isArray(value) && value.every((pick) => isRecord(pick) && isStrings(pick.picked) && typeof pick.other === "string"),
  share_files: (value) =>
    Array.isArray(value) &&
    value.every(
      (file) =>
        isRecord(file) &&
        typeof file.n === "number" &&
        typeof file.name === "string" &&
        typeof file.kind === "string" &&
        typeof file.media === "string" &&
        typeof file.size === "number" &&
        typeof file.hash === "string" &&
        typeof file.table === "boolean" &&
        typeof file.url === "string" &&
        (file.pair === undefined || typeof file.pair === "number") &&
        (file.side === undefined || typeof file.side === "string") &&
        (file.label === undefined || typeof file.label === "string"),
    ),
  progress_items: (value) => Array.isArray(value) && value.every((item) => isRecord(item) && typeof item.text === "string" && typeof item.state === "string"),
  background_work: (value) => Array.isArray(value) && value.every((item) => isRecord(item) && typeof item.id === "string" && typeof item.description === "string" && typeof item.started_at === "string"),
  room_trigger: (value) =>
    isRecord(value) &&
    typeof value.kind === "string" &&
    typeof value.task_id === "string" &&
    typeof value.other_task_id === "string" &&
    typeof value.goal_id === "string" &&
    typeof value.project_id === "string" &&
    typeof value.attempt === "number",
};

const lookOptionals = ["hair2", "outfit", "pattern", "accent", "under", "bottom", "pants", "shoes", "frame", "beard"];

export function isLook(value: unknown): value is Look {
  return (
    isRecord(value) &&
    ["skin", "hair", "style", "shirt"].every((field) => typeof value[field] === "string") &&
    lookOptionals.every((field) => value[field] === undefined || typeof value[field] === "string") &&
    isStrings(value.acc)
  );
}

function isPlanItem(item: unknown): boolean {
  return (
    isRecord(item) &&
    typeof item.key === "string" &&
    isContract(item.contract) &&
    typeof item.role === "string" &&
    typeof item.size === "string" &&
    isStrings(item.depends_on) &&
    (item.kind === undefined || typeof item.kind === "string") &&
    (item.review === undefined || isReview(item.review))
  );
}

function isContract(value: unknown): boolean {
  return (
    isRecord(value) &&
    typeof value.title === "string" &&
    typeof value.objective === "string" &&
    isStrings(value.criteria) &&
    isStrings(value.constraints) &&
    isStrings(value.scope)
  );
}

function isStrings(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === "string");
}

function isReview(value: unknown): boolean {
  return isRecord(value) && typeof value.level === "string" && typeof value.by === "string" && typeof value.reason === "string" && (value.consults === undefined || isConsults(value.consults));
}

function isConsults(value: unknown): boolean {
  return Array.isArray(value) && value.every((c) => isRecord(c) && typeof c.role === "string" && typeof c.ask === "string");
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function decodeEvent(raw: unknown): AnyEvent | undefined {
  if (!isRecord(raw) || typeof raw.seq !== "number" || typeof raw.type !== "string" || typeof raw.at !== "string" || !isRecord(raw.data)) {
    throw new TypeError("not an event envelope");
  }
  if (!Object.hasOwn(shapes, raw.type)) return undefined;
  const shape: Record<string, keyof Kinds> = shapes[raw.type as EventType];
  for (const [field, kind] of Object.entries(shape)) {
    if (!checks[kind](raw.data[field])) throw new TypeError(`${raw.type}: ${field} is not a ${kind}`);
  }
  for (const [field, kind] of Object.entries((optionalShapes as Record<string, Record<string, keyof Kinds>>)[raw.type] ?? {})) {
    if (raw.data[field] !== undefined && !checks[kind](raw.data[field])) throw new TypeError(`${raw.type}: ${field} is not a ${kind}`);
  }
  return raw as unknown as AnyEvent;
}

export function decodeEvents(raw: readonly unknown[]): AnyEvent[] {
  return raw.flatMap((item) => {
    try {
      const event = decodeEvent(item);
      return event === undefined ? [] : [event];
    } catch {
      return [];
    }
  });
}
