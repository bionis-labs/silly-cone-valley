package domain

import (
	"cmp"
	"slices"
	"strconv"
	"time"
)

const (
	maxBriefRunes   = 50000
	maxProblemRunes = 1000
	maxNoteRunes    = 10000
	MaxReplyRunes   = 20000
	goalBranchLabel = "goal-"
)

type GoalID string

func ParseGoalID(s string) (GoalID, error) {
	id, err := parseUUID("goal_id", s)
	return GoalID(id), err
}

func (id GoalID) String() string { return string(id) }

func (id GoalID) Branch() Branch { return Branch{name: branchPrefix + goalBranchLabel + string(id)} }

type Brief struct{ text string }

func ParseBrief(s string) (Brief, error) {
	text, err := boundedText("brief", s, maxBriefRunes)
	return Brief{text: text}, err
}

func (b Brief) String() string { return b.text }

type GoalState string

const (
	GoalStatePlanning    GoalState = "planning"
	GoalStateProposed    GoalState = "proposed"
	GoalStateRunning     GoalState = "running"
	GoalStateReadyToShip GoalState = "ready_to_ship"
	GoalStateShipped     GoalState = "shipped"
	GoalStateCancelled   GoalState = "cancelled"
)

var goalStates = []GoalState{GoalStatePlanning, GoalStateProposed, GoalStateRunning, GoalStateReadyToShip, GoalStateShipped, GoalStateCancelled}

func (s GoalState) Terminal() bool { return s == GoalStateShipped || s == GoalStateCancelled }

type Approver string

const (
	ApprovedByOwner  Approver = "owner"
	ApprovedByEngine Approver = "engine"
)

type Goal struct {
	id         GoalID
	branch     Branch
	project    ProjectID
	brief      Brief
	rootBases  []RootCommit
	pull       PullTarget
	checkLogs  CheckLogs
	issue      IssueRef
	state      GoalState
	plan       Plan
	problem    string
	note       string
	tasks      []TaskID
	landings   []RootLanding
	check      AutoApprovalVerdict
	checkedAt  time.Time
	heldUntil  time.Time
	approvedBy Approver
	approval   string
	reply      string
	planAsked  bool
	pending    Amendment
	schedule   ScheduleID
}

func SubmitGoal(id GoalID, project ProjectID, brief Brief, rootBases []RootCommit, at time.Time) (Goal, []Event) {
	return SubmitGoalAvoiding(id, project, brief, rootBases, at, nil)
}

func SubmitGoalAvoiding(id GoalID, project ProjectID, brief Brief, rootBases []RootCommit, at time.Time, taken []Branch) (Goal, []Event) {
	return submitGoal(id, project, brief, rootBases, at, goalBranchOf(id, brief.String(), taken), IssueRef{})
}

func SubmitGoalFromIssue(id GoalID, project ProjectID, brief Brief, rootBases []RootCommit, issue IssueRef, at time.Time, taken []Branch) (Goal, []Event) {
	return submitGoal(id, project, brief, rootBases, at, goalBranchOf(id, "issue "+strconv.Itoa(issue.Number), taken), issue)
}

func submitGoal(id GoalID, project ProjectID, brief Brief, rootBases []RootCommit, at time.Time, branch Branch, issue IssueRef) (Goal, []Event) {
	g := Goal{id: id, branch: branch, project: project, brief: brief, issue: issue, rootBases: slices.Clone(rootBases), state: GoalStatePlanning}
	return g, []Event{GoalSubmitted{GoalID: id, ProjectID: project, Brief: brief.String(), RootBases: slices.Clone(rootBases), Issue: issue, At: at}}
}

func SubmitScheduledGoal(id GoalID, project ProjectID, brief Brief, rootBases []RootCommit, schedule ScheduleID, at time.Time, taken []Branch) (Goal, []Event) {
	g, events := SubmitGoalAvoiding(id, project, brief, rootBases, at, taken)
	g.schedule = schedule
	submitted := events[0].(GoalSubmitted)
	submitted.ScheduleID = schedule
	return g, []Event{submitted}
}

func SubmitGoalOnPullRequest(id GoalID, project ProjectID, brief Brief, rootBases []RootCommit, target PullTarget, at time.Time, taken []Branch) (Goal, []Event, error) {
	if !slices.ContainsFunc(rootBases, func(b RootCommit) bool { return b.Root == target.root }) {
		return Goal{}, nil, invalid("pull_request", "belongs to a root the goal has no base commit for")
	}
	g, events := SubmitGoalAvoiding(id, project, brief, rootBases, at, taken)
	g.pull = target
	submitted := events[0].(GoalSubmitted)
	submitted.PullTarget = target
	return g, []Event{submitted}, nil
}

func (g Goal) ID() GoalID { return g.id }

func (g Goal) ProjectID() ProjectID { return g.project }

func (g Goal) Brief() Brief { return g.brief }

func (g Goal) Schedule() ScheduleID { return g.schedule }

func (g Goal) RootBase() GitHash { return g.RootBaseOf("") }

func (g Goal) RootBases() []RootCommit { return slices.Clone(g.rootBases) }

func (g Goal) RootBaseOf(root RootID) GitHash { return NewPin(g.rootBases).Base(root) }

func (g Goal) AddRootBase(root RootID, commit GitHash, at time.Time) (Goal, []Event) {
	if g.RootBaseOf(root) != (GitHash{}) {
		return g, nil
	}
	g.rootBases = append(g.RootBases(), RootCommit{Root: root, Commit: commit})
	return g, []Event{GoalRootAdded{GoalScope: GoalScope{g.id}, Root: root, Commit: commit.String(), At: at}}
}

func (g Goal) State() GoalState { return g.state }

func (g Goal) Plan() Plan { return g.plan }

func (g Goal) Problem() string { return g.problem }

func (g Goal) SendBackNote() string { return g.note }

func (g Goal) Answer() string { return g.reply }

func (g Goal) Answered() bool { return g.reply != "" && !g.planAsked }

func (g Goal) PlanAsked() bool { return g.planAsked }

func (g Goal) HostPlans() bool {
	return g.state == GoalStatePlanning && g.problem == "" && !g.Answered()
}

func (g Goal) Repliable() bool { return g.replyRefusal() == nil }

func (g Goal) Tasks() []TaskID { return slices.Clone(g.tasks) }

type PlannedTask struct {
	Key   PlanKey
	ID    TaskID
	Title string
}

func (g Goal) PlannedTasks() []PlannedTask {
	if len(g.tasks) == 0 || len(g.tasks) != len(g.plan.items) {
		return nil
	}
	planned := make([]PlannedTask, len(g.tasks))
	for i, item := range g.plan.items {
		planned[i] = PlannedTask{Key: item.key, ID: g.tasks[i], Title: item.contract.Title().String()}
	}
	return planned
}

func (g Goal) Landings() []RootLanding { return slices.Clone(g.landings) }

func (g Goal) Branch() Branch { return g.branch }

func (g Goal) PullTarget() PullTarget { return g.pull }

func (g Goal) Issue() IssueRef { return g.issue }

func (g Goal) PromptBrief() string { return g.issue.MarkedBrief(g.brief.String()) }

func (g Goal) CheckLogs() CheckLogs { return g.checkLogs }

func (g Goal) WithCheckLogs(logs CheckLogs) Goal {
	g.checkLogs = logs
	return g
}

func (g Goal) PullRequestIn(root RootID) string {
	if g.pull.root == root {
		return g.pull.address
	}
	return ""
}

func (g Goal) LandingBranch(root RootID) Branch {
	if !g.pull.IsZero() && g.pull.root == root {
		return g.pull.branch
	}
	return g.branch
}

func (g Goal) AutoApprovalCheck() AutoApprovalVerdict { return g.check }

func (g Goal) AutoApprovalCheckedAt() time.Time { return g.checkedAt }

func (g Goal) HeldUntil() time.Time { return g.heldUntil }

func (g Goal) Held() bool { return !g.heldUntil.IsZero() }

func (g Goal) PlansAgain() bool { return g.state == GoalStatePlanning && len(g.plan.items) > 0 }

func (g Goal) ApprovedBy() Approver { return g.approvedBy }

func (g Goal) ApprovalNote() string { return g.approval }

func (g Goal) require(action string, allowed ...GoalState) error {
	if slices.Contains(allowed, g.state) {
		return nil
	}
	return conflict("a " + string(g.state) + " goal cannot " + action)
}

func (g Goal) Propose(plan Plan, at time.Time) (Goal, []Event, error) {
	if err := g.require("be given a plan", GoalStatePlanning); err != nil {
		return g, nil, err
	}
	if len(plan.items) == 0 {
		return g, nil, invalid("plan", "has no items")
	}
	if g.Answered() {
		return g, nil, conflict("the host answered this goal, so the owner decides whether it is planned")
	}
	g.state, g.plan, g.problem, g.note, g.check, g.checkedAt = GoalStateProposed, plan, "", "", AutoApprovalVerdict{}, time.Time{}
	return g, []Event{GoalPlanProposed{GoalID: g.id, Plan: plan.Input(), At: at}}, nil
}

func (g Goal) CheckAutoApproval(verdict AutoApprovalVerdict, at time.Time) (Goal, []Event, error) {
	if err := g.require("be checked for auto-approval", GoalStateProposed); err != nil {
		return g, nil, err
	}
	switch {
	case g.check.checked:
		return g, nil, conflict("this plan was already checked for auto-approval")
	case !verdict.checked:
		return g, nil, invalid("verdict", "comes from the auto-approval rule")
	}
	g.check, g.checkedAt = AutoApprovalVerdict{checked: true, reason: verdict.reason}, at.Round(0)
	if !verdict.Qualifies() {
		return g, nil, nil
	}
	g.heldUntil = at.Round(0).Add(verdict.hold)
	return g, []Event{GoalAutoApprovalHeld{GoalID: g.id, Until: g.heldUntil, At: at}}, nil
}

func (g Goal) StopHold(at time.Time) (Goal, []Event, error) {
	if g.pending.Empty() {
		if err := g.require("stop an automatic approval", GoalStateProposed); err != nil {
			return g, nil, err
		}
	}
	if !g.Held() {
		return g, nil, nil
	}
	g.heldUntil = time.Time{}
	return g, []Event{GoalAutoApprovalStopped{GoalID: g.id, At: at}}, nil
}

func (g Goal) PlanFailed(problem string, at time.Time) (Goal, []Event, error) {
	if err := g.require("record a planning failure", GoalStatePlanning); err != nil {
		return g, nil, err
	}
	problem, err := boundedText("problem", problem, maxProblemRunes)
	if err != nil {
		return g, nil, err
	}
	g.problem = problem
	return g, []Event{GoalPlanFailed{GoalID: g.id, Problem: problem, At: at}}, nil
}

func (g Goal) Replan(at time.Time) (Goal, []Event, error) {
	if err := g.require("be planned again", GoalStatePlanning); err != nil {
		return g, nil, err
	}
	g.problem, g.planAsked = "", g.reply != ""
	return g, []Event{GoalReplanning{GoalID: g.id, At: at}}, nil
}

func (g Goal) Reply(answer string, at time.Time) (Goal, []Event, error) {
	if err := g.replyRefusal(); err != nil {
		return g, nil, err
	}
	answer, err := boundedText("answer", answer, MaxReplyRunes)
	if err != nil {
		return g, nil, err
	}
	g.reply = answer
	return g, []Event{GoalReplied{GoalID: g.id, Answer: answer, At: at}}, nil
}

func (g Goal) replyRefusal() error {
	switch {
	case g.state != GoalStatePlanning:
		return conflict("a " + string(g.state) + " goal cannot be answered")
	case g.planAsked:
		return conflict("the owner read your answer and asked for a plan, so propose a plan")
	case g.reply != "":
		return conflict("this goal is already answered")
	case len(g.plan.items) > 0:
		return conflict("this goal already had a plan, so propose a plan again")
	}
	return nil
}

func (g Goal) SendBack(note string, at time.Time) (Goal, []Event, error) {
	if err := g.require("send its plan back", GoalStateProposed); err != nil {
		return g, nil, err
	}
	note, err := boundedText("note", note, maxNoteRunes)
	if err != nil {
		return g, nil, err
	}
	g.state, g.note, g.heldUntil = GoalStatePlanning, note, time.Time{}
	return g, []Event{GoalPlanSentBack{GoalID: g.id, Note: note, At: at}}, nil
}

func (g Goal) Approve(tasks []TaskID, at time.Time) (Goal, []Event, error) {
	return g.approve(tasks, ApprovedByOwner, "", at)
}

func (g Goal) ApproveHeld(tasks []TaskID, host Name, at time.Time) (Goal, []Event, error) {
	if err := g.require("be approved automatically", GoalStateProposed); err != nil {
		return g, nil, err
	}
	switch {
	case !g.Held():
		return g, nil, conflict("this plan is not waiting to be approved automatically")
	case at.Before(g.heldUntil):
		return g, nil, conflict("the hold of this plan has not ended yet")
	case host.String() == "":
		return g, nil, invalid("host", "names the host who proposed the plan")
	}
	return g.approve(tasks, ApprovedByEngine, AutoApprovalNote(g.plan, host), at)
}

func (g Goal) approve(tasks []TaskID, by Approver, note string, at time.Time) (Goal, []Event, error) {
	if err := g.require("be approved", GoalStateProposed); err != nil {
		return g, nil, err
	}
	switch {
	case len(tasks) != len(g.plan.items):
		return g, nil, invalid("tasks", "needs one task id for each of the "+strconv.Itoa(len(g.plan.items))+" plan items")
	case slices.Contains(tasks, ""):
		return g, nil, invalid("tasks", "has an empty task id")
	case hasDuplicates(tasks):
		return g, nil, invalid("tasks", "has a task id twice")
	}
	g.state, g.tasks, g.heldUntil, g.approvedBy, g.approval = GoalStateRunning, slices.Clone(tasks), time.Time{}, by, note
	return g, []Event{GoalApproved{GoalID: g.id, TaskIDs: slices.Clone(tasks), By: by, Note: note, At: at}}, nil
}

func (g Goal) Admits(id TaskID) error { return AdmitsTask(g.state, g.tasks, id) }

func AdmitsTask(state GoalState, members []TaskID, id TaskID) error {
	switch {
	case state != GoalStateRunning:
		return conflict("the goal is not running")
	case !slices.Contains(members, id):
		return conflict("this task is not part of the plan the goal was approved with")
	}
	return nil
}

type GoalTaskOutcome struct {
	State     TaskState
	Kind      TaskKind
	InFolders bool
}

func OutcomeOf(t Task) GoalTaskOutcome {
	return GoalTaskOutcome{State: t.State(), Kind: t.Kind(), InFolders: t.Delivery().InFolders()}
}

func (o GoalTaskOutcome) onBranch() bool {
	return cmp.Or(o.Kind, KindCode).InRepository() && !o.InFolders
}

func (g Goal) Finish(tasks []GoalTaskOutcome, at time.Time) (Goal, []Event, error) {
	if err := g.require("be finished", GoalStateRunning); err != nil {
		return g, nil, err
	}
	if !g.pending.Empty() {
		return g, nil, conflict("an amendment of this goal waits to be decided, so the goal cannot finish yet")
	}
	onBranch, err := g.checkShippable(tasks)
	if err != nil {
		return g, nil, err
	}
	if onBranch == 0 {
		g.state = GoalStateShipped
		return g, []Event{GoalPublished{GoalScope: GoalScope{GoalID: g.id}, At: at}}, nil
	}
	g.state = GoalStateReadyToShip
	return g, []Event{GoalReady{GoalID: g.id, At: at}}, nil
}

func (g Goal) Published() bool { return g.state == GoalStateShipped && len(g.landings) == 0 }

func (g Goal) checkShippable(tasks []GoalTaskOutcome) (onBranch int, err error) {
	done := 0
	for _, task := range tasks {
		if _, err := ParseTaskKind(task.Kind.String()); err != nil {
			return 0, err
		}
		switch task.State {
		case TaskStateDone:
			done++
			if task.onBranch() {
				onBranch++
			}
		case TaskStateCancelled:
		default:
			return 0, conflict("a goal ships when every task is done or cancelled, and a " + string(task.State) + " task is not")
		}
	}
	switch {
	case len(tasks) != len(g.tasks):
		return 0, invalid("tasks", "needs the state of each of the "+strconv.Itoa(len(g.tasks))+" tasks of the goal")
	case done == 0:
		return 0, conflict("a goal ships when at least one task is done")
	}
	return onBranch, nil
}

func (g Goal) Ship(landings []RootLanding, at time.Time) (Goal, []Event, error) {
	if err := g.require("ship", GoalStateReadyToShip); err != nil {
		return g, nil, err
	}
	if err := checkLandings(landings, g.LandingBranch, "goal"); err != nil {
		return g, nil, err
	}
	g.state, g.landings, g.pending, g.heldUntil = GoalStateShipped, slices.Clone(landings), Amendment{}, time.Time{}
	return g, []Event{GoalShipped{GoalID: g.id, Landings: slices.Clone(landings), At: at}}, nil
}

func (g Goal) Deliver(landings []RootLanding, at time.Time) (Goal, []Event, error) {
	if err := g.require("be delivered further", GoalStateShipped); err != nil {
		return g, nil, err
	}
	if err := checkLandings(landings, g.LandingBranch, "goal"); err != nil {
		return g, nil, err
	}
	g.landings = slices.Clone(landings)
	return g, []Event{GoalDelivered{GoalScope: GoalScope{GoalID: g.id}, Landings: slices.Clone(landings), At: at}}, nil
}

func (g Goal) Cancel(at time.Time) (Goal, []Event, error) {
	if err := g.require("be cancelled", GoalStatePlanning, GoalStateProposed, GoalStateRunning, GoalStateReadyToShip); err != nil {
		return g, nil, err
	}
	g.state, g.heldUntil, g.pending = GoalStateCancelled, time.Time{}, Amendment{}
	return g, []Event{GoalCancelled{GoalID: g.id, At: at}}, nil
}
