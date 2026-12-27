package domain

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxTitleRunes     = 120
	maxObjectiveRunes = 50000
	maxLineRunes      = 2000
	maxCriteria       = 50
	maxConstraints    = 50
	maxScopePaths     = 200
	maxBlockRunes     = 4000
	maxURLLength      = 500
)

type TaskID string

func ParseTaskID(s string) (TaskID, error) {
	id, err := parseUUID("task_id", s)
	return TaskID(id), err
}

func (id TaskID) String() string { return string(id) }

func (id TaskID) Branch() Branch { return Branch{name: branchPrefix + string(id)} }

type Title struct{ text string }

func ParseTitle(s string) (Title, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return Title{}, invalid("title", "is empty")
	case utf8.RuneCountInString(s) > maxTitleRunes:
		return Title{}, invalid("title", "is too long")
	case strings.ContainsFunc(s, unicode.IsControl):
		return Title{}, invalid("title", "contains control characters")
	}
	return Title{text: s}, nil
}

func (t Title) String() string { return t.text }

type Criterion struct {
	ID   string
	Text string
}

type ContractInput struct {
	Title       string
	Objective   string
	Criteria    []string
	Constraints []string
	Scope       []string
}

type Contract struct {
	title       Title
	objective   string
	criteria    []Criterion
	constraints []string
	scope       []PathPattern
}

func ParseContract(in ContractInput) (Contract, error) {
	title, err := ParseTitle(in.Title)
	if err != nil {
		return Contract{}, err
	}
	objective := strings.TrimSpace(in.Objective)
	if utf8.RuneCountInString(objective) > maxObjectiveRunes || strings.ContainsRune(objective, 0) {
		return Contract{}, invalid("objective", "is too long or contains a NUL character")
	}
	criteria, err := parseLines("criteria", in.Criteria, maxCriteria)
	if err != nil {
		return Contract{}, err
	}
	constraints, err := parseLines("constraints", in.Constraints, maxConstraints)
	if err != nil {
		return Contract{}, err
	}
	if len(in.Scope) > maxScopePaths {
		return Contract{}, invalid("scope", "has too many paths")
	}
	c := Contract{title: title, objective: objective, constraints: constraints}
	for i, text := range criteria {
		c.criteria = append(c.criteria, Criterion{ID: criterionID(i), Text: text})
	}
	for _, raw := range in.Scope {
		pattern, err := ParsePathPattern(raw)
		if err != nil {
			return Contract{}, err
		}
		c.scope = append(c.scope, pattern)
	}
	return c, nil
}

func criterionID(index int) string { return "a" + strconv.Itoa(index+1) }

func parseLines(field string, lines []string, most int) ([]string, error) {
	if len(lines) > most {
		return nil, invalid(field, "has too many entries")
	}
	parsed := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			return nil, invalid(field, "has an empty entry")
		case utf8.RuneCountInString(line) > maxLineRunes:
			return nil, invalid(field, "has an entry that is too long")
		case strings.ContainsFunc(line, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }):
			return nil, invalid(field, "has an entry with control characters")
		}
		parsed = append(parsed, line)
	}
	return parsed, nil
}

func (c Contract) Title() Title { return c.title }

func (c Contract) Objective() string { return c.objective }

func (c Contract) Criteria() []Criterion { return slices.Clone(c.criteria) }

func (c Contract) Constraints() []string { return slices.Clone(c.constraints) }

func (c Contract) Scope() []PathPattern { return slices.Clone(c.scope) }

func (c Contract) Complete() error {
	if parts := incompleteParts(c.objective, len(c.criteria)); len(parts) > 0 {
		return parts[0]
	}
	return nil
}

func incompleteParts(objective string, criteria int) []*ValidationError {
	var parts []*ValidationError
	if objective == "" {
		parts = append(parts, &ValidationError{Field: "objective", Reason: "is needed before the task can be ready"})
	}
	if criteria == 0 {
		parts = append(parts, &ValidationError{Field: "criteria", Reason: "needs at least one acceptance criterion before the task can be ready"})
	}
	return parts
}

func (c Contract) record() ContractRecord {
	r := ContractRecord{Title: c.title.String(), Objective: c.objective, Constraints: slices.Clone(c.constraints)}
	for _, criterion := range c.criteria {
		r.Criteria = append(r.Criteria, criterion.Text)
	}
	for _, pattern := range c.scope {
		r.Scope = append(r.Scope, pattern.String())
	}
	return r
}

type TaskState string

const (
	TaskStateDraft            TaskState = "draft"
	TaskStateReady            TaskState = "ready"
	TaskStateActive           TaskState = "active"
	TaskStateVerifying        TaskState = "verifying"
	TaskStateChangesRequested TaskState = "changes_requested"
	TaskStateVerified         TaskState = "verified"
	TaskStateDone             TaskState = "done"
	TaskStateFrozen           TaskState = "frozen"
	TaskStateDeferred         TaskState = "deferred"
	TaskStateCancelled        TaskState = "cancelled"
)

var taskStates = []TaskState{TaskStateDraft, TaskStateReady, TaskStateActive, TaskStateVerifying, TaskStateChangesRequested, TaskStateVerified, TaskStateDone, TaskStateFrozen, TaskStateDeferred, TaskStateCancelled}

func (s TaskState) Terminal() bool { return s == TaskStateDone || s == TaskStateCancelled }

type ReleaseReason string

const (
	ReleaseRunStopped ReleaseReason = "run_stopped"
	ReleaseRunFailed  ReleaseReason = "run_failed"

	ReleaseRunNotStarted ReleaseReason = "run_not_started"
)

type Landing struct {
	branch      Branch
	pushed      bool
	pullRequest string
	compare     string
}

func ParseLanding(branch Branch, pushed bool, pullRequest, compare string) (Landing, error) {
	for _, address := range []struct{ field, raw string }{{"pull_request", pullRequest}, {"compare", compare}} {
		if address.raw == "" {
			continue
		}
		parsed, err := url.Parse(address.raw)
		if err != nil || len(address.raw) > maxURLLength || parsed.Scheme != "https" || parsed.Host == "" {
			return Landing{}, invalid(address.field, "is not an https address")
		}
	}
	return Landing{branch: branch, pushed: pushed || pullRequest != "", pullRequest: pullRequest, compare: compare}, nil
}

func LocalLanding(branch Branch) Landing { return Landing{branch: branch} }

func (l Landing) Branch() Branch { return l.branch }

func (l Landing) Pushed() bool { return l.pushed }

func (l Landing) PullRequest() string { return l.pullRequest }

func (l Landing) Compare() string { return l.compare }

type RootLanding struct {
	Root    RootID
	Landing Landing
}

func checkLandings(landings []RootLanding, branchOf func(RootID) Branch, of string) error {
	if len(landings) == 0 {
		return invalid("landings", "needs the landing of at least one root")
	}
	seen := map[RootID]bool{}
	for _, l := range landings {
		switch {
		case l.Root == "":
			return invalid("landings", "names a landing without its root")
		case seen[l.Root]:
			return invalid("landings", "names the root "+string(l.Root)+" twice")
		case l.Landing.branch != branchOf(l.Root):
			return invalid("branch", "is not the branch of this "+of)
		}
		seen[l.Root] = true
	}
	return nil
}

func LandingIn(landings []RootLanding, root RootID) Landing {
	i := slices.IndexFunc(landings, func(l RootLanding) bool { return l.Root == root })
	if i < 0 {
		return Landing{}
	}
	return landings[i].Landing
}

type Task struct {
	id        TaskID
	project   ProjectID
	contract  Contract
	state     TaskState
	persona   PersonaID
	run       RunID
	attempts  int
	pin       Pin
	blocker   string
	delivery  Delivery
	checklist Checklist
	frozen    string
	landings  []RootLanding
	goal      GoalID
	deps      []TaskID
	role      Role
	kind      TaskKind
	size      Size
	workType  WorkType
	owner     PersonaID
	priority  int
	merge     string
	stalled   string
	record    RecordID
	review    ReviewChoice
	ask       OwnerAsk
}

const (
	defaultPriority = 3
	maxPriority     = 4
)

func CreateTask(id TaskID, project ProjectID, contract Contract, at time.Time) (Task, []Event) {
	return CreateLabelledTask(id, project, contract, TaskLabels{}, at)
}

func CreateLabelledTask(id TaskID, project ProjectID, contract Contract, labels TaskLabels, at time.Time) (Task, []Event) {
	t := Task{id: id, project: project, contract: contract, state: TaskStateDraft, workType: labels.workType, owner: labels.owner, size: labels.size, review: labels.review}
	return t, []Event{TaskCreated{TaskID: id, ProjectID: project, Contract: contract.record(), WorkType: labels.workType, Owner: labels.owner, Size: labels.size, Review: labels.review.Record(), At: at}}
}

func CreateGoalTask(id TaskID, project ProjectID, goal GoalID, deps []TaskID, role Role, kind TaskKind, size Size, priority int, contract Contract, at time.Time) (Task, []Event, error) {
	return createGoalTask(id, project, goal, deps, role, kind, size, priority, ReviewChoice{}, contract, at)
}

func CreatePlannedTask(id TaskID, project ProjectID, goal GoalID, deps []TaskID, item PlanItem, review ReviewChoice, at time.Time) (Task, []Event, error) {
	return createGoalTask(id, project, goal, deps, item.role, item.Kind(), item.size, 0, review, item.contract, at)
}

func createGoalTask(id TaskID, project ProjectID, goal GoalID, deps []TaskID, role Role, kind TaskKind, size Size, priority int, review ReviewChoice, contract Contract, at time.Time) (Task, []Event, error) {
	role = cmp.Or(role, RoleBuilder)
	parsed, kindErr := ParseTaskKind(kind.String())
	kind = parsed.unlessCode()
	priority = cmp.Or(priority, defaultPriority)
	switch {
	case goal == "":
		return Task{}, nil, invalid("goal_id", "is empty")
	case !slices.Contains(roles, role):
		return Task{}, nil, invalid("role", "is not a known role")
	case kindErr != nil:
		return Task{}, nil, kindErr
	case !slices.Contains(parsed.Roles(), role):
		return Task{}, nil, invalid("role", parsed.roleRule()+", got "+role.String())
	case !slices.Contains([]Size{SizeS, SizeM, SizeL}, size):
		return Task{}, nil, invalid("size", "must be S, M or L")
	case priority < 1 || priority > maxPriority:
		return Task{}, nil, invalid("priority", "must be 1 to 4")
	case slices.Contains(deps, ""), slices.Contains(deps, id), hasDuplicates(deps):
		return Task{}, nil, invalid("deps", "must be distinct task ids other than the task itself")
	}
	if err := contract.Complete(); err != nil {
		return Task{}, nil, err
	}
	t := Task{id: id, project: project, contract: contract, state: TaskStateReady, goal: goal, deps: slices.Clone(deps), role: role, kind: kind, size: size, priority: priority, review: review}
	return t, []Event{GoalTaskCreated{
		TaskID: id, ProjectID: project, GoalID: goal, Deps: slices.Clone(deps), Role: role, Kind: kind, Size: size, Priority: priority, Contract: contract.record(), Review: review.Record(), At: at,
	}}, nil
}

func (t Task) ID() TaskID { return t.id }

func (t Task) ProjectID() ProjectID { return t.project }

func (t Task) Contract() Contract { return t.contract }

func (t Task) State() TaskState { return t.state }

func (t Task) Persona() PersonaID { return t.persona }

func (t Task) Run() RunID { return t.run }

func (t Task) Attempts() int { return t.attempts }

func (t Task) Pin() Pin { return t.pin }

func (t Task) Blocker() string { return t.blocker }

func (t Task) Blocked() bool { return t.state == TaskStateReady && t.blocker != "" }

func (t Task) Submitted() Subject { return t.delivery.Subject() }

func (t Task) Delivery() Delivery { return t.delivery }

func (t Task) Checklist() Checklist { return t.checklist }

func (t Task) FrozenBecause() string { return t.frozen }

func (t Task) Landings() []RootLanding { return slices.Clone(t.landings) }

func (t Task) Branch() Branch { return t.id.Branch() }

func (t Task) GoalID() GoalID { return t.goal }

func (t Task) InGoal() bool { return t.goal != "" }

func (t Task) Deps() []TaskID { return slices.Clone(t.deps) }

func (t Task) Role() Role { return cmp.Or(t.role, RoleBuilder) }

func (t Task) Kind() TaskKind { return cmp.Or(t.kind, KindCode) }

func (t Task) RoleFitsKind() bool { return slices.Contains(t.Kind().Roles(), t.Role()) }

func (t Task) Record() RecordID { return t.record }

func (t Task) Size() Size { return t.size }

func (t Task) WorkType() WorkType { return t.workType }

func (t Task) Owner() PersonaID { return t.owner }

func (t Task) Priority() int { return cmp.Or(t.priority, defaultPriority) }

func (t Task) MergeReport() string { return t.merge }

func (t Task) Stalled() string { return t.stalled }

func (t Task) require(action string, allowed ...TaskState) error {
	if slices.Contains(allowed, t.state) {
		return nil
	}
	return conflict("a " + string(t.state) + " task cannot " + action)
}

func (t Task) requireRun(run RunID) error {
	if t.state != TaskStateActive || t.run != run {
		return conflict("the run " + run.String() + " is not the active run of this task")
	}
	return nil
}

func (t Task) Edit(contract Contract, role Role, at time.Time) (Task, []Event, error) {
	if err := t.require("be edited", TaskStateDraft, TaskStateReady); err != nil {
		return t, nil, err
	}
	if t.state == TaskStateReady {
		if err := contract.Complete(); err != nil {
			return t, nil, err
		}
	}
	moved, err := t.moveTo(role)
	if err != nil {
		return t, nil, err
	}
	t.contract = contract
	edited := TaskEdited{TaskID: t.id, Contract: contract.record(), At: at}
	if moved {
		t.role = role
		edited.Role = role
	}
	return t, []Event{edited}, nil
}

func (t Task) moveTo(role Role) (bool, error) {
	if role == "" || role == t.Role() {
		return false, nil
	}
	if t.attempts > 0 || t.persona != "" || t.run != "" {
		return false, conflict("a task that has started stays with its role")
	}
	if !slices.Contains(t.Kind().Roles(), role) {
		return false, invalid("role", t.Kind().roleRule())
	}
	return true, nil
}

func (t Task) MakeReady(at time.Time) (Task, []Event, error) {
	if err := t.require("be made ready", TaskStateDraft); err != nil {
		return t, nil, err
	}
	if err := t.contract.Complete(); err != nil {
		return t, nil, err
	}
	t.state = TaskStateReady
	return t, []Event{TaskMadeReady{TaskID: t.id, At: at}}, nil
}

func (t Task) Start(persona PersonaID, run RunID, pin Pin, at time.Time) (Task, []Event, error) {
	if err := t.require("start", TaskStateReady, TaskStateChangesRequested); err != nil {
		return t, nil, err
	}
	if len(pin.bases) == 0 {
		return t, nil, invalid("bases", "a task starts from the base commit of at least one root")
	}
	if !t.pin.IsZero() && !t.pin.Equal(pin) && (t.goal == "" || !t.pin.sameRoots(pin)) {
		return t, nil, conflict("the base commits of a task do not move")
	}
	t.state, t.persona, t.run, t.pin, t.blocker = TaskStateActive, persona, run, pin, ""
	t.attempts++
	return t, []Event{TaskStarted{TaskID: t.id, RunID: run, PersonaID: persona, Attempt: t.attempts, Bases: pin.Bases(), At: at}}, nil
}

func (t Task) MeetGoal(pin Pin) (Task, error) {
	if t.goal == "" || !t.pin.sameRoots(pin) {
		return t, conflict("only a task of a goal meets the goal's newest commits, on the roots it started with")
	}
	t.pin = pin
	return t, nil
}

func (t Task) Submit(run RunID, subject Subject, entries []ChecklistEntry, at time.Time) (Task, []Event, error) {
	if err := t.requireRun(run); err != nil {
		return t, nil, err
	}
	if len(t.pin.bases) != 1 {
		return t, nil, conflict("a task of several roots hands in a delivery of every root")
	}
	return t.SubmitDelivery(run, Delivery{roots: []RootSubject{{Root: t.pin.bases[0].Root, Subject: subject}}}, entries, at)
}

func (t Task) SubmitDelivery(run RunID, delivery Delivery, entries []ChecklistEntry, at time.Time) (Task, []Event, error) {
	if err := t.requireRun(run); err != nil {
		return t, nil, err
	}
	if !delivery.covers(t.pin) {
		return t, nil, invalid("delivery", "must name the roots the task started with, in their order")
	}
	if len(t.ask.Comments) > 0 && delivery.Subject().Commit().String() == t.ask.Commit {
		return t, nil, conflict("nothing new is committed since the change the owner commented on, so commit a change that answers the comments first")
	}
	checklist, err := ParseChecklist(t.contract.criteria, entries)
	if err != nil {
		return t, nil, err
	}
	t.state, t.run, t.delivery, t.checklist, t.merge = TaskStateVerifying, "", delivery, checklist, ""
	subject := delivery.Subject()
	return t, []Event{TaskSubmitted{TaskID: t.id, RunID: run, Commit: subject.Commit().String(), Tree: subject.Tree().String(), Bases: t.pin.Bases(), Delivery: delivery.Roots(), Checklist: checklist.Entries(), At: at}}, nil
}

func (t Task) Block(run RunID, reason string, at time.Time) (Task, []Event, error) {
	if err := t.requireRun(run); err != nil {
		return t, nil, err
	}
	reason, err := boundedText("reason", reason, maxBlockRunes)
	if err != nil {
		return t, nil, err
	}
	t.state, t.run, t.blocker = TaskStateReady, "", reason
	return t, []Event{TaskBlocked{TaskID: t.id, RunID: run, Reason: reason, At: at}}, nil
}

func (t Task) Release(run RunID, reason ReleaseReason, at time.Time) (Task, []Event, error) {
	if err := t.requireRun(run); err != nil {
		return t, nil, err
	}
	t.state, t.run = TaskStateReady, ""
	if reason == ReleaseRunNotStarted && t.attempts > 0 {
		t.attempts--
		if t.attempts == 0 {
			t.pin = Pin{}
		}
	}
	return t, []Event{TaskReleased{TaskID: t.id, RunID: run, Reason: reason, At: at}}, nil
}

func (t Task) Note(run RunID, text string, at time.Time) (Task, []Event, error) {
	if err := t.requireRun(run); err != nil {
		return t, nil, err
	}
	text, err := boundedText("text", text, maxBlockRunes)
	if err != nil {
		return t, nil, err
	}
	return t, []Event{TaskNoted{TaskID: t.id, RunID: run, Text: text, At: at}}, nil
}

func (t Task) Settle(profile GateProfile, receipts []Receipt, at time.Time) (Task, []Event, error) {
	if err := t.require("be settled", TaskStateVerifying); err != nil {
		return t, nil, err
	}
	judgement := profile.Judge(t.delivery, receipts)
	switch judgement.Outcome {
	case JudgementPending:
		return t, nil, conflict("the gate " + judgement.Gate.String() + " has not finished")
	case JudgementFailed:
		t.state, t.stalled = TaskStateChangesRequested, ""
		return t, []Event{TaskChangesRequested{TaskID: t.id, Gate: judgement.Gate.String(), Commit: t.delivery.Subject().Commit().String(), At: at}}, nil
	}
	t.state, t.stalled, t.ask = TaskStateVerified, "", OwnerAsk{}
	verified := TaskVerified{TaskID: t.id, Commit: t.delivery.Subject().Commit().String(), Review: t.review.Level(), At: at}
	if t.goal != "" || !t.delivery.InFolders() {
		return t, []Event{verified}, nil
	}
	t.state = TaskStateDone
	return t, []Event{verified, TaskLanded{TaskID: t.id, At: at}}, nil
}

func (t Task) ReviewWaiting(role Role, at time.Time) (Task, []Event, error) {
	if err := t.require("wait for a reviewer", TaskStateVerifying); err != nil {
		return t, nil, err
	}
	return t, []Event{TaskReviewWaiting{TaskID: t.id, Commit: t.delivery.Subject().Commit().String(), Role: role, At: at}}, nil
}

func (t Task) CheckStalled(gate GateID, reason string, at time.Time) (Task, []Event, error) {
	if err := t.require("have a stalled check", TaskStateVerifying, TaskStateVerified); err != nil {
		return t, nil, err
	}
	if t.state == TaskStateVerified && t.goal == "" {
		return t, nil, conflict("a standalone task that is verified waits for your approval, it has no check to stall")
	}
	reason, err := boundedText("reason", reason, maxBlockRunes)
	if err != nil {
		return t, nil, err
	}
	t.stalled = gate.String()
	return t, []Event{TaskCheckStalled{TaskID: t.id, Gate: gate.String(), Commit: t.delivery.Subject().Commit().String(), Reason: reason, At: at}}, nil
}

func (t Task) Land(landings []RootLanding, at time.Time) (Task, []Event, error) {
	if err := t.require("land", TaskStateVerified); err != nil {
		return t, nil, err
	}
	if t.goal != "" {
		return t, nil, conflict("a goal task is merged into its goal, not pushed")
	}
	if err := t.checkLandings(landings); err != nil {
		return t, nil, err
	}
	t.state, t.landings = TaskStateDone, slices.Clone(landings)
	return t, []Event{TaskLanded{TaskID: t.id, Landings: slices.Clone(landings), At: at}}, nil
}

func (t Task) Deliver(landings []RootLanding, at time.Time) (Task, []Event, error) {
	if err := t.require("be delivered further", TaskStateDone); err != nil {
		return t, nil, err
	}
	if len(t.landings) == 0 {
		return t, nil, conflict("this task was not pushed, so there is nothing to deliver further")
	}
	if err := t.checkLandings(landings); err != nil {
		return t, nil, err
	}
	t.landings = slices.Clone(landings)
	return t, []Event{TaskDelivered{TaskScope: TaskScope{TaskID: t.id}, Landings: slices.Clone(landings), At: at}}, nil
}

func (t Task) checkLandings(landings []RootLanding) error {
	if err := checkLandings(landings, func(RootID) Branch { return t.Branch() }, "task"); err != nil {
		return err
	}
	for _, l := range landings {
		if t.delivery.Of(l.Root) == (Subject{}) {
			return invalid("landings", "names the root "+string(l.Root)+", which this task did not change")
		}
	}
	return nil
}

func (t Task) Merged(at time.Time) (Task, []Event, error) {
	if err := t.require("be merged", TaskStateVerified); err != nil {
		return t, nil, err
	}
	if t.goal == "" {
		return t, nil, conflict("a standalone task is delivered by a push, not merged into a goal")
	}
	if !t.Kind().InRepository() {
		return t, nil, conflict("a " + t.Kind().String() + " task is published to Records, not merged into a goal")
	}
	t.state, t.stalled = TaskStateDone, ""
	return t, []Event{TaskMerged{TaskID: t.id, GoalID: t.goal, Commit: t.delivery.Subject().Commit().String(), At: at}}, nil
}

func checkResearchRecord(record RecordID) error {
	if _, err := ParseRecordID(record.String()); err != nil || record.Type() != RecordResearch {
		return invalid("record", "must be a record of the research folder")
	}
	return nil
}

func (t Task) Publish(record RecordID, at time.Time) (Task, []Event, error) {
	if err := t.require("be published", TaskStateVerified); err != nil {
		return t, nil, err
	}
	if t.goal == "" || t.Kind() != KindResearch {
		return t, nil, conflict("only a research task of a goal is published to Records")
	}
	if err := checkResearchRecord(record); err != nil {
		return t, nil, err
	}
	t.state, t.stalled, t.record = TaskStateDone, "", record
	return t, []Event{TaskPublished{TaskScope: TaskScope{TaskID: t.id}, GoalID: t.goal, Record: record.String(), Commit: t.delivery.Subject().Commit().String(), At: at}}, nil
}

func (t Task) MergeFailed(report string, newBase GitHash, at time.Time) (Task, []Event, error) {
	return t.MergeFailedOn("", report, nil, newBase, at)
}

func (t Task) MergeFailedOn(root RootID, report string, conflicts []string, newBase GitHash, at time.Time) (Task, []Event, error) {
	if err := t.require("fail to merge", TaskStateVerified); err != nil {
		return t, nil, err
	}
	if t.goal == "" {
		return t, nil, conflict("a standalone task is delivered by a push, not merged into a goal")
	}
	if !t.Kind().InRepository() {
		return t, nil, conflict("a " + t.Kind().String() + " task is published to Records, it has nothing to merge")
	}
	report, err := boundedText("report", report, maxObjectiveRunes)
	if err != nil {
		return t, nil, err
	}
	if newBase == (GitHash{}) {
		return t, nil, invalid("base", "is empty")
	}
	if t.pin.baseIndex(root) < 0 {
		return t, nil, invalid("root", fmt.Sprintf("%s is not a root this task started on", root))
	}
	if err := checkConflictPaths(conflicts); err != nil {
		return t, nil, err
	}
	t.state, t.merge, t.pin, t.stalled = TaskStateChangesRequested, report, t.pin.WithBase(root, newBase), ""
	root = t.pin.bases[t.pin.baseIndex(root)].Root
	return t, []Event{TaskMergeFailed{TaskID: t.id, Root: root, Report: report, Conflicts: slices.Clone(conflicts), Base: newBase.String(), At: at}}, nil
}

func (t Task) Freeze(reason string, at time.Time) (Task, []Event, error) {
	if err := t.require("be frozen", TaskStateActive, TaskStateVerifying); err != nil {
		return t, nil, err
	}
	reason, err := boundedText("reason", reason, maxBlockRunes)
	if err != nil {
		return t, nil, err
	}
	t.state, t.run, t.frozen, t.stalled = TaskStateFrozen, "", reason, ""
	return t, []Event{TaskFrozen{TaskID: t.id, Reason: reason, At: at}}, nil
}

func (t Task) Unfreeze(at time.Time) (Task, []Event, error) {
	if err := t.require("be unfrozen", TaskStateFrozen); err != nil {
		return t, nil, err
	}
	t.state, t.frozen = TaskStateReady, ""
	return t, []Event{TaskUnfrozen{TaskID: t.id, At: at}}, nil
}

func (t Task) Defer(at time.Time) (Task, []Event, error) {
	if err := t.require("be deferred", TaskStateReady); err != nil {
		return t, nil, err
	}
	t.state, t.blocker = TaskStateDeferred, ""
	return t, []Event{TaskDeferred{TaskID: t.id, At: at}}, nil
}

func (t Task) Undefer(at time.Time) (Task, []Event, error) {
	if err := t.require("be taken out of deferral", TaskStateDeferred); err != nil {
		return t, nil, err
	}
	t.state = TaskStateReady
	return t, []Event{TaskUndeferred{TaskID: t.id, At: at}}, nil
}

func (t Task) Cancel(at time.Time) (Task, []Event, error) {
	if err := t.require("be cancelled", TaskStateDraft, TaskStateReady, TaskStateVerifying, TaskStateChangesRequested, TaskStateVerified, TaskStateFrozen, TaskStateDeferred); err != nil {
		return t, nil, err
	}
	t.state, t.run, t.blocker, t.frozen, t.stalled = TaskStateCancelled, "", "", "", ""
	return t, []Event{TaskCancelled{TaskID: t.id, At: at}}, nil
}

func checkConflictPaths(paths []string) error {
	if len(paths) > maxScopePaths {
		return invalid("conflicts", "has more than 50 paths")
	}
	for _, path := range paths {
		if path == "" || utf8.RuneCountInString(path) > maxLineRunes || strings.ContainsRune(path, 0) {
			return invalid("conflicts", "each path is 1 to 2000 characters")
		}
	}
	return nil
}
