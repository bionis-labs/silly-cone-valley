package sqlite

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type taskPayload struct {
	TaskID string `json:"task_id"`
}

func (p taskPayload) taskIdentity() string { return p.TaskID }

type contractPayload struct {
	Title       string   `json:"title"`
	Objective   string   `json:"objective"`
	Criteria    []string `json:"criteria"`
	Constraints []string `json:"constraints"`
	Scope       []string `json:"scope"`
}

type checklistEntryPayload struct {
	Criterion string `json:"criterion"`
	Met       bool   `json:"met"`
	Evidence  string `json:"evidence"`
}

type projectAddedPayload struct {
	ProjectID  string `json:"project_id"`
	Name       string `json:"name"`
	Root       string `json:"root"`
	Kind       string `json:"kind"`
	Repository string `json:"repository"`
	BaseBranch string `json:"base_branch"`
}

type projectRootAddedPayload struct {
	ProjectID  string `json:"project_id"`
	Root       string `json:"root"`
	Kind       string `json:"kind"`
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
}

type projectRootChangedPayload struct {
	ProjectID string `json:"project_id"`
	Root      string `json:"root"`
	Branch    string `json:"branch"`
}

type projectRootRemovedPayload struct {
	ProjectID string `json:"project_id"`
	Root      string `json:"root"`
}

type projectAutoApprovalSetPayload struct {
	ProjectID   string   `json:"project_id"`
	On          bool     `json:"on"`
	MaxItems    int      `json:"max_items"`
	MaxSize     string   `json:"max_size"`
	Kinds       []string `json:"kinds"`
	HoldSeconds int      `json:"hold_seconds"`
}

type taskCreatedPayload struct {
	taskPayload
	ProjectID string              `json:"project_id"`
	Contract  contractPayload     `json:"contract"`
	WorkType  string              `json:"work_type,omitempty"`
	Owner     string              `json:"owner,omitempty"`
	Size      string              `json:"size,omitempty"`
	Review    reviewChoicePayload `json:"review,omitzero"`
}

type reviewChoicePayload struct {
	Level    string           `json:"level"`
	By       string           `json:"by,omitempty"`
	Reason   string           `json:"reason,omitempty"`
	Consults []consultPayload `json:"consults,omitempty"`
}

type consultPayload struct {
	Role string `json:"role"`
	Ask  string `json:"ask"`
}

func consultPayloads(records []domain.ConsultRecord) []consultPayload {
	var out []consultPayload
	for _, c := range records {
		out = append(out, consultPayload{Role: string(c.Role), Ask: c.Ask})
	}
	return out
}

func consultRecords(payloads []consultPayload) []domain.ConsultRecord {
	var out []domain.ConsultRecord
	for _, c := range payloads {
		out = append(out, domain.ConsultRecord{Role: domain.Role(c.Role), Ask: c.Ask})
	}
	return out
}

func reviewChoiceOf(r domain.ReviewRecord) reviewChoicePayload {
	return reviewChoicePayload{Level: string(r.Level), By: string(r.By), Reason: r.Reason, Consults: consultPayloads(r.Consults)}
}

func (p reviewChoicePayload) record() domain.ReviewRecord {
	return domain.ReviewRecord{Level: domain.ReviewLevel(p.Level), By: domain.ReviewChooser(p.By), Reason: p.Reason, Consults: consultRecords(p.Consults)}
}

type taskReviewSetPayload struct {
	taskPayload
	From     string           `json:"from"`
	To       string           `json:"to"`
	By       string           `json:"by"`
	Reason   string           `json:"reason,omitempty"`
	Consults []consultPayload `json:"consults,omitempty"`
}

type taskEditedPayload struct {
	taskPayload
	Contract contractPayload `json:"contract"`
	Role     string          `json:"role,omitempty"`
}

type taskStartedPayload struct {
	taskPayload
	RunID     string              `json:"run_id"`
	PersonaID string              `json:"persona_id"`
	Attempt   int                 `json:"attempt"`
	Bases     []rootCommitPayload `json:"bases"`
}

type rootCommitPayload struct {
	Root   string `json:"root"`
	Commit string `json:"commit"`
}

func rootCommitPayloads(bases []domain.RootCommit) []rootCommitPayload {
	out := make([]rootCommitPayload, len(bases))
	for i, b := range bases {
		out[i] = rootCommitPayload{Root: b.Root.String(), Commit: b.Commit.String()}
	}
	return out
}

type rootSubjectPayload struct {
	Root    string   `json:"root"`
	Commit  string   `json:"commit,omitempty"`
	Tree    string   `json:"tree,omitempty"`
	Added   []string `json:"added,omitempty"`
	Changed []string `json:"changed,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Left    int      `json:"left,omitzero"`
}

type rootLandingPayload struct {
	Root        string `json:"root"`
	Branch      string `json:"branch"`
	Pushed      bool   `json:"pushed,omitzero"`
	PullRequest string `json:"pull_request"`
	Compare     string `json:"compare"`
}

func rootLandingPayloads(landings []domain.RootLanding) []rootLandingPayload {
	out := make([]rootLandingPayload, len(landings))
	for i, l := range landings {
		out[i] = rootLandingPayload{Root: l.Root.String(), Branch: l.Landing.Branch().String(), Pushed: l.Landing.Pushed(), PullRequest: l.Landing.PullRequest(), Compare: l.Landing.Compare()}
	}
	return out
}

func rootLandings(payloads []rootLandingPayload) ([]domain.RootLanding, error) {
	if len(payloads) == 0 {
		return nil, nil
	}
	out := make([]domain.RootLanding, len(payloads))
	for i, p := range payloads {
		root, err := domain.ParseRootID(p.Root)
		if err != nil {
			return nil, err
		}
		branch, err := domain.ParseBranch(p.Branch)
		if err != nil {
			return nil, err
		}
		landing, err := domain.ParseLanding(branch, p.Pushed, p.PullRequest, p.Compare)
		if err != nil {
			return nil, err
		}
		out[i] = domain.RootLanding{Root: root, Landing: landing}
	}
	return out, nil
}

func rootSubjectPayloads(roots []domain.RootSubject) []rootSubjectPayload {
	out := make([]rootSubjectPayload, len(roots))
	for i, r := range roots {
		out[i] = rootSubjectPayload{Root: r.Root.String(), Commit: r.Subject.Commit().String(), Tree: r.Subject.Tree().String(), Added: r.Changes.Added, Changed: r.Changes.Changed, Removed: r.Changes.Removed, Left: r.Changes.Left}
	}
	return out
}

func rootSubjects(payloads []rootSubjectPayload) ([]domain.RootSubject, error) {
	out := make([]domain.RootSubject, len(payloads))
	for i, p := range payloads {
		root, err := domain.ParseRootID(p.Root)
		if err != nil {
			return nil, err
		}
		out[i].Root = root
		out[i].Changes = domain.FolderChanges{Added: p.Added, Changed: p.Changed, Removed: p.Removed, Left: p.Left}
		if p.Commit == "" && p.Tree == "" {
			continue
		}
		if out[i].Subject, err = domain.ParseSubject(p.Commit, p.Tree); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func rootIDOf(text string) (domain.RootID, error) {
	if text == "" {
		return "", nil
	}
	return domain.ParseRootID(text)
}

func rootCommits(payloads []rootCommitPayload) ([]domain.RootCommit, error) {
	out := make([]domain.RootCommit, len(payloads))
	for i, p := range payloads {
		root, err := domain.ParseRootID(p.Root)
		if err != nil {
			return nil, err
		}
		commit, err := domain.ParseGitHash(p.Commit)
		if err != nil {
			return nil, err
		}
		out[i] = domain.RootCommit{Root: root, Commit: commit}
	}
	return out, nil
}

type taskSubmittedPayload struct {
	taskPayload
	RunID     string                  `json:"run_id"`
	Commit    string                  `json:"commit"`
	Tree      string                  `json:"tree"`
	Bases     []rootCommitPayload     `json:"bases,omitempty"`
	Delivery  []rootSubjectPayload    `json:"delivery"`
	Checklist []checklistEntryPayload `json:"checklist"`
}

type taskSentBackPayload struct {
	taskPayload
	Commit   string               `json:"commit"`
	Comments []lineCommentPayload `json:"comments"`
}

type taskBlockedPayload struct {
	taskPayload
	RunID  string `json:"run_id"`
	Reason string `json:"reason"`
}

type taskNotedPayload struct {
	taskPayload
	RunID string `json:"run_id"`
	Text  string `json:"text"`
}

type taskPageFetchedPayload struct {
	taskPayload
	RunID     string `json:"run_id"`
	Requested string `json:"requested"`
	Final     string `json:"final"`
	Status    int    `json:"status"`
}

type taskReleasedPayload struct {
	taskPayload
	RunID  string `json:"run_id"`
	Reason string `json:"reason"`
}

type taskChangesRequestedPayload struct {
	taskPayload
	Gate   string `json:"gate"`
	Commit string `json:"commit"`
}

type taskReviewWaitingPayload struct {
	taskPayload
	Commit string `json:"commit"`
	Role   string `json:"role"`
}

type taskCheckStalledPayload struct {
	taskPayload
	Gate   string `json:"gate"`
	Commit string `json:"commit"`
	Reason string `json:"reason"`
}

type taskVerifiedPayload struct {
	taskPayload
	Commit string `json:"commit"`
	Review string `json:"review,omitempty"`
}

type taskLandedPayload struct {
	taskPayload
	Landings []rootLandingPayload `json:"landings"`
}

type taskFrozenPayload struct {
	taskPayload
	Reason string `json:"reason"`
}

type taskBreakerTrippedPayload struct {
	taskPayload
	Breaker  string `json:"breaker"`
	Action   string `json:"action"`
	Count    int    `json:"count"`
	Detail   string `json:"detail"`
	Enforced bool   `json:"enforced"`
}

type receiptRecordedPayload struct {
	taskPayload
	ReceiptID string `json:"receipt_id"`
	Root      string `json:"root,omitempty"`
	Gate      string `json:"gate"`
	Commit    string `json:"commit"`
	Verdict   string `json:"verdict"`
}

type firstRunClosedPayload struct {
	State string `json:"state"`
}

func contractRecordPayload(c domain.ContractRecord) contractPayload {
	return contractPayload{Title: c.Title, Objective: c.Objective, Criteria: c.Criteria, Constraints: c.Constraints, Scope: c.Scope}
}

func (c contractPayload) record() domain.ContractRecord {
	return domain.ContractRecord{Title: c.Title, Objective: c.Objective, Criteria: orNil(c.Criteria), Constraints: orNil(c.Constraints), Scope: orNil(c.Scope)}
}

func orNil[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	return s
}

func checklistPayloads(entries []domain.ChecklistEntry) []checklistEntryPayload {
	out := make([]checklistEntryPayload, len(entries))
	for i, e := range entries {
		out[i] = checklistEntryPayload{e.Criterion, e.Met, e.Evidence}
	}
	return out
}

func checklistEntries(payloads []checklistEntryPayload) []domain.ChecklistEntry {
	entries := make([]domain.ChecklistEntry, len(payloads))
	for i, p := range payloads {
		entries[i] = domain.ChecklistEntry{Criterion: p.Criterion, Met: p.Met, Evidence: p.Evidence}
	}
	return orNil(entries)
}

func encodeWorkEvent(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ProjectAdded:
		return projectAddedPayload{e.ProjectID.String(), e.Name.String(), e.Root.String(), string(e.Kind), e.Repository, e.BaseBranch}, true
	case domain.ProjectRootAdded:
		return projectRootAddedPayload{e.ProjectID.String(), e.Root.String(), string(e.Kind), e.Repository, e.Branch}, true
	case domain.ProjectRootChanged:
		return projectRootChangedPayload{e.ProjectID.String(), e.Root.String(), e.Branch}, true
	case domain.ProjectRootRemoved:
		return projectRootRemovedPayload{e.ProjectID.String(), e.Root.String()}, true
	case domain.ProjectAutoApprovalSet:
		return projectAutoApprovalSetPayload{e.ProjectID.String(), e.Settings.On, e.Settings.MaxItems, e.Settings.MaxSize, e.Settings.Kinds, e.Settings.HoldSeconds}, true
	case domain.FirstRunClosed:
		return firstRunClosedPayload{string(e.State)}, true
	}
	id, ok := domain.TaskOf(e)
	if !ok {
		return nil, false
	}
	task := taskPayload{TaskID: id.String()}
	switch e := e.(type) {
	case domain.TaskCreated:
		return taskCreatedPayload{task, e.ProjectID.String(), contractRecordPayload(e.Contract), string(e.WorkType), e.Owner.String(), string(e.Size), reviewChoiceOf(e.Review)}, true
	case domain.TaskReviewSet:
		return taskReviewSetPayload{task, string(e.From), string(e.To), string(e.By), e.Reason, consultPayloads(e.Consults)}, true
	case domain.TaskEdited:
		return taskEditedPayload{task, contractRecordPayload(e.Contract), string(e.Role)}, true
	case domain.TaskMadeReady, domain.TaskUnfrozen, domain.TaskDeferred, domain.TaskUndeferred, domain.TaskCancelled:
		return task, true
	case domain.TaskStarted:
		return taskStartedPayload{task, e.RunID.String(), e.PersonaID.String(), e.Attempt, rootCommitPayloads(e.Bases)}, true
	case domain.TaskSubmitted:
		return taskSubmittedPayload{task, e.RunID.String(), e.Commit, e.Tree, rootCommitPayloads(e.Bases), rootSubjectPayloads(e.Delivery), checklistPayloads(e.Checklist)}, true
	case domain.TaskSentBack:
		return taskSentBackPayload{task, e.Commit, lineCommentPayloads(e.Comments)}, true
	case domain.TaskBlocked:
		return taskBlockedPayload{task, e.RunID.String(), e.Reason}, true
	case domain.TaskNoted:
		return taskNotedPayload{task, e.RunID.String(), e.Text}, true
	case domain.TaskPageFetched:
		return taskPageFetchedPayload{task, e.RunID.String(), e.Requested, e.Final, e.Status}, true
	case domain.TaskReviewPageFetched:
		return taskPageFetchedPayload{task, e.RunID.String(), e.Requested, e.Final, e.Status}, true
	case domain.TaskReleased:
		return taskReleasedPayload{task, e.RunID.String(), string(e.Reason)}, true
	case domain.TaskChangesRequested:
		return taskChangesRequestedPayload{task, e.Gate, e.Commit}, true
	case domain.TaskReviewWaiting:
		return taskReviewWaitingPayload{task, e.Commit, e.Role.String()}, true
	case domain.TaskCheckStalled:
		return taskCheckStalledPayload{task, e.Gate, e.Commit, e.Reason}, true
	case domain.TaskVerified:
		return taskVerifiedPayload{task, e.Commit, string(e.Review)}, true
	case domain.TaskLanded:
		return taskLandedPayload{task, rootLandingPayloads(e.Landings)}, true
	case domain.TaskDelivered:
		return taskLandedPayload{task, rootLandingPayloads(e.Landings)}, true
	case domain.TaskFrozen:
		return taskFrozenPayload{task, e.Reason}, true
	case domain.TaskBreakerTripped:
		return taskBreakerTrippedPayload{task, string(e.Breaker), string(e.Action), e.Count, e.Detail, e.Enforced}, true
	case domain.ReceiptRecorded:
		return receiptRecordedPayload{task, e.ReceiptID, e.Root.String(), e.Gate, e.Commit, string(e.Verdict)}, true
	}
	return nil, false
}

var workDecoders = map[string]decoder{
	"project.added":             decodeProjectAdded,
	"project.auto_approval_set": decodeProjectAutoApprovalSet,
	"project.root_added":        decodeProjectRootAdded,
	"project.root_changed":      decodeProjectRootChanged,
	"project.root_removed":      decodeProjectRootRemoved,
	"task.created":              decodeTask(taskCreated),
	"task.edited":               decodeTask(taskEdited),
	"task.ready": decodeTask(func(_ taskPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
		return domain.TaskMadeReady{TaskScope: s, At: at}, nil
	}),
	"task.started":             decodeTask(taskStarted),
	"task.submitted":           decodeTask(taskSubmitted),
	"task.sent_back":           decodeTask(taskSentBack),
	"task.blocked":             decodeTask(taskBlocked),
	"task.noted":               decodeTask(taskNoted),
	"task.page_fetched":        decodeTask(taskPageFetched),
	"task.review_page_fetched": decodeTask(taskReviewPageFetched),
	"task.released":            decodeTask(taskReleased),
	"task.changes_requested":   decodeTask(taskChangesRequested),
	"task.check_stalled":       decodeTask(taskCheckStalled),
	"task.review_waiting":      decodeTask(taskReviewWaiting),
	"task.verified":            decodeTask(taskVerified),
	"task.review_set":          decodeTask(taskReviewSet),
	"task.landed":              decodeTask(taskLanded),
	"task.delivered":           decodeTask(taskDelivered),
	"task.frozen":              decodeTask(taskFrozen),
	"task.breaker_tripped":     decodeTask(taskBreakerTripped),
	"task.unfrozen": decodeTask(func(_ taskPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
		return domain.TaskUnfrozen{TaskScope: s, At: at}, nil
	}),
	"task.deferred": decodeTask(func(_ taskPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
		return domain.TaskDeferred{TaskScope: s, At: at}, nil
	}),
	"task.undeferred": decodeTask(func(_ taskPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
		return domain.TaskUndeferred{TaskScope: s, At: at}, nil
	}),
	"task.cancelled": decodeTask(func(_ taskPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
		return domain.TaskCancelled{TaskScope: s, At: at}, nil
	}),
	"receipt.recorded": decodeTask(receiptRecorded),
	"firstrun.closed":  decodeFirstRunClosed,
}

func decodeWorkEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := workDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

type taskScoped interface{ taskIdentity() string }

func decodeTask[P taskScoped](build func(p P, s domain.TaskScope, at time.Time) (domain.Event, error)) decoder {
	return func(payload string, at time.Time) (domain.Event, error) {
		p, err := decodePayload[P](payload)
		if err != nil {
			return nil, err
		}
		id, err := domain.ParseTaskID(p.taskIdentity())
		if err != nil {
			return nil, err
		}
		return build(p, domain.TaskScope{TaskID: id}, at)
	}
}

func decodeProjectAdded(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[projectAddedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, root, err := projectRootIDs(p.ProjectID, p.Root)
	if err != nil {
		return nil, err
	}
	name, err := domain.ParseName(p.Name)
	if err != nil {
		return nil, err
	}
	kind, err := domain.ParseRootKind(p.Kind)
	if err != nil {
		return nil, err
	}
	return domain.ProjectAdded{ProjectID: id, Name: name, Root: root, Kind: kind, Repository: p.Repository, BaseBranch: p.BaseBranch, At: at}, nil
}

func projectRootIDs(project, root string) (domain.ProjectID, domain.RootID, error) {
	id, err := domain.ParseProjectID(project)
	if err != nil {
		return "", "", err
	}
	rootID, err := domain.ParseRootID(root)
	return id, rootID, err
}

func decodeProjectRootAdded(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[projectRootAddedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, root, err := projectRootIDs(p.ProjectID, p.Root)
	if err != nil {
		return nil, err
	}
	kind, err := domain.ParseRootKind(p.Kind)
	if err != nil {
		return nil, err
	}
	return domain.ProjectRootAdded{ProjectID: id, Root: root, Kind: kind, Repository: p.Repository, Branch: p.Branch, At: at}, nil
}

func decodeProjectRootChanged(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[projectRootChangedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, root, err := projectRootIDs(p.ProjectID, p.Root)
	if err != nil {
		return nil, err
	}
	return domain.ProjectRootChanged{ProjectID: id, Root: root, Branch: p.Branch, At: at}, nil
}

func decodeProjectRootRemoved(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[projectRootRemovedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, root, err := projectRootIDs(p.ProjectID, p.Root)
	if err != nil {
		return nil, err
	}
	return domain.ProjectRootRemoved{ProjectID: id, Root: root, At: at}, nil
}

func decodeProjectAutoApprovalSet(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[projectAutoApprovalSetPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseProjectID(p.ProjectID)
	if err != nil {
		return nil, err
	}
	settings := domain.AutoApprovalSettingsInput{On: p.On, MaxItems: p.MaxItems, MaxSize: p.MaxSize, Kinds: p.Kinds, HoldSeconds: p.HoldSeconds}
	return domain.ProjectAutoApprovalSet{ProjectID: id, Settings: settings, At: at}, nil
}

func taskCreated(p taskCreatedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	project, err := domain.ParseProjectID(p.ProjectID)
	if err != nil {
		return nil, err
	}
	return domain.TaskCreated{TaskScope: s, ProjectID: project, Contract: p.Contract.record(), WorkType: domain.WorkType(p.WorkType), Owner: domain.PersonaID(p.Owner), Size: domain.Size(p.Size), Review: p.Review.record(), At: at}, nil
}

func taskEdited(p taskEditedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	return domain.TaskEdited{TaskScope: s, Contract: p.Contract.record(), Role: domain.Role(p.Role), At: at}, nil
}

func taskStarted(p taskStartedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	run, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	bases, err := rootCommits(p.Bases)
	if err != nil {
		return nil, err
	}
	return domain.TaskStarted{TaskScope: s, RunID: run, PersonaID: persona, Attempt: p.Attempt, Bases: bases, At: at}, nil
}

func taskSubmitted(p taskSubmittedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	run, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	delivery, err := rootSubjects(p.Delivery)
	if err != nil {
		return nil, err
	}
	if _, err := domain.NewDelivery(delivery); err != nil {
		return nil, err
	}
	var bases []domain.RootCommit
	if len(p.Bases) > 0 {
		if bases, err = rootCommits(p.Bases); err != nil {
			return nil, err
		}
	}
	return domain.TaskSubmitted{TaskScope: s, RunID: run, Commit: p.Commit, Tree: p.Tree, Bases: bases, Delivery: delivery, Checklist: checklistEntries(p.Checklist), At: at}, nil
}

func taskBlocked(p taskBlockedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	run, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	return domain.TaskBlocked{TaskScope: s, RunID: run, Reason: p.Reason, At: at}, nil
}

func taskNoted(p taskNotedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	run, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	return domain.TaskNoted{TaskScope: s, RunID: run, Text: p.Text, At: at}, nil
}

func taskPageFetched(p taskPageFetchedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	run, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	return domain.TaskPageFetched{TaskScope: s, RunID: run, Requested: p.Requested, Final: p.Final, Status: p.Status, At: at}, nil
}

func taskReviewPageFetched(p taskPageFetchedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	run, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	return domain.TaskReviewPageFetched{TaskScope: s, RunID: run, Requested: p.Requested, Final: p.Final, Status: p.Status, At: at}, nil
}

func taskReleased(p taskReleasedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	run, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	return domain.TaskReleased{TaskScope: s, RunID: run, Reason: domain.ReleaseReason(p.Reason), At: at}, nil
}

func taskSentBack(p taskSentBackPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	return domain.TaskSentBack{TaskScope: s, Commit: p.Commit, Comments: lineComments(p.Comments), At: at}, nil
}

func taskChangesRequested(p taskChangesRequestedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	return domain.TaskChangesRequested{TaskScope: s, Gate: p.Gate, Commit: p.Commit, At: at}, nil
}

func taskReviewWaiting(p taskReviewWaitingPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	role, err := domain.ParseRole(p.Role)
	if err != nil {
		return nil, err
	}
	return domain.TaskReviewWaiting{TaskScope: s, Commit: p.Commit, Role: role, At: at}, nil
}

func taskCheckStalled(p taskCheckStalledPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	return domain.TaskCheckStalled{TaskScope: s, Gate: p.Gate, Commit: p.Commit, Reason: p.Reason, At: at}, nil
}

func taskVerified(p taskVerifiedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	return domain.TaskVerified{TaskScope: s, Commit: p.Commit, Review: domain.ReviewLevel(p.Review), At: at}, nil
}

func taskDelivered(p taskLandedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	landings, err := rootLandings(p.Landings)
	if err != nil {
		return nil, err
	}
	return domain.TaskDelivered{TaskScope: s, Landings: landings, At: at}, nil
}

func taskReviewSet(p taskReviewSetPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	return domain.TaskReviewSet{TaskScope: s, From: domain.ReviewLevel(p.From), To: domain.ReviewLevel(p.To), By: domain.ReviewChooser(p.By), Reason: p.Reason, Consults: consultRecords(p.Consults), At: at}, nil
}

func taskLanded(p taskLandedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	landings, err := rootLandings(p.Landings)
	if err != nil {
		return nil, err
	}
	return domain.TaskLanded{TaskScope: s, Landings: landings, At: at}, nil
}

func taskFrozen(p taskFrozenPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	return domain.TaskFrozen{TaskScope: s, Reason: p.Reason, At: at}, nil
}

func taskBreakerTripped(p taskBreakerTrippedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	return domain.TaskBreakerTripped{TaskScope: s, Breaker: domain.BreakerKind(p.Breaker), Action: domain.BreakerAction(p.Action), Count: p.Count, Detail: p.Detail, Enforced: p.Enforced, At: at}, nil
}

func receiptRecorded(p receiptRecordedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	verdict, err := domain.ParseReceiptVerdict(p.Verdict)
	if err != nil {
		return nil, err
	}
	root, err := rootIDOf(p.Root)
	if err != nil {
		return nil, err
	}
	return domain.ReceiptRecorded{TaskScope: s, ReceiptID: p.ReceiptID, Root: root, Gate: p.Gate, Commit: p.Commit, Verdict: verdict, At: at}, nil
}

func decodeFirstRunClosed(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[firstRunClosedPayload](payload)
	if err != nil {
		return nil, err
	}
	state, err := domain.ParseFirstRunEnd(p.State)
	if err != nil {
		return nil, err
	}
	return domain.FirstRunClosed{State: state, At: at}, nil
}
