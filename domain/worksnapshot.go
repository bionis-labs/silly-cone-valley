package domain

import (
	"slices"
	"time"
)

type ProjectSnapshot struct {
	ID           ProjectID
	Name         Name
	Roots        []RootSnapshot
	AutoApproval AutoApprovalSettings
}

func (p Project) Snapshot() ProjectSnapshot {
	s := ProjectSnapshot{ID: p.id, Name: p.name, AutoApproval: p.auto}
	for _, r := range p.roots {
		s.Roots = append(s.Roots, r.Snapshot())
	}
	return s
}

func RestoreProject(s ProjectSnapshot) Project {
	p := Project{id: s.ID, name: s.Name, auto: s.AutoApproval}
	for _, r := range s.Roots {
		p.roots = append(p.roots, RestoreRoot(r))
	}
	return p
}

type TaskSnapshot struct {
	ID        TaskID
	ProjectID ProjectID
	Contract  ContractRecord
	State     TaskState
	Persona   PersonaID
	Run       RunID
	Attempts  int
	Pin       Pin
	Blocker   string
	Delivery  Delivery
	Checklist []ChecklistEntry
	Frozen    string
	Landings  []RootLanding
	Goal      GoalID
	Deps      []TaskID
	Role      Role
	Kind      TaskKind
	Size      Size
	WorkType  WorkType
	Owner     PersonaID
	Priority  int
	Merge     string
	Stalled   string
	Record    RecordID
	Review    ReviewRecord
	Ask       OwnerAsk
}

func (t Task) Snapshot() TaskSnapshot {
	return TaskSnapshot{
		ID: t.id, ProjectID: t.project, Contract: t.contract.record(), State: t.state, Persona: t.persona, Run: t.run, Attempts: t.attempts,
		Pin: t.pin, Blocker: t.blocker, Delivery: t.delivery, Checklist: t.checklist.Entries(), Frozen: t.frozen, Landings: slices.Clone(t.landings),
		Goal: t.goal, Deps: slices.Clone(t.deps), Role: t.role, Kind: t.kind, Size: t.size, WorkType: t.workType, Owner: t.owner, Priority: t.priority, Merge: t.merge, Stalled: t.stalled, Record: t.record,
		Review: t.review.Record(), Ask: t.OwnerAsk(),
	}
}

func RestoreTask(s TaskSnapshot) (Task, error) {
	if !slices.Contains(taskStates, s.State) {
		return Task{}, invalid("state", "is not a task state")
	}
	contract, err := ParseContract(ContractInput{Title: s.Contract.Title, Objective: s.Contract.Objective, Criteria: s.Contract.Criteria, Constraints: s.Contract.Constraints, Scope: s.Contract.Scope})
	if err != nil {
		return Task{}, err
	}
	kind, err := ParseTaskKind(s.Kind.String())
	if err != nil {
		return Task{}, err
	}
	review, err := RestoreReviewChoice(s.Review)
	if err != nil {
		return Task{}, err
	}
	t := Task{
		id: s.ID, project: s.ProjectID, contract: contract, state: s.State, persona: s.Persona, run: s.Run, attempts: s.Attempts,
		pin: s.Pin, blocker: s.Blocker, delivery: s.Delivery, frozen: s.Frozen, landings: slices.Clone(s.Landings),
		goal: s.Goal, deps: slices.Clone(s.Deps), role: s.Role, kind: kind.unlessCode(), size: s.Size, workType: s.WorkType, owner: s.Owner, priority: s.Priority, merge: s.Merge, stalled: s.Stalled, record: s.Record,
		review: review, ask: s.Ask,
	}
	if err := t.checkGoalFields(); err != nil {
		return Task{}, err
	}
	if len(s.Checklist) > 0 {
		if t.checklist, err = ParseChecklist(contract.criteria, s.Checklist); err != nil {
			return Task{}, err
		}
	}
	return t, t.checkInvariants()
}

var startedStates = []TaskState{TaskStateActive, TaskStateVerifying, TaskStateChangesRequested, TaskStateVerified, TaskStateDone, TaskStateFrozen}

func (t Task) checkInvariants() error {
	started := t.attempts > 0
	switch {
	case !started && slices.Contains(startedStates, t.state):
		return invalid("attempts", "a task in the state "+string(t.state)+" has been started")
	case started == t.pin.IsZero():
		return invalid("pin", "is set exactly when the task has been started")
	case (t.state == TaskStateActive) != (t.run != ""):
		return invalid("run", "is set exactly while the task is active")
	case t.state == TaskStateActive && t.persona == "":
		return invalid("persona", "an active task has a persona")
	case t.blocker != "" && t.state != TaskStateReady:
		return invalid("blocker", "only a ready task is blocked")
	case (t.state == TaskStateFrozen) != (t.frozen != ""):
		return invalid("frozen", "is set exactly while the task is frozen")
	case !t.delivery.IsZero() != (len(t.checklist.entries) > 0):
		return invalid("checklist", "is set exactly when something was submitted")
	case slices.Contains([]TaskState{TaskStateVerifying, TaskStateVerified, TaskStateDone}, t.state) && t.delivery.IsZero():
		return invalid("subject", "a task being verified has a submission")
	case !t.delivery.IsZero() && !t.delivery.covers(t.pin):
		return invalid("delivery", "names other roots than the task started with")
	case (t.state == TaskStateDone && t.goal == "") != (len(t.landings) > 0):
		return invalid("landings", "are set exactly when a standalone task is done")
	case len(t.landings) > 0 && t.checkLandings(t.landings) != nil:
		return t.checkLandings(t.landings)
	case (t.record != "") != (t.state == TaskStateDone && t.kind == KindResearch):
		return invalid("record", "is set exactly when a research task is done")
	case t.record != "" && checkResearchRecord(t.record) != nil:
		return invalid("record", "must be a record of the research folder")
	case t.stalled != "" && t.state != TaskStateVerifying && t.state != TaskStateVerified:
		return invalid("stalled", "only a task that is being verified or is verified can have a stalled check")
	case t.state != TaskStateDraft && t.state != TaskStateCancelled && t.contract.Complete() != nil:
		return invalid("contract", "a task past draft, unless it was cancelled, has a complete contract")
	}
	return nil
}

func (t Task) checkGoalFields() error {
	switch {
	case t.role != "" && !slices.Contains(roles, t.role):
		return invalid("role", "is not a known role")
	case t.size != "" && !slices.Contains(taskSizes, t.size):
		return invalid("size", "must be S, M, L or XL")
	case t.size == SizeXL && t.goal != "":
		return invalid("size", "must be S, M or L for a task of a goal")
	case t.workType != "" && !slices.Contains(workTypes, t.workType):
		return invalid("work_type", "is not a work type")
	case t.owner != "" && t.goal != "":
		return invalid("owner", "only a single task has an owner")
	case t.workType != "" && t.goal != "":
		return invalid("work_type", "only a single task has a work type")
	case t.priority < 0 || t.priority > maxPriority:
		return invalid("priority", "must be 1 to 4")
	case t.goal == "" && (len(t.deps) > 0 || t.merge != "" || t.kind != ""):
		return invalid("goal_id", "only a goal task has dependencies, a kind or a merge report")
	case t.goal != "" && len(t.ask.Comments) > 0:
		return invalid("owner_comments", "only a single task is sent back with comments")
	case slices.Contains(t.deps, t.id) || slices.Contains(t.deps, "") || hasDuplicates(t.deps):
		return invalid("deps", "must be distinct task ids other than the task itself")
	}
	return nil
}

type GoalSnapshot struct {
	ID           GoalID
	Branch       string
	ProjectID    ProjectID
	Brief        string
	RootBases    []RootCommit
	PullAddress  string
	PullBranch   string
	PullRoot     RootID
	CheckLogs    CheckLogs
	Issue        string
	State        GoalState
	Plan         PlanInput
	Problem      string
	Note         string
	Tasks        []TaskID
	Landings     []RootLanding
	AutoChecked  bool
	AutoReason   string
	AutoCheckAt  time.Time
	HeldUntil    time.Time
	ApprovedBy   Approver
	ApprovalNote string
	Reply        string
	PlanAsked    bool
	Amendment    AmendmentInput
	Schedule     ScheduleID
}

func (g Goal) Snapshot() GoalSnapshot {
	return GoalSnapshot{
		ID: g.id, Branch: g.branch.String(), ProjectID: g.project, Brief: g.brief.String(), RootBases: slices.Clone(g.rootBases), PullAddress: g.pull.address, PullBranch: g.pull.branch.String(), PullRoot: g.pull.root, CheckLogs: g.checkLogs, Issue: g.issue.Address(), State: g.state, Plan: g.plan.Input(),
		Problem: g.problem, Note: g.note, Tasks: slices.Clone(g.tasks), Landings: slices.Clone(g.landings),
		AutoChecked: g.check.checked, AutoReason: g.check.reason, AutoCheckAt: g.checkedAt, HeldUntil: g.heldUntil, ApprovedBy: g.approvedBy, ApprovalNote: g.approval,
		Reply: g.reply, PlanAsked: g.planAsked, Amendment: g.pending.Input(), Schedule: g.schedule,
	}
}

func RestoreGoal(s GoalSnapshot) (Goal, error) {
	if !slices.Contains(goalStates, s.State) {
		return Goal{}, invalid("state", "is not a goal state")
	}
	brief, err := ParseBrief(s.Brief)
	if err != nil {
		return Goal{}, err
	}
	branch := s.ID.Branch()
	if s.Branch != "" {
		if branch, err = ParseBranch(s.Branch); err != nil {
			return Goal{}, err
		}
	}
	pull, err := restorePullTarget(s)
	if err != nil {
		return Goal{}, err
	}
	var issue IssueRef
	if s.Issue != "" {
		if issue, err = ParseIssueAddress(s.Issue); err != nil {
			return Goal{}, err
		}
	}
	g := Goal{
		issue: issue,
		id:    s.ID, pull: pull, checkLogs: s.CheckLogs, branch: branch, project: s.ProjectID, brief: brief, rootBases: slices.Clone(s.RootBases), state: s.State,
		problem: s.Problem, note: s.Note, tasks: slices.Clone(s.Tasks), landings: slices.Clone(s.Landings),
		check: AutoApprovalVerdict{checked: s.AutoChecked, reason: s.AutoReason}, checkedAt: s.AutoCheckAt, heldUntil: s.HeldUntil, approvedBy: s.ApprovedBy, approval: s.ApprovalNote,
		reply: s.Reply, planAsked: s.PlanAsked, schedule: s.Schedule,
	}
	if s.Plan.Rationale != "" || len(s.Plan.Items) > 0 {
		if g.plan, err = restorePlan(s.Plan); err != nil {
			return Goal{}, err
		}
	}
	if s.Amendment.Reason != "" {
		if g.pending, err = restoreAmendment(g.plan, s.Amendment); err != nil {
			return Goal{}, err
		}
	}
	return g, g.checkInvariants()
}

func restorePullTarget(s GoalSnapshot) (PullTarget, error) {
	if s.PullAddress == "" && s.PullBranch == "" && s.PullRoot == "" {
		return PullTarget{}, nil
	}
	return ParsePullTarget(s.PullAddress, s.PullBranch, s.PullRoot)
}

func (g Goal) tasksFitTheState() bool {
	switch g.state {
	case GoalStatePlanning, GoalStateProposed:
		return len(g.tasks) == 0
	case GoalStateCancelled:
		return len(g.tasks) == 0 || len(g.tasks) == len(g.plan.items)
	}
	return len(g.tasks) == len(g.plan.items)
}

func (g Goal) checkInvariants() error {
	hasPlan := len(g.plan.items) > 0
	switch {
	case g.id == "" || g.project == "":
		return invalid("goal_id", "a goal has an id and a project")
	case slices.ContainsFunc(g.rootBases, func(b RootCommit) bool { return b.Commit == GitHash{} }):
		return invalid("root_bases", "a goal has a base commit for each of its repository roots")
	case !hasPlan && g.state != GoalStatePlanning && g.state != GoalStateCancelled:
		return invalid("plan", "a goal in the state "+string(g.state)+" has a plan")
	case g.note != "" && !hasPlan:
		return invalid("note", "a plan was sent back, so there is a plan")
	case !storedTextIsClean(g.problem, maxProblemRunes) || !storedTextIsClean(g.note, maxNoteRunes):
		return invalid("problem", "the problem and the note must be trimmed text of at most 1000 characters")
	case (g.problem != "" || g.note != "") && g.state != GoalStatePlanning && g.state != GoalStateCancelled:
		return invalid("problem", "only a goal that is planning has a problem or a note")
	case !storedTextIsClean(g.reply, MaxReplyRunes):
		return invalid("reply", "the host's answer must be trimmed text of at most 20000 characters")
	case g.planAsked && g.reply == "":
		return invalid("reply", "the owner asks for a plan only after the host answered")
	case g.Answered() && (hasPlan || g.state != GoalStatePlanning && g.state != GoalStateCancelled):
		return invalid("reply", "an answered goal waits for the owner with no plan")
	case !g.tasksFitTheState():
		return invalid("tasks", "a goal in the state "+string(g.state)+" does not have these tasks")
	case slices.Contains(g.tasks, "") || hasDuplicates(g.tasks):
		return invalid("tasks", "must be distinct task ids")
	case len(g.landings) > 0 && g.state != GoalStateShipped:
		return invalid("landings", "are set only when the goal is shipped")
	case !g.pull.IsZero() && !slices.ContainsFunc(g.rootBases, func(b RootCommit) bool { return b.Root == g.pull.root }):
		return invalid("pull_request", "belongs to a root the goal has no base commit for")
	case len(g.landings) > 0 && checkLandings(g.landings, g.LandingBranch, "goal") != nil:
		return checkLandings(g.landings, g.LandingBranch, "goal")
	}
	return g.checkAutoApproval()
}

func (g Goal) checkAutoApproval() error {
	switch {
	case g.check.reason != "" && !g.check.checked:
		return invalid("auto_reason", "only a checked plan has a reason it was not approved automatically")
	case !g.checkedAt.IsZero() && !g.check.checked:
		return invalid("auto_checked_at", "only a checked plan has the time it was checked")
	case g.check.checked && len(g.plan.items) == 0:
		return invalid("auto_reason", "only a goal with a plan was checked for auto-approval")
	case !g.pending.Empty() && !g.Amendable():
		return invalid("amendment", "only a running goal has an amendment waiting to be decided")
	case g.Held() && (g.state != GoalStateProposed && g.pending.Empty() || !g.check.Qualifies()):
		return invalid("held_until", "only a proposed plan or an amendment that qualified is held")
	case g.approvedBy != "" && g.approvedBy != ApprovedByOwner && g.approvedBy != ApprovedByEngine:
		return invalid("approved_by", "must be owner or engine")
	case g.approvedBy != "" && len(g.tasks) == 0:
		return invalid("approved_by", "only an approved goal names who approved it")
	case (g.approval != "") != (g.approvedBy == ApprovedByEngine):
		return invalid("approval_note", "is set exactly when the engine approved the plan")
	}
	return nil
}

func storedTextIsClean(s string, most int) bool {
	if s == "" {
		return true
	}
	text, err := boundedText("text", s, most)
	return err == nil && text == s
}
