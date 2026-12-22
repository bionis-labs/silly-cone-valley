import type { Approval, Board, RuntimeCheck, Desk, FirstRunState, Goal, GoalSuggestion, HireNeed, Lane, NoteProposal, Persona, Project, Room, Root, Run, Task, Usage } from "../api.ts";
import type { DoneMark, FloorInput } from "../floormodel.ts";
import { goalsNeedingYou, noAutoApproval, tasksNeedingYou } from "../goalmodel.ts";
import { defaultAutoApproval } from "../holdmodel.ts";
import { hostDeskOf, showPack, spareDesksOf, type PackDesk } from "../pack.ts";
import type { ProgressFacts } from "../progressmodel.ts";

export const everySeat: Record<string, PackDesk> = Object.fromEntries([["erlich", hostDeskOf(showPack)], ...showPack.desks.flatMap((desk) => (desk.own === undefined ? [] : [[desk.own, desk]]))]);
export const hostSeat = hostDeskOf(showPack);
export const spareSeats = spareDesksOf(showPack);

export const noLane: Lane = { paused: false, reason: "", resumes_at: null, detail: "" };

export const okClaude: RuntimeCheck = { state: "ok", blocked: false, found: "2.1.332", minimum: "2.1.332", tested: "2.1.332", path: "/usr/local/bin/claude", printed: "" };

export const team = (lines: string): Persona[] =>
  lines
    .trim()
    .split("\n")
    .map((line) => {
      const [id, name, role] = line.split("\t");
      return { id, name, role };
    });

export const approval = (id: string, extra: Partial<Approval> = {}): Approval => ({
  id, tool_use_id: `tu-${id}`, tool: "Bash", tier: "T2", reason: "runtime_ask", input: JSON.stringify({ command: `echo ${id}` }), hash: "h".repeat(64), rules: [], keeps: [],
  opened_at: "2026-11-27T12:00:00Z", expires_at: "2026-11-27T13:00:00Z", ...extra,
});

export const run = (id: string, personaId: string, extra: Partial<Run> = {}): Run => ({
  id, persona_id: personaId, state: "live", waiting: false, turn_running: true, turns: 1, model: "m", workspace: "", confined: true, ended_as: "", started_at: "", ended_at: "",
  session: id, resumes_session: false, approvals: [], ...extra,
});

export const task = (id: string, extra: Partial<Task> = {}): Task => ({
  id, project_id: "p", title: `Task ${id}`, objective: "o", criteria: [], constraints: [], scope: [], state: "ready", persona_id: "", run_id: "", attempts: 0,
  branch: "", blocker: "", frozen: "", bases: [], commit: "", delivery: [], landings: [], checklist: [], attention: "",
  goal_id: "", deps: [], role: "", kind: "code", size: "", stalled: "", merge: "", waiting: "", waiting_needs_you: false, state_since: "", ...extra,
});

export const goal = (id: string, extra: Partial<Goal> = {}): Goal => ({
  id, project_id: "p", brief: `Brief ${id}`, state: "planning", branch: "", problem: "", note: "", answer: "", answered: false, plan: { rationale: "", items: [] }, tasks: [],
  total: 0, merged: 0, cancelled: 0, landings: [], published: false, folder_roots: [], plan_wait: "", auto_approval: noAutoApproval, ...extra,
});

export const deskOf = (runs: Run[], lane: Lane = noLane, runtime: RuntimeCheck = okClaude, firstRun: FirstRunState = "finished"): Desk => ({ as_of_seq: 1, lane_paused: lane.paused, lane, runtimes: { claude: runtime }, first_run: { state: firstRun }, owner: { look: null }, chip: false, max_live: 0, runs });

export const rootAt = (path: string, branch: string, id = "r"): Root => ({ id, kind: "repository", path, branch });
export const projectAt = (id: string, name: string, ...roots: Root[]): Project => ({ id, name, auto_approval: defaultAutoApproval, last_check: null, roots });
export const boardOf = (tasks: Task[]): Board => ({ as_of_seq: 1, projects: [projectAt("p", "Demo", rootAt("/r", "main"))], tasks });

export type World = { roster: Persona[]; runs: Run[]; tasks: Task[]; goals: Goal[]; rooms: Room[]; hires: HireNeed[]; suggestions: GoalSuggestion[]; notes: NoteProposal[]; lane: Lane | null; now: number; done: DoneMark[]; usage: Usage | null; progress: ProgressFacts };

export function inputOf(world: Partial<World> & { roster: Persona[] }): FloorInput {
  const runs = world.runs ?? [];
  const tasks = world.tasks ?? [];
  const goals = world.goals ?? [];
  return {
    roster: world.roster,
    runs,
    tasks,
    goals,
    cards: runs.flatMap((r) => r.approvals.map((a) => ({ run: r, approval: a }))),
    tasksWaiting: tasksNeedingYou(tasks),
    goalsWaiting: goalsNeedingYou(goals, tasks),
    hiresWaiting: world.hires ?? [],
    suggestionsWaiting: (world.suggestions ?? []).map((suggestion) => ({ personaId: "erlich", suggestion })),
    notesWaiting: world.notes ?? [],
    rooms: world.rooms ?? [],
    lane: world.lane ?? null,
    pack: showPack,
    now: world.now ?? Date.parse("2026-11-27T12:00:00Z"),
    done: world.done ?? [],
    usage: world.usage ?? null,
    ...(world.progress ? { progress: world.progress } : {}),
  };
}

export const note = (id: string, personaId: string, extra: Partial<NoteProposal> = {}): NoteProposal => ({
  id, persona_id: personaId, run_id: "r", title: `Note ${id}`, text: "t", state: "pending", proposed_at: "2026-12-01T12:00:00Z", decided_at: null, record_id: "", reason: "", ...extra,
});

export const room = (id: string, extra: Partial<Room> = {}): Room => ({
  id, state: "open", kind: "owner", task_id: "", other_task_id: "", goal_id: "", project_id: "", attempt: 0,
  parties: [{ id: "dinesh", name: "Dinesh", role: "builder" }, { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }],
  moderator: { id: "erlich", name: "Erlich", role: "host" }, topic: `Topic ${id}`, conversed: true, statements: 0, ending: "", closed_by: "", hold: "",
  waiting: "", turn_run_id: "", opened_at: "2026-12-01T12:00:00Z", ended_at: null, ...extra,
});
