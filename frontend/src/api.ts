import { chatSearchQuery, type ChatPage } from "./chatsearchmodel.ts";
import type { DeliveryStage, DeliveryTarget } from "./deliverymodel.ts";
import type { Schedule, ScheduleCard, ScheduleDefinition, ScheduleList, SchedulePreview, ScheduleReading } from "./schedulesmodel.ts";
import type { CityWire } from "./citymodel.ts";
import { parseCityWork, type CityWork } from "./citysites.ts";
import type { WeatherWire } from "./floorweather.ts";
import type { Consult, ReviewChoice } from "./events.ts";
import type { CommentRoute, DraftComment } from "./linecommentsmodel.ts";
import type { ReviewLevel } from "./reviewmodel.ts";
import { parseShare, parseShareList, type Share, type ShareList } from "./sharemodel.ts";
import { parseAsk, parseAskList, type Ask, type AskCard, type AnswerPayload, type AskList } from "./askmodel.ts";
import { parseConfirmationList, parseRequired, type Confirmation, type ConfirmationList, type Decision } from "./confirmmodel.ts";
import type { NotifyPrefs, NotifySnapshot } from "./notifymodel.ts";
import { parsePush, type PushView } from "./pushmodel.ts";
import type { PairingWire } from "./pairingmodel.ts";
import { bulkPayload, payloadOf, type BulkProgress, type BulkResult, type BulkReview, type BulkScope, type GlobalSkills, type SkillDetail, type SkillInfo, type SkillPersona, type SkillRequest, type SkillReview, type SkillsSnapshot } from "./skillsmodel.ts";
import type { Look } from "./voxel.js";

export type Persona = { id: string; name: string; role: string; custom?: boolean; desk?: string | null; look?: Look; title?: string; props?: string[]; own_setup?: boolean; runtime?: string; going_home?: boolean; host_swap?: { old_host_role: string }; next_role?: string; suggestions?: GoalSuggestion[]; progress?: unknown };
export type ModelTier = "fast" | "deep";
export type ModelSource = "persona" | "role" | "default";
export type EffectiveModel = { effective: string; source: ModelSource; setting: string };
export type PersonaDetail = Persona & { brief: string; model_tier: ModelTier | null; model_name: string | null; model: EffectiveModel; notes_enabled: boolean; notes_mode: NotesMode; notes_proposals: boolean; own_setup: boolean; chrome: ChromeChoice; chrome_everyone: boolean };
export type ChromeChoice = "on" | "off" | null;
export type NotesMode = "at_once" | "proposals" | "off";
export type NoteProposalState = "pending" | "accepted" | "rejected";
export type NoteProposal = {
  id: string; persona_id: string; run_id: string; title: string; text: string; state: NoteProposalState;
  proposed_at: string; decided_at: string | null; record_id: string; reason: string; replayed?: boolean;
};
export type NoteProposals = { as_of_seq: number; proposals: NoteProposal[]; limits: { per_persona: number; total: number } };
export type HostSwap = { new_host: Persona; old_host: Persona; waiting_for?: string[] };
export type RunState = "starting" | "live" | "resuming" | "hibernated" | "interrupted" | "ended";
export type ApprovalReason = "runtime_ask";
export type ApprovalKeep = "task" | "always";
export type Approval = {
  id: string; tool_use_id: string; tool: string; tier: string; reason: ApprovalReason; input: string; hash: string; rules: string[]; keeps: ApprovalKeep[];
  opened_at: string; expires_at: string;
};
export type Run = {
  id: string; persona_id: string; state: RunState; waiting: boolean; turn_running: boolean; turns: number;
  model: string; workspace: string; confined: boolean; ended_as: string; started_at: string; ended_at: string; session: string; resumes_session: boolean; approvals: Approval[];
  reviews?: string;
};
export type LaneReason = "login" | "owner" | "usage_limit";
export type Lane = { paused: boolean; reason: LaneReason | ""; resumes_at: string | null; detail: string };
export type RuntimeState = "ok" | "ok_newer_minor" | "missing" | "too_old" | "unknown_version" | "not_signed_in";
export type RuntimeCheck = { kind?: string; state: RuntimeState; blocked: boolean; found: string; minimum: string; tested: string; path: string; printed: string; updated_at?: string | null; update_failure?: string };
export type FirstRunState = "open" | "finished" | "skipped";
export type Desk = { as_of_seq: number; lane_paused: boolean; lane: Lane; runtimes: Record<string, RuntimeCheck>; first_run: { state: FirstRunState }; owner: { look: Look | null }; chip: boolean; max_live: number; runs: Run[] };
export type RunPage = { run: Run; events: unknown[]; next_after: number; more: boolean };
export type RunHistory = { runs: Run[]; next: number };
export type Metrics = {
  as_of_seq: number; cards_opened: number; cards_decided: number; active_seconds: number;
  cards_per_agent_hour: number | null; median_decision_seconds: number | null;
};
export type Footprint = {
  app_folder: { path: string; size_bytes: number; last_write: string | null };
  checked: { title: string; base: string; reason: string; supported: boolean; expected: number; found: number; size_bytes: number; last_write: string | null }[];
  unchecked: { path: string; reason: string }[];
};
export type LogCheck = { ok: boolean; events: number; first_bad_seq?: number; reason?: string; checked_at: string };
export type SettingSource = "settings" | "environment" | "default";
export type EngineSetting = { group: string; key: string; label: string; value: string; variable: string; source: SettingSource; editable: boolean; input?: string };
export type EngineSettings = { entries: EngineSetting[] };
export type AutoApproval = { on: boolean; max_items: number; max_size: string; kinds: TaskKind[]; hold_seconds: number };
export type PlanCheck = { goal_id: string; brief: string; state: GoalState; qualified: boolean; reason: string; held: boolean; approved_by: "" | "owner" | "engine" };
export type RootKind = "repository" | "folder";
export type Root = { id: string; kind: RootKind; path: string; branch: string };
export type Project = { id: string; name: string; auto_approval: AutoApproval; last_check: PlanCheck | null; roots: Root[] };
export type RootCommit = { root: string; commit: string };
export type FolderChanges = { added: string[]; changed: string[]; removed: string[]; left: number };
export type Delivered = { root: string; commit?: string; tree?: string; changes?: FolderChanges };
export type Landing = { root: string; branch: string; pushed: boolean; pull_request: string; compare: string };
export type LinkKind = "pull_request" | "compare";
export type TaskKind = "code" | "document" | "research";
export type WorkType = "feature" | "fix" | "refactor" | "tests" | "chore" | "spike";
export type TaskSize = "S" | "M" | "L" | "XL";
export type TaskLabels = { work_type: "" | WorkType; owner: string; size: "" | TaskSize; review: "" | ReviewLevel };
export type Claim = { first: string; second: string; patterns: { first: string; second: string }[]; more?: number };
export type TaskState =
  | "draft" | "ready" | "active" | "verifying" | "changes_requested" | "verified" | "done" | "frozen" | "deferred" | "cancelled";
export type Task = {
  id: string; project_id: string; title: string; objective: string; criteria: { id: string; text: string }[];
  constraints: string[]; scope: string[]; state: TaskState; persona_id: string; run_id: string; attempts: number;
  branch: string; blocker: string; frozen: string; bases: RootCommit[]; commit: string; delivery: Delivered[]; landings: Landing[];
  checklist: { criterion: string; met: boolean; evidence: string }[];
  attention: "" | "blocked" | "frozen" | "approve" | "stalled";
  goal_id: string; deps: string[]; role: string; kind: TaskKind; size: string; review?: ReviewChoice; work_type?: string; owner?: string; stalled: string; merge: string; record?: string; waiting: string; waiting_needs_you: boolean; state_since: string; progress?: unknown; comments_to?: "" | CommentRoute;
};
export type HireNeed = { role: string; reason: string; tasks: { id: string; title: string }[]; candidates: string[] };
export type Hirable = { id: string; name: string; role: string; dismissed: boolean; look?: Look; title?: string; props?: string[] };
export type TeamNeed = { role: string; count: number; reason: string };
export type Board = { as_of_seq: number; projects: Project[]; tasks: Task[]; hires?: HireNeed[]; claims?: Claim[]; claims_too_many?: boolean };
export type Severity = "blocker" | "major" | "minor";
export type Citation = { path: string; line: number; quote: string };
export type Finding = { severity: Severity; category: string; path: string; line: number; text: string; fix: string };
export type ReviewReceipt = {
  verdict: "approved" | "changes_requested";
  categories: { category: string; result: "pass" | "fail"; evidence: Citation[] }[];
  findings: Finding[];
  dropped: number;
  reasoning: string;
};
export type Receipt = {
  id: string; root?: string; gate: string; verdict: string; commit: string; started_at: string; ended_at: string;
  evidence: { kind: string; ref: string; summary: string; notes: string[] }[];
  review: ReviewReceipt | null;
};
export type TaskPage = { task: Task; receipts: Receipt[]; events: unknown[]; next_after: number; more: boolean };
export type FileChange = { path: string; kind: string; added: number; removed: number; in_place?: boolean };
export type Review = { commit: string; files: FileChange[]; text: string; truncated: boolean };
export type Usage = {
  as_of_seq: number; lane: Lane; chip: boolean; limits: number;
  windows: { kind: string; status: string; utilization: number | null; resets_at: string | null; seen_at: string }[];
  personas: { persona_id: string; runs: number; turns: number; input_tokens: number; output_tokens: number; cache_read_tokens: number; cache_write_tokens: number; context_tokens: number }[];
  rooms: RoomsUsage;
};
export type RoomsUsage = {
  opened: number; decided: number; to_you: number; closed: number; runs: number; turns: number;
  input_tokens: number; output_tokens: number; cache_read_tokens: number; cache_write_tokens: number;
};
export type GoalState = "planning" | "proposed" | "running" | "ready_to_ship" | "shipped" | "cancelled";
export type PlanItem = {
  key: string; title: string; objective: string; criteria: string[]; constraints: string[]; scope: string[]; size: string; role: string; kind: TaskKind;
  depends_on: string[]; depends_on_keys: string[]; task_id: string; review?: ReviewChoice;
};
export type GoalTask = { task_id: string; key: string; title: string; state: TaskState; persona_id: string; kind: TaskKind; attempts: number; attention: Task["attention"]; record?: string };
export type Goal = {
  id: string; project_id: string; brief: string; state: GoalState; branch: string; problem: string; note: string; answer: string; answered: boolean;
  plan: { rationale: string; items: PlanItem[]; team_needs?: TeamNeed[] }; tasks: GoalTask[]; total: number; merged: number; cancelled: number;
  landings: Landing[]; published: boolean; folder_roots: string[]; plan_wait: "" | "persona_busy" | "slots_full" | "lane_paused" | "runtime_unusable" | "answer";
  pull_request?: string; ship_failure?: string;
  auto_approval: GoalAutoApproval;
  amendment?: GoalAmendment | null;
  issue?: IssueRefWire | null;
  schedule_id?: string;
};
export type IssueRefWire = { address: string; repo: string; number: number };
export type IssueWire = IssueRefWire & { title: string; body: string; labels: string[]; author: string; updated_at: string; goal_id: string };
export type ProjectIssuesWire = { repos: { root: string; repo: string }[]; issues: IssueWire[]; failure: string; more?: boolean };
export type GoalAmendment = { reason: string; brief: string; added: PlanItem[]; dropped: { key: string; title: string; task_id: string }[] };
export type GoalAutoApproval = { checked: boolean; reason: string; held_until: string | null; approved_by: "" | "owner" | "engine"; note: string };
export type GoalList = { as_of_seq: number; goals: Goal[] };
export type GoalTaskDetail = GoalTask & {
  deps: string[]; size: string; role: string; waiting: string; waiting_needs_you: boolean; merge: string; stalled: string;
  review: { verdict: string; findings: number; dropped: number } | null;
};
export type ShipTask = { task_id: string; title: string; commit: string; own: Receipt[] };
export type ShipCard = {
  roots: string[]; folder_roots: string[]; tasks: ShipTask[]; diff_problem: string;
  diff: { files: FileChange[]; total: number; added: number; removed: number; truncated: boolean } | null;
};
export type GoalDetail = { goal: Goal; tasks: GoalTaskDetail[]; ship: ShipCard | null };
export type ContractInput = { title: string; objective: string; criteria: string[]; constraints: string[]; scope: string[] };
export type TaskCard = { id: string; title: string; state: TaskState; goal_id: string; attempts: number; review_verdict: "" | "pass" | "fail"; kind: TaskKind };
export type RoomState = "open" | "deciding" | "decided" | "escalated" | "closed";
export type RoomKind = "review_pingpong" | "work_block" | "merge_conflict" | "owner";
export type RoomParty = { id: string; name: string; role: string };
export type Room = {
  id: string; state: RoomState; kind: RoomKind; task_id: string; other_task_id: string; goal_id: string; project_id: string; attempt: number;
  parties: RoomParty[]; moderator: RoomParty; topic: string; conversed: boolean; statements: number; ending: string; closed_by: "" | "owner" | "engine";
  hold: string; waiting: string; turn_run_id: string; opened_at: string; ended_at: string | null;
};
export type RoomStatement = {
  turn: number; part: "statement" | "summary" | "proposal" | "no_agreement" | "answer" | "owner"; persona_id: string; name: string; run_id: string;
  round: number; stance: string; text: string; rationale: string; refs: string[]; at: string;
};
export type RoomDecision = { text: string; rationale: string; by: "engine" | "owner"; at: string; record: string; replaces: string };
export type RoomDetail = Room & { facts: string; said: RoomStatement[]; decision: RoomDecision | null };
export type RoomList = { as_of_seq: number; rooms: Room[] };
export type RoomCard = { id: string; topic: string; role: "party" | "moderator"; state: RoomState; decision: string; task_id: string; goal_id: string };
export type ThreadItem = { seq: number; at: string | null; run_id: string; message_id: string; text: string } & (
  | { kind: "goal"; goal: Goal; task: null }
  | { kind: "task"; goal: null; task: TaskCard }
  | { kind: "room"; goal: null; task: null; room: RoomCard }
  | { kind: "ask"; goal: null; task: null; ask: AskCard }
  | { kind: "share"; goal: null; task: null; share: unknown }
  | { kind: "schedule"; goal: null; task: null; schedule: ScheduleCard }
  | { kind: "schedule_notice"; goal: null; task: null; notice: { name: string; read?: string } }
  | { kind: "owner" | "persona" | "queued" | "compaction"; goal: null; task: null }
);
export type BackgroundWork = { id: string; description: string; started_at: string };
export type Thread = {
  persona_id: string; role: string; conversation: string; live: boolean; live_run_id: string; chat: boolean; takes_messages: boolean; turn_running: boolean;
  background: BackgroundWork[]; context_tokens: number; context_window: number; items: ThreadItem[]; suggestions: GoalSuggestion[];
  next?: string;
  from_seq?: number;
};
export type GoalSuggestion = { id: string; brief: string; at: string | null; from?: string; project_id?: string };
export type SuggestionWaiting = { personaId: string; suggestion: GoalSuggestion };
export type Memory = {
  persona_id: string;
  notes: { id: string; title: string; text: string; saved_at: string }[];
  log: { at: string; kind: string; subject: string; text: string }[];
};
export type RecordType = "note" | "decision" | "standup" | "research";
export type RecordEntry = {
  id: string; type: RecordType; title: string; author: string; item: string; project: string; status: string; created: string; updated: string;
  readable: boolean; problem: string; snippet: string; snippet_start: number; snippet_end: number;
};
export type RecordsListing = {
  indexing: boolean; vault: string; state: { problem: string; waiting: number };
  counts: { note: number; decision: number; standup: number; research: number; knowledge: number }; not_records: number; partial: boolean; records: RecordEntry[];
};
export type RecordHeader = {
  id: string; type: RecordType; title: string; author: string; decided_by: string; item: string; run: string; project: string; status: string;
  created: string; updated: string; readable: boolean; problem: string; untrusted: boolean;
};
export type RecordLink = { target: string; id: string; title: string };
export type RecordBacklink = { id: string; type: RecordType; title: string };
export type RecordRevision = { commit: string; at: string; author: string; subject: string };
export type RecordSource = { id: string; url: string; title: string; opened: boolean; record: string };
export type RecordDetail = {
  record: RecordHeader; body: string; base_hash: string; editable: boolean; links: RecordLink[]; backlinks: RecordBacklink[]; history: RecordRevision[]; history_problem: string; sources: RecordSource[];
};
export type KnowledgeLevel = "global" | "project" | "root";
export type KnowledgeEntry = {
  id: string; level: KnowledgeLevel; project_id: string; root_id: string; title: string; when: string; text: string; status: "accepted" | "retired";
  author: string; updated_by: string; retired_by: string; retired_reason: string; item: string; run: string; created: string; updated: string; stale: boolean; base_hash: string;
};
export type KnowledgeCount = { level: KnowledgeLevel; project_id: string; root_id: string; count: number };
export type KnowledgeListing = { entries: KnowledgeEntry[]; matched: number; counts: KnowledgeCount[]; retired: number; stale: number; unreadable: number };
export type KnowledgeDetail = { entry: KnowledgeEntry; history: RecordRevision[]; history_problem: string };
export type KnowledgeSave = { id?: string; base_hash?: string; level: KnowledgeLevel; project_id?: string; root_id?: string; title: string; when?: string; text: string };
export type KnowledgeSaved = { entry: KnowledgeEntry; change: "created" | "changed" | "moved"; from: string; uncommitted: string };
export type KnowledgeRemoved = { id: string; title: string; commit: string; uncommitted: string };
export type RecordDiff = { commit: string; text: string; truncated: boolean };
export type EditCurrent = { base_hash: string; has_text: boolean; title: string; body: string };
export type EditResult = { id: string; base_hash: string; updated: string; revision: RecordRevision | null; uncommitted: string };
export type RecordsQuery = { type: "" | RecordType; author: string; item: string; status: string; q: string };
export type Sent = { message_id: string; run_id: string; queued: boolean; during_turn: boolean };
export type RosterSnapshot = { as_of_seq: number; personas: Persona[]; hirable?: Hirable[] };
export type Hello = { engine_version: string; protocol: string; capabilities: string[] };
export type ErrorCode =
  | "invalid" | "not_found" | "conflict" | "unauthenticated" | "forbidden" | "internal"
  | "run_busy" | "being_updated" | "lane_paused" | "runtime_unusable" | "shutting_down" | "approval_closed" | "unknown_run"
  | "workspace_unavailable" | "start_failed" | "standup_unavailable" | "open_unavailable" | "read_only" | "too_large"
  | "base_missing" | "planning_over" | "no_remote" | "nothing_submitted" | "audit_busy" | "audit_stopped";

type ErrorBody = { error?: { code?: ErrorCode; message?: string; field?: string; current?: EditCurrent; entry?: KnowledgeEntry } };

export class ApiError extends Error {
  readonly status: number;
  readonly code: ErrorCode;
  readonly field?: string;
  readonly current?: EditCurrent;
  readonly entry?: KnowledgeEntry;

  constructor(status: number, code: ErrorCode, message: string, field?: string, current?: EditCurrent, entry?: KnowledgeEntry) {
    super(message);
    this.status = status;
    this.code = code;
    this.field = field;
    this.current = current;
    this.entry = entry;
  }
}

export const isSessionEnded = (error: unknown) => error instanceof ApiError && error.status === 401;

export const isGone = (error: unknown): boolean => error instanceof ApiError && (error.code === "not_found" || (error.code === "invalid" && (error.field ?? "").endsWith("_id")));

export function messageOf(error: unknown): string {
  if (error instanceof ApiError) return error.message;
  const onPhone = globalThis.document?.documentElement?.dataset?.mobile !== undefined;
  return `Can't reach the ${onPhone ? "Remote" : "engine"}. Try again.`;
}

export function inputMessage(error: unknown): string {
  if (error instanceof ApiError && error.code === "invalid") return error.message.replace(/^invalid: /, "");
  return messageOf(error);
}

async function failure(response: Response): Promise<ApiError> {
  const body = (await response.json().catch(() => null)) as ErrorBody | null;
  const detail = body?.error;
  if (response.status === 401) {
    return new ApiError(401, "unauthenticated", detail?.message ?? "Your session ended.");
  }
  return new ApiError(
    response.status,
    detail?.code ?? "internal",
    detail?.message ?? "Something went wrong. Try again.",
    detail?.field,
    detail?.current,
    detail?.entry,
  );
}

async function send(path: string, init?: RequestInit): Promise<Response> {
  const response = await fetch(path, { credentials: "same-origin", ...init });
  if (!response.ok) throw await failure(response);
  return response;
}

export async function uploadFile(file: Blob, name: string): Promise<string> {
  const response = await send(`/api/v1/uploads?name=${encodeURIComponent(name)}`, { method: "POST", headers: { "X-SCV-Client": "1" }, body: file });
  return ((await response.json()) as { path: string }).path;
}

export async function exchangeToken(token: string): Promise<void> {
  await send("/auth/session", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ token }),
  });
}

export async function fetchHello(): Promise<Hello> {
  return (await send("/api/v1/hello")).json();
}

export async function fetchRoster(): Promise<RosterSnapshot> {
  return (await send("/api/v1/snapshot/roster")).json();
}

export async function fetchDesk(): Promise<Desk> {
  return (await send("/api/v1/snapshot/desk")).json();
}

export async function fetchConfirmations(): Promise<ConfirmationList | null> {
  return parseConfirmationList(await (await send("/api/v1/snapshot/confirmations")).json());
}

export async function fetchFootprint(): Promise<Footprint> {
  return (await send("/api/v1/snapshot/footprint")).json();
}

export async function fetchSettings(): Promise<EngineSettings> {
  return (await send("/api/v1/snapshot/settings")).json();
}

export async function fetchNotify(): Promise<NotifySnapshot> {
  return (await send("/api/v1/snapshot/notify")).json();
}

export async function fetchPushWire(): Promise<unknown> {
  return (await send("/api/v1/snapshot/push")).json();
}

export async function fetchPush(): Promise<PushView> {
  return parsePush(await fetchPushWire());
}

export const sendPush = (type: "push.register", body: object): Promise<void> => command(type, body).then(() => undefined);

export const setPush = (enabled: boolean) => command("push.set", { enabled });

export const setPushServiceAccount = (path: string) => command("push.set_service_account", { path });

export const setPushSettings = (path: string) => command("push.set_settings", { path });

export const testPush = async (): Promise<number> => (await command<{ sent: number }>("push.test")).sent;

export const setNotify = (prefs: NotifyPrefs) => command<NotifySnapshot>("notify.set", { disabled: prefs.disabled, quiet: prefs.quiet });

export const setAppearance = (primary: string, accent: string, theme: string) => command("appearance.set", { primary, accent, theme });

export type Appearance = { set: boolean; primary: string; accent: string; theme: string };

export async function fetchAppearance(): Promise<Appearance> {
  return (await send("/api/v1/snapshot/appearance")).json();
}

export async function fetchSkills(): Promise<SkillsSnapshot> {
  return (await send("/api/v1/snapshot/skills")).json();
}

export async function fetchSkill(id: string): Promise<SkillDetail> {
  return (await send(`/api/v1/snapshot/skill/${encodeURIComponent(id)}`)).json();
}

export async function fetchGlobalSkills(): Promise<GlobalSkills> {
  return (await send("/api/v1/snapshot/skills/global")).json();
}

export const previewSkill = (request: SkillRequest) =>
  request.kind === "global" ? command<SkillReview>("skill.copy_global", payloadOf(request)) : command<SkillReview>("skill.preview", payloadOf(request));

export const installSkill = (request: SkillRequest, hash: string, key?: string) =>
  command<SkillInfo>(request.kind === "global" ? "skill.copy_global" : "skill.install", { ...payloadOf(request), hash }, key);

export const previewRecommended = (scope: BulkScope) => command<BulkReview>("skill.preview_recommended", bulkPayload(scope));

export const installRecommended = (scope: BulkScope, hashes: Record<string, string>, key?: string) => command<BulkResult>("skill.install_recommended", { ...bulkPayload(scope), hashes }, key);

export async function fetchBulkProgress(): Promise<BulkProgress> {
  return (await send("/api/v1/snapshot/skills/bulk")).json();
}

export const removeSkill = (skillId: string) => command<{ removed: string }>("skill.remove", { skill_id: skillId });

export const setPersonaSkill = (personaId: string, skillId: string, enabled: boolean, key?: string) => command<SkillPersona>("persona.set_skill", { persona_id: personaId, skill_id: skillId, enabled }, key);

export async function fetchMetrics(): Promise<Metrics> {
  return (await send("/api/v1/snapshot/metrics")).json();
}

export async function fetchRunHistory(options: { persona?: string; before?: number; limit?: number } = {}): Promise<RunHistory> {
  const query = new URLSearchParams();
  if (options.persona !== undefined) query.set("persona", options.persona);
  if (options.before !== undefined && options.before > 0) query.set("before", String(options.before));
  if (options.limit !== undefined) query.set("limit", String(options.limit));
  const text = query.toString();
  return (await send(`/api/v1/snapshot/runs${text === "" ? "" : `?${text}`}`)).json();
}

export const taskImageUrl = (taskId: string, path: string): string => `/api/v1/snapshot/task/${encodeURIComponent(taskId)}/image?path=${encodeURIComponent(path)}`;

export async function fetchRun(runId: string): Promise<Run> {
  const page = (await (await send(`/api/v1/snapshot/run/${encodeURIComponent(runId)}?limit=1`)).json()) as RunPage;
  return page.run;
}

export async function fetchRunPage(runId: string, after: number): Promise<RunPage> {
  return (await send(`/api/v1/snapshot/run/${encodeURIComponent(runId)}?after=${after}&limit=500`)).json();
}

type CommandType =
  | "persona.rename" | "persona.add" | "persona.hire" | "persona.set_desk" | "persona.swap_desks" | "persona.dismiss" | "persona.cancel_pending" | "persona.make_host" | "persona.set_role" | "persona.set_brief" | "persona.set_look" | "owner.set_look" | "persona.set_title" | "persona.set_props" | "persona.set_model" | "persona.set_memory" | "persona.set_setup" | "persona.set_chrome" | "persona.set_runtime" | "team.set_runtime" | "memory.accept" | "memory.reject" | "persona.new_conversation" | "thread.send" | "suggestion.accept" | "suggestion.dismiss"
  | "run.send" | "run.interrupt" | "run.stop" | "run.stop_background" | "run.resume" | "approval.decide"
  | "lane.confirm_login" | "runtime.check" | "audit.verify" | "firstrun.close" | "lane.hold" | "lane.resume" | "project.add" | "project.root_add" | "project.root_remove" | "project.root_set" | "project.set_auto_approval"
  | "task.create" | "task.set_review" | "task.edit" | "task.ready" | "task.defer" | "task.undefer" | "task.cancel" | "task.unfreeze"
  | "task.start" | "task.resume" | "task.stop" | "task.open_link" | "task.approve" | "task.recheck" | "task.comment"
  | "room.open" | "room.post" | "room.decide" | "room.close" | "notify.set" | "appearance.set" | "weather.set" | "github.set" | "update.install" | "phone.pair_start" | "phone.pair_cancel" | "phone.pair_allow" | "phone.remove" | "push.set" | "push.set_service_account" | "push.set_settings" | "push.register" | "push.test" | "settings.set" | "always_blue.record" | "skill.preview" | "skill.install" | "skill.copy_global" | "skill.preview_recommended" | "skill.install_recommended" | "skill.remove" | "persona.set_skill" | "share.remove" | "share.save"
  | "goal.submit" | "goal.approve" | "goal.stop_auto_approval" | "goal.amend" | "goal.approve_amendment" | "goal.reject_amendment" | "goal.send_back" | "goal.replan" | "goal.cancel" | "goal.ship" | "goal.open_link" | "standup.write" | "record.open_source" | "link.open" | "record.edit" | "pull.fix"
  | "ask.answer" | "ask.dismiss" | "confirmation.decide" | "need.snooze" | "need.wake"
  | "knowledge.save" | "knowledge.retire" | "knowledge.restore" | "knowledge.delete"
  | "schedule.save" | "schedule.switch" | "schedule.remove" | "schedule.run";

export type Guarded<T> = { kind: "done"; result: T } | { kind: "confirm"; confirmation: Confirmation };

async function sendCommand<T>(type: CommandType, payload: object, key: string): Promise<Guarded<T>> {
  const response = await send("/api/v1/commands", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-SCV-Client": "1", "Idempotency-Key": key },
    body: JSON.stringify({ type, payload }),
  });
  if (response.status === 202) {
    const confirmation = parseRequired(await response.json().catch(() => null));
    if (confirmation === null) throw new ApiError(202, "internal", "The engine asked for a confirmation this page cannot read. Nothing was done.");
    return { kind: "confirm", confirmation };
  }
  return { kind: "done", result: ((await response.json()) as { result: T }).result };
}

async function command<T = unknown>(type: CommandType, payload: object = {}, asked: string = crypto.randomUUID()): Promise<T> {
  const sent = await sendCommand<T>(type, payload, asked);
  if (sent.kind === "confirm") throw new ApiError(202, "internal", "The engine asked for a confirmation this control does not show. Nothing was done.");
  return sent.result;
}

const guarded = <T = unknown>(type: CommandType, payload: object = {}, asked: string = crypto.randomUUID()): Promise<Guarded<T>> => sendCommand<T>(type, payload, asked);

export type CommentsSent = { outcome: CommentRoute; task_id: string; goal_id: string };

export const sendLineComments = (taskId: string, commit: string, comments: DraftComment[]) => command<CommentsSent>("task.comment", { task_id: taskId, commit, comments });

export const decideConfirmation = (confirmationId: string, decision: Decision, key?: string) => command<unknown>("confirmation.decide", { confirmation_id: confirmationId, decision }, key);

export function renamePersona(personaId: string, name: string): Promise<Persona> {
  return command<Persona>("persona.rename", { persona_id: personaId, name });
}

export const addPersona = (id: string, name: string, role: string, brief: string, key?: string) => command<Persona>("persona.add", { id, name, role, brief }, key);

export const hirePersona = (personaId: string, key?: string, desk?: string) => command<Persona>("persona.hire", desk === undefined ? { persona_id: personaId } : { persona_id: personaId, desk }, key);

export const setPersonaDesk = (personaId: string, desk: string | null) => command<Persona>("persona.set_desk", { persona_id: personaId, desk });

export const swapPersonaDesks = (a: string, b: string) => command<{ personas: Persona[] }>("persona.swap_desks", { a, b });

export const dismissPersona = (personaId: string, key?: string) => command<Persona>("persona.dismiss", { persona_id: personaId }, key);
export const cancelPending = (personaId: string, key?: string) => command<Persona>("persona.cancel_pending", { persona_id: personaId }, key);


export const makeHost = (personaId: string, oldHostRole: string, key?: string) => command<HostSwap>("persona.make_host", { persona_id: personaId, old_host_role: oldHostRole }, key);

export const setPersonaRole = (personaId: string, role: string) => command<Persona>("persona.set_role", { persona_id: personaId, role });

export const setPersonaBrief = (personaId: string, brief: string, key?: string) => command<PersonaDetail>("persona.set_brief", { persona_id: personaId, brief }, key);

export const setPersonaLook = (personaId: string, look: Look | null) => command<PersonaDetail>("persona.set_look", { persona_id: personaId, look });

export const setOwnerLook = (look: Look | null) => command<{ look: Look | null }>("owner.set_look", { look });

export const setPersonaTitle = (personaId: string, title: string | null) => command<PersonaDetail>("persona.set_title", { persona_id: personaId, title });

export const setPersonaProps = (personaId: string, props: string[] | null) => command<PersonaDetail>("persona.set_props", { persona_id: personaId, props });

export type ModelChoice = { tier: ModelTier | null } | { model: string | null };
export const setPersonaModel = (personaId: string, choice: ModelChoice) => command<PersonaDetail>("persona.set_model", { persona_id: personaId, ...choice });
export const setEngineSetting = (key: string, value: string | null) => command<EngineSettings>("settings.set", { key, value });

export const setTeamRuntime = (runtime: string) => command<{ runtime: string; moved: number }>("team.set_runtime", { runtime });
export const setPersonaRuntime = (personaId: string, runtime: string) => command<PersonaDetail>("persona.set_runtime", { persona_id: personaId, runtime });
export const setPersonaSetup = (personaId: string, ownSetup: boolean) => command<PersonaDetail>("persona.set_setup", { persona_id: personaId, own_setup: ownSetup });
export const setPersonaChrome = (personaId: string, chrome: ChromeChoice) => command<PersonaDetail>("persona.set_chrome", { persona_id: personaId, chrome });

export const setPersonaNoteProposals = (personaId: string, proposals: boolean) => command<PersonaDetail>("persona.set_memory", { persona_id: personaId, notes_proposals: proposals });

export const acceptNote = (proposalId: string, key?: string) => command<NoteProposal>("memory.accept", { proposal_id: proposalId }, key);

export const rejectNote = (proposalId: string, reason: string, key?: string) => command<NoteProposal>("memory.reject", { proposal_id: proposalId, reason }, key);

export async function fetchAsks(): Promise<AskList | null> {
  return parseAskList(await (await send("/api/v1/snapshot/asks")).json());
}

export async function fetchAsk(id: string): Promise<Ask | null> {
  return parseAsk(await (await send(`/api/v1/snapshot/ask/${encodeURIComponent(id)}`)).json());
}

export async function fetchShares(): Promise<ShareList | null> {
  return parseShareList(await (await send("/api/v1/snapshot/shares")).json());
}

export async function fetchSharedText(url: string): Promise<string> {
  return (await send(url)).text();
}

export const removeShare = async (shareId: string, key?: string): Promise<Share | null> => parseShare(await command<unknown>("share.remove", { share_id: shareId }, key));

export const saveShareFile = async (shareId: string, n: number): Promise<string> => (await command<{ name: string }>("share.save", { share_id: shareId, n })).name;

export type SnoozeChoice = "hour" | "four_hours" | "tomorrow";
export type SnoozeList = { as_of_seq: number; snoozes: { key: string; until: string }[] };

export const fetchSnoozes = async (): Promise<SnoozeList> => (await send("/api/v1/snapshot/snoozes")).json();

export const snoozeNeed = (key: string, choice: SnoozeChoice, asked?: string) => command<{ key: string; until: string }>("need.snooze", { key, for: choice }, asked);

export const wakeNeed = (key: string, asked?: string) => command<unknown>("need.wake", { key }, asked);

export const answerAsk = async (payload: AnswerPayload, key?: string): Promise<Ask | null> => parseAsk(await command<unknown>("ask.answer", payload, key));

export const dismissAsk = async (askId: string, note: string, key?: string): Promise<Ask | null> => parseAsk(await command<unknown>("ask.dismiss", note.trim() === "" ? { ask_id: askId } : { ask_id: askId, note: note.trim() }, key));

export async function fetchNoteProposals(): Promise<NoteProposals> {
  return (await send("/api/v1/snapshot/note-proposals")).json();
}

export const setPersonaMemory = (personaId: string, notesEnabled: boolean) => command<PersonaDetail>("persona.set_memory", { persona_id: personaId, notes_enabled: notesEnabled });

export async function fetchPersona(personaId: string): Promise<PersonaDetail> {
  return (await send(`/api/v1/snapshot/persona/${encodeURIComponent(personaId)}`)).json();
}

export type AlwaysBlueStanding = { persona: string; best: number; games: number; blue: number; yellow: number };
export type AlwaysBlueBoard = { version: number; office: { games: number; blue: number; yellow: number; longest: { streak: number; players: string[]; at: string } | null }; ranking: AlwaysBlueStanding[] };
export type AlwaysBlueGame = { game_id: string; players: string[]; catches: { persona: string; colour: "blue" | "yellow" }[] };

export async function fetchAlwaysBlue(): Promise<AlwaysBlueBoard> {
  return (await send("/api/v1/snapshot/always-blue")).json();
}

export const recordAlwaysBlue = (game: AlwaysBlueGame) => command<{ recorded: boolean }>("always_blue.record", game, game.game_id);

export async function fetchBoard(): Promise<Board> {
  return (await send("/api/v1/snapshot/board")).json();
}

export async function fetchTask(id: string): Promise<TaskPage> {
  return (await send(`/api/v1/snapshot/task/${encodeURIComponent(id)}?limit=1000`)).json();
}

export async function fetchReview(id: string): Promise<Review> {
  return (await send(`/api/v1/snapshot/task/${encodeURIComponent(id)}/review`)).json();
}

export async function fetchUsage(): Promise<Usage> {
  return (await send("/api/v1/snapshot/usage")).json();
}

const rootField = (root: string | undefined) => (root === undefined || root === "" ? {} : { root });

const kindField = (kind: RootKind | undefined) => (kind === "folder" ? { kind } : {});

export const addProject = (name: string, repository: string, baseBranch: string, key?: string, root?: string, kind?: RootKind) =>
  command<Project>("project.add", { name, ...rootField(root), ...kindField(kind), repository, base_branch: baseBranch }, key);

export const addRoot = (projectId: string, repository: string, branch: string, key?: string, root?: string, kind?: RootKind) =>
  command<Project>("project.root_add", { project_id: projectId, ...rootField(root), ...kindField(kind), repository, branch }, key);

export const removeRoot = (projectId: string, root: string, key?: string) => command<Project>("project.root_remove", { project_id: projectId, root }, key);

export const setRoot = (projectId: string, root: string, branch: string, key?: string) => command<Project>("project.root_set", { project_id: projectId, root, branch }, key);

export const setAutoApproval = (projectId: string, settings: AutoApproval, key?: string) =>
  guarded<Project & { ended_holds: number }>("project.set_auto_approval", { project_id: projectId, ...settings }, key);


export const createTask = (projectId: string, contract: ContractInput, key?: string, labels?: Partial<TaskLabels>) =>
  command<Task>("task.create", { project_id: projectId, ...contract, ...withoutBlanks(labels ?? {}) }, key);

const withoutBlanks = (labels: Partial<TaskLabels>): Partial<TaskLabels> => Object.fromEntries(Object.entries(labels).filter(([, value]) => value !== "" && value !== undefined));

export const setTaskReview = (taskId: string, level: ReviewLevel, reason: string, key?: string) =>
  command<Task>("task.set_review", { task_id: taskId, level, ...(reason.trim() === "" ? {} : { reason: reason.trim() }) }, key);

export const setTaskConsults = (taskId: string, level: ReviewLevel, reason: string, consults: Consult[], key?: string) =>
  command<Task>("task.set_review", { task_id: taskId, level, ...(reason.trim() === "" ? {} : { reason: reason.trim() }), consults }, key);

export const editTask = (taskId: string, contract: ContractInput, role?: string) => command<Task>("task.edit", { task_id: taskId, ...contract, ...(role === undefined ? {} : { role }) });

export const moveTask = (kind: "ready" | "defer" | "undefer" | "cancel" | "unfreeze" | "stop" | "resume", taskId: string) =>
  command<Task>(`task.${kind}`, { task_id: taskId });

export const startTask = (taskId: string, personaId: string) => command<Task>("task.start", { task_id: taskId, persona_id: personaId });

export const openLink = (taskId: string, root: string, link: LinkKind) => command("task.open_link", { task_id: taskId, root, link });

export const approveTask = (taskId: string, stage?: DeliveryStage) => guarded<{ task: Task; note: string }>("task.approve", stage === undefined ? { task_id: taskId } : { task_id: taskId, stage });

export const sendToRun = (runId: string, text: string, key?: string) => command("run.send", { run_id: runId, text }, key);

export const moveRun = (kind: "interrupt" | "resume" | "stop", runId: string) => command(`run.${kind}`, { run_id: runId });

export const stopBackground = (runId: string, workId: string) => command("run.stop_background", { run_id: runId, work_id: workId });

export type ApprovalDecision = { approval_id: string; decision: "allow" | "deny"; note: string; keep?: ApprovalKeep };

export const decideApproval = (body: ApprovalDecision, key?: string) => guarded("approval.decide", body, key);

export const confirmLogin = () => command("lane.confirm_login");

export const checkRuntime = (kind?: string) => command<RuntimeCheck>("runtime.check", kind === undefined ? {} : { kind });

export type ModelOption = { id: string; name: string; description: string; default: boolean; efforts: string[]; default_effort: string };
export type ModelList = { models: ModelOption[]; error: string };

export async function fetchModels(runtime: string): Promise<ModelList> {
  return (await send(`/api/v1/snapshot/models?runtime=${encodeURIComponent(runtime)}`)).json();
}

export const verifyLog = (key?: string) => command<LogCheck>("audit.verify", {}, key);

export const closeFirstRun = (how: "finished" | "skipped") => command<{ state: FirstRunState }>("firstrun.close", { how });

export const holdLane = () => command<Lane>("lane.hold");

export const resumeLane = () => command<Lane>("lane.resume");

export async function fetchRooms(): Promise<RoomList> {
  return (await send("/api/v1/snapshot/rooms")).json();
}

export async function fetchRoom(id: string): Promise<RoomDetail> {
  return (await send(`/api/v1/snapshot/room/${encodeURIComponent(id)}`)).json();
}

export const openRoom = (personaIds: string[], topic: string, key?: string) => command<RoomDetail>("room.open", { persona_ids: personaIds, topic }, key);

export const postInRoom = (roomId: string, text: string, key?: string) => command<RoomDetail>("room.post", { room_id: roomId, text }, key);

export const decideRoom = (roomId: string, decision: string, key?: string) => command<RoomDetail>("room.decide", { room_id: roomId, decision }, key);

export const closeRoom = (roomId: string) => command<RoomDetail>("room.close", { room_id: roomId });

export async function fetchGoals(): Promise<GoalList> {
  return (await send("/api/v1/snapshot/goals")).json();
}

export async function fetchGoal(id: string): Promise<GoalDetail> {
  return (await send(`/api/v1/snapshot/goal/${encodeURIComponent(id)}`)).json();
}

export const submitGoal = (projectId: string, brief: string, key?: string, issue?: string) => command<Goal & { existing?: boolean }>("goal.submit", { project_id: projectId, brief, ...(issue === undefined ? {} : { issue }) }, key);

export async function fetchProjectIssues(projectId: string, only: "" | "repos" = ""): Promise<ProjectIssuesWire> {
  return (await send(`/api/v1/snapshot/project/${encodeURIComponent(projectId)}/issues${only === "" ? "" : `?repos=only`}`)).json();
}

export const approveGoal = (goalId: string, reviews?: Record<string, ReviewLevel>) => command<Goal>("goal.approve", { goal_id: goalId, ...(reviews === undefined ? {} : { reviews }) });

export const stopAutoApproval = (goalId: string) => command<Goal>("goal.stop_auto_approval", { goal_id: goalId });

export type AmendedItem = {
  key: string; title: string; objective: string; criteria: string[]; constraints?: string[]; scope?: string[]; kind: TaskKind; role: string; size: string; depends_on?: string[]; review?: ReviewLevel; review_reason?: string;
};
export type AmendInput = { reason: string; brief?: string; add?: AmendedItem[]; drop?: string[] };

export const amendGoal = (goalId: string, amendment: AmendInput) => command<Goal>("goal.amend", { goal_id: goalId, ...amendment });

export const approveAmendment = (goalId: string) => command<Goal>("goal.approve_amendment", { goal_id: goalId });

export const rejectAmendment = (goalId: string, note: string) => command<Goal>("goal.reject_amendment", { goal_id: goalId, note });

export const sendBackGoal = (goalId: string, note: string) => command<Goal>("goal.send_back", { goal_id: goalId, note });

export const replanGoal = (goalId: string) => command<Goal>("goal.replan", { goal_id: goalId });

export const cancelGoal = (goalId: string) => command<Goal>("goal.cancel", { goal_id: goalId });

export const shipGoal = (goalId: string, stage?: DeliveryStage) => guarded<{ goal: Goal; note: string }>("goal.ship", stage === undefined ? { goal_id: goalId } : { goal_id: goalId, stage });

export type PullPhase = "draft" | "open" | "merged" | "closed" | "unknown";
export type PullRequestInfo = { root: string; address: string; phase: PullPhase };

export async function fetchGoalPullRequests(id: string): Promise<PullRequestInfo[]> {
  return ((await (await send(`/api/v1/snapshot/goal-pull-requests/${encodeURIComponent(id)}`)).json()) as { pull_requests: PullRequestInfo[] }).pull_requests;
}

export async function fetchTaskPullRequests(id: string): Promise<PullRequestInfo[]> {
  return ((await (await send(`/api/v1/snapshot/task-pull-requests/${encodeURIComponent(id)}`)).json()) as { pull_requests: PullRequestInfo[] }).pull_requests;
}

export const openGoalLink = (goalId: string, root: string, link: LinkKind) => command("goal.open_link", { goal_id: goalId, root, link });

export const recheckTask = (taskId: string) => command<Task>("task.recheck", { task_id: taskId });

export async function fetchThread(personaId: string, before = ""): Promise<Thread> {
  const query = before === "" ? "" : `?before=${encodeURIComponent(before)}`;
  return (await send(`/api/v1/snapshot/thread/${encodeURIComponent(personaId)}${query}`)).json();
}

export async function fetchChatSearch(q: string, persona: string, before: string): Promise<ChatPage> {
  return (await send(`/api/v1/snapshot/chat-search${chatSearchQuery(q, persona, before)}`)).json();
}

export const sendToThread = (personaId: string, text: string, key?: string) => command<Sent>("thread.send", { persona_id: personaId, text }, key);

export const acceptSuggestion = (personaId: string, suggestionId: string, projectId: string) =>
  command<Goal>("suggestion.accept", { persona_id: personaId, suggestion_id: suggestionId, project_id: projectId });

export const dismissSuggestion = (personaId: string, suggestionId: string) => command("suggestion.dismiss", { persona_id: personaId, suggestion_id: suggestionId });

export const newConversation = (personaId: string) => command("persona.new_conversation", { persona_id: personaId });

export async function fetchMemory(personaId: string): Promise<Memory> {
  return (await send(`/api/v1/snapshot/memory/${encodeURIComponent(personaId)}`)).json();
}

export const writeStandup = (key?: string) => command<{ record_id: string }>("standup.write", {}, key);

export const openSource = (recordId: string, sourceId: string, expectHost: string, key?: string) => command("record.open_source", { record_id: recordId, source_id: sourceId, expect_host: expectHost }, key);
export const openWebLink = (url: string, key?: string) => command("link.open", { url }, key);

export type RecordEdit = { id: string; base_hash: string; title: string; body: string };

export const editRecord = (edit: RecordEdit, key?: string) => command<EditResult>("record.edit", edit, key);

export async function fetchRecords(query: string): Promise<RecordsListing> {
  return (await send(`/api/v1/snapshot/records${query}`)).json();
}

export async function fetchRecord(id: string): Promise<RecordDetail> {
  return (await send(`/api/v1/snapshot/record/${id.split("/").map(encodeURIComponent).join("/")}`)).json();
}

export async function fetchRecordDiff(id: string, commit: string): Promise<RecordDiff> {
  return (await send(`/api/v1/snapshot/record-diff/${id.split("/").map(encodeURIComponent).join("/")}?commit=${encodeURIComponent(commit)}`)).json();
}

const knowledgePath = (id: string) => id.split("/").map(encodeURIComponent).join("/");

export const saveKnowledge = (entry: KnowledgeSave, key?: string) => command<KnowledgeSaved>("knowledge.save", entry, key);
export const retireKnowledge = (id: string, reason: string, key?: string) => command<KnowledgeRemoved>("knowledge.retire", reason.trim() === "" ? { id } : { id, reason: reason.trim() }, key);
export const restoreKnowledge = (id: string, key?: string) => command<KnowledgeSaved>("knowledge.restore", { id }, key);
export const deleteKnowledge = (id: string, key?: string) => command<KnowledgeRemoved>("knowledge.delete", { id }, key);

export async function fetchKnowledge(query: string): Promise<KnowledgeListing> {
  return (await send(`/api/v1/snapshot/knowledge${query}`)).json();
}

export async function fetchKnowledgeEntry(id: string): Promise<KnowledgeDetail> {
  return (await send(`/api/v1/snapshot/knowledge/${knowledgePath(id)}`)).json();
}

export async function fetchKnowledgeDiff(id: string, commit: string): Promise<RecordDiff> {
  return (await send(`/api/v1/snapshot/knowledge-diff/${knowledgePath(id)}?commit=${encodeURIComponent(commit)}`)).json();
}

export type FolderEntry = { name: string; path: string; git: boolean; within?: string };

export type FileEntry = { name: string; path: string; size: number };

export type FolderListing = {
  path: string;
  parent: string;
  home: string;
  crumbs: { name: string; path: string }[];
  git: boolean;
  branch: string;
  entries: FolderEntry[];
  more: boolean;
  found: FolderEntry[];
  found_more: boolean;
  files: FileEntry[];
  files_more: boolean;
};

export async function fetchWeather(): Promise<WeatherWire> {
  return (await send("/api/v1/snapshot/weather")).json();
}

export const setWeather = (place: string | null) => command<{ place: string }>("weather.set", { place });

export type GithubEventWire = { at: string; kind: string; line: string; address: string; told: boolean };

export type RedPullWire = { address: string; repo: string; number: number; title: string; tries: number; reason: "host_off" | "tries_spent" | "not_finished" };

export type GithubWire = { watch: boolean; host_acts: boolean; personas_act: boolean; delivery: DeliveryTarget; login: string; checked_at: string | null; failure: string; open: number; events: GithubEventWire[]; red: RedPullWire[] };

export const fixPull = (address: string, key?: string) => command<{ id: string }>("pull.fix", { address }, key);

export async function fetchGithub(): Promise<GithubWire> {
  return (await send("/api/v1/snapshot/github")).json();
}

export const setGithub = (choices: Pick<GithubWire, "watch" | "host_acts" | "personas_act" | "delivery">) => command<Pick<GithubWire, "watch" | "host_acts" | "personas_act" | "delivery">>("github.set", choices);

export type UpdateWire = { current: string; latest: string; available: boolean; phase: "idle" | "upgrading" | "upgraded" | "failed"; failure: string };

export async function fetchUpdate(): Promise<UpdateWire> {
  return (await send("/api/v1/snapshot/update")).json();
}

export const installUpdate = () => command<UpdateWire>("update.install", {});

export type PhoneHost = { port: number; command: string };

export async function fetchPhoneHost(): Promise<PhoneHost> {
  return (await send("/api/v1/snapshot/phone-host")).json();
}

export async function fetchPhonePairing(): Promise<PairingWire> {
  return (await send("/api/v1/snapshot/phone-pairing")).json();
}

export const startPairing = () => guarded<PairingWire>("phone.pair_start");

export const cancelPairing = () => guarded<PairingWire>("phone.pair_cancel");

export const allowPairing = (host: PhoneHost, pairing: { session: string; code: string }) =>
  guarded<{ added: boolean }>("phone.pair_allow", { session: pairing.session, code: pairing.code, port: host.port, command: host.command });

export type PairedPhone = { fingerprint: string; comment: string };

export async function fetchPairedPhones(): Promise<PairedPhone[]> {
  return ((await (await send("/api/v1/snapshot/phones")).json()) as { phones: PairedPhone[] }).phones;
}

export const removePhone = (fingerprint: string) => guarded<{ removed: number }>("phone.remove", { fingerprint });

export async function fetchCity(project: string): Promise<CityWire> {
  return (await send(`/api/v1/snapshot/city?${new URLSearchParams({ project })}`)).json();
}

export async function fetchCityWork(project: string): Promise<CityWork | null> {
  return parseCityWork(await (await send(`/api/v1/snapshot/city-work?${new URLSearchParams({ project })}`)).json());
}

export async function fetchCityFile(project: string, root: string, path: string): Promise<unknown> {
  return (await send(`/api/v1/snapshot/city-file?${new URLSearchParams({ project, root, path })}`)).json();
}

export async function fetchWrap(week: string): Promise<unknown> {
  return (await send(`/api/v1/snapshot/wrap${week === "" ? "" : `?${new URLSearchParams({ week })}`}`)).json();
}

export async function fetchFolders(path: string, query: string, hidden: boolean, files = false): Promise<FolderListing> {
  return (await send(`/api/v1/snapshot/folders?${new URLSearchParams({ path, query, hidden: hidden ? "1" : "0", ...(files ? { files: "1" } : {}) })}`)).json();
}

export async function fetchSchedules(): Promise<ScheduleList> {
  return (await send("/api/v1/snapshot/schedules")).json();
}

export async function previewSchedule(draft: SchedulePreview): Promise<ScheduleReading> {
  return (await send("/api/v1/schedules/preview", { method: "POST", headers: { "Content-Type": "application/json", "X-SCV-Client": "1" }, body: JSON.stringify(draft) })).json();
}

export const saveSchedule = (scheduleId: string, definition: ScheduleDefinition, key?: string) =>
  command<Schedule>("schedule.save", scheduleId === "" ? definition : { schedule_id: scheduleId, ...definition }, key);

export const switchSchedule = (scheduleId: string, on: boolean) => command<Schedule>("schedule.switch", { schedule_id: scheduleId, on });

export const removeSchedule = (scheduleId: string) => command<object>("schedule.remove", { schedule_id: scheduleId });

export const runSchedule = (scheduleId: string, key?: string) => command<Schedule>("schedule.run", { schedule_id: scheduleId }, key);
