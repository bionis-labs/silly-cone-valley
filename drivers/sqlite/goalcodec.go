package sqlite

import (
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type goalPayload struct {
	GoalID string `json:"goal_id"`
}

func (p goalPayload) goalIdentity() string { return p.GoalID }

type goalSubmittedPayload struct {
	goalPayload
	ProjectID   string              `json:"project_id"`
	Brief       string              `json:"brief"`
	RootBases   []rootCommitPayload `json:"root_bases"`
	PullAddress string              `json:"pull_address,omitempty"`
	PullBranch  string              `json:"pull_branch,omitempty"`
	PullRoot    string              `json:"pull_root,omitempty"`
	Issue       string              `json:"issue,omitempty"`
	ScheduleID  string              `json:"schedule_id,omitempty"`
}

type goalPlanProposedPayload struct {
	goalPayload
	Plan planPayload `json:"plan"`
}

type goalRootAddedPayload struct {
	goalPayload
	Root   string `json:"root"`
	Commit string `json:"commit"`
}

type goalRepliedPayload struct {
	goalPayload
	Answer string `json:"answer"`
}

type goalPlanFailedPayload struct {
	goalPayload
	Problem string `json:"problem"`
}

type goalPlanSentBackPayload struct {
	goalPayload
	Note string `json:"note"`
}

type goalApprovedPayload struct {
	goalPayload
	TaskIDs    []string `json:"task_ids"`
	ApprovedBy string   `json:"approved_by,omitempty"`
	Note       string   `json:"note,omitempty"`
}

type goalAutoApprovalHeldPayload struct {
	goalPayload
	Until string `json:"until"`
}

type amendmentPayload struct {
	Reason string            `json:"reason"`
	Brief  string            `json:"brief,omitempty"`
	Add    []planItemPayload `json:"add,omitempty"`
	Drop   []string          `json:"drop,omitempty"`
}

type goalAmendmentProposedPayload struct {
	goalPayload
	Amendment amendmentPayload `json:"amendment"`
}

type goalAmendmentRejectedPayload struct {
	goalPayload
	Note string `json:"note,omitempty"`
}

type goalAmendedPayload struct {
	goalPayload
	Amendment  amendmentPayload `json:"amendment"`
	TaskIDs    []string         `json:"task_ids"`
	ApprovedBy string           `json:"approved_by"`
	Note       string           `json:"note,omitempty"`
}

func amendmentPayloadOf(in domain.AmendmentInput) amendmentPayload {
	return amendmentPayload{Reason: in.Reason, Brief: in.Brief, Add: planPayloadOf(domain.PlanInput{Items: in.Add}).Items, Drop: orNil(in.Drop)}
}

func (p amendmentPayload) input() domain.AmendmentInput {
	return domain.AmendmentInput{Reason: p.Reason, Brief: p.Brief, Add: planPayload{Items: p.Add}.input().Items, Drop: orNil(p.Drop)}
}

func encodeAmendment(in domain.AmendmentInput) (string, error) {
	if in.Reason == "" {
		return "", nil
	}
	body, err := json.Marshal(amendmentPayloadOf(in))
	return string(body), err
}

func decodeAmendment(text string) (domain.AmendmentInput, error) {
	if text == "" {
		return domain.AmendmentInput{}, nil
	}
	var payload amendmentPayload
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		return domain.AmendmentInput{}, err
	}
	return payload.input(), nil
}

type goalShippedPayload struct {
	goalPayload
	Landings []rootLandingPayload `json:"landings"`
}

type goalTaskCreatedPayload struct {
	taskPayload
	ProjectID string              `json:"project_id"`
	GoalID    string              `json:"goal_id"`
	Deps      []string            `json:"deps"`
	Role      string              `json:"role"`
	Kind      string              `json:"kind,omitempty"`
	Size      string              `json:"size"`
	Priority  int                 `json:"priority"`
	Contract  contractPayload     `json:"contract"`
	Review    reviewChoicePayload `json:"review,omitzero"`
}

type taskMergedPayload struct {
	taskPayload
	GoalID string `json:"goal_id"`
	Commit string `json:"commit"`
}

type taskPublishedPayload struct {
	taskPayload
	GoalID string `json:"goal_id"`
	Record string `json:"record"`
	Commit string `json:"commit"`
}

type taskMergeFailedPayload struct {
	taskPayload
	Root      string   `json:"root"`
	Report    string   `json:"report"`
	Conflicts []string `json:"conflicts,omitempty"`
	Base      string   `json:"base"`
}

func encodeGoalEvent(e domain.Event) (any, bool) {
	if id, ok := domain.GoalOf(e); ok {
		goal := goalPayload{GoalID: id.String()}
		switch e := e.(type) {
		case domain.GoalSubmitted:
			return goalSubmittedPayload{goal, e.ProjectID.String(), e.Brief, rootCommitPayloads(e.RootBases), e.PullTarget.Address(), e.PullTarget.Branch().String(), e.PullTarget.Root().String(), e.Issue.Address(), e.ScheduleID.String()}, true
		case domain.GoalRootAdded:
			return goalRootAddedPayload{goal, e.Root.String(), e.Commit}, true
		case domain.GoalPlanProposed:
			return goalPlanProposedPayload{goal, planPayloadOf(e.Plan)}, true
		case domain.GoalPlanFailed:
			return goalPlanFailedPayload{goal, e.Problem}, true
		case domain.GoalReplied:
			return goalRepliedPayload{goal, e.Answer}, true
		case domain.GoalPlanSentBack:
			return goalPlanSentBackPayload{goal, e.Note}, true
		case domain.GoalApproved:
			return goalApprovedPayload{goal, taskIDStrings(e.TaskIDs), string(e.By), e.Note}, true
		case domain.GoalAutoApprovalHeld:
			return goalAutoApprovalHeldPayload{goal, timeText(e.Until)}, true
		case domain.GoalAmendmentProposed:
			return goalAmendmentProposedPayload{goal, amendmentPayloadOf(e.Amendment)}, true
		case domain.GoalAmendmentRejected:
			return goalAmendmentRejectedPayload{goal, e.Note}, true
		case domain.GoalAmended:
			return goalAmendedPayload{goal, amendmentPayloadOf(e.Amendment), taskIDStrings(e.TaskIDs), string(e.By), e.Note}, true
		case domain.GoalReady, domain.GoalCancelled, domain.GoalReplanning, domain.GoalPublished, domain.GoalAutoApprovalStopped:
			return goal, true
		case domain.GoalShipped:
			return goalShippedPayload{goal, rootLandingPayloads(e.Landings)}, true
		case domain.GoalDelivered:
			return goalShippedPayload{goal, rootLandingPayloads(e.Landings)}, true
		}
		return nil, false
	}
	id, ok := domain.TaskOf(e)
	if !ok {
		return nil, false
	}
	task := taskPayload{TaskID: id.String()}
	switch e := e.(type) {
	case domain.GoalTaskCreated:
		return goalTaskCreatedPayload{task, e.ProjectID.String(), e.GoalID.String(), taskIDStrings(e.Deps), string(e.Role), string(e.Kind), string(e.Size), e.Priority, contractRecordPayload(e.Contract), reviewChoiceOf(e.Review)}, true
	case domain.TaskMerged:
		return taskMergedPayload{task, e.GoalID.String(), e.Commit}, true
	case domain.TaskPublished:
		return taskPublishedPayload{task, e.GoalID.String(), e.Record, e.Commit}, true
	case domain.TaskMergeFailed:
		return taskMergeFailedPayload{task, e.Root.String(), e.Report, orNil(e.Conflicts), e.Base}, true
	}
	return nil, false
}

var goalDecoders = map[string]decoder{
	"goal.submitted":      decodeGoal(goalSubmitted),
	"goal.plan_proposed":  decodeGoal(goalPlanProposed),
	"goal.plan_failed":    decodeGoal(goalPlanFailed),
	"goal.plan_sent_back": decodeGoal(goalPlanSentBack),
	"goal.root_added": decodeGoal(func(p goalRootAddedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalRootAdded{GoalScope: s, Root: domain.RootID(p.Root), Commit: p.Commit, At: at}, nil
	}),
	"goal.replied": decodeGoal(func(p goalRepliedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalReplied{GoalScope: s, Answer: p.Answer, At: at}, nil
	}),
	"goal.replanning": decodeGoal(func(_ goalPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalReplanning{GoalScope: s, At: at}, nil
	}),
	"goal.approved": decodeGoal(goalApproved),
	"goal.ready": decodeGoal(func(_ goalPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalReady{GoalScope: s, At: at}, nil
	}),
	"goal.shipped":   decodeGoal(goalShipped),
	"goal.delivered": decodeGoal(goalDelivered),
	"goal.published": decodeGoal(func(_ goalPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalPublished{GoalScope: s, At: at}, nil
	}),
	"goal.cancelled": decodeGoal(func(_ goalPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalCancelled{GoalScope: s, At: at}, nil
	}),
	"goal.auto_approval_held": decodeGoal(goalAutoApprovalHeld),
	"goal.amendment_proposed": decodeGoal(func(p goalAmendmentProposedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalAmendmentProposed{GoalScope: s, Amendment: p.Amendment.input(), At: at}, nil
	}),
	"goal.amendment_rejected": decodeGoal(func(p goalAmendmentRejectedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalAmendmentRejected{GoalScope: s, Note: p.Note, At: at}, nil
	}),
	"goal.amended": decodeGoal(goalAmended),
	"goal.auto_approval_stopped": decodeGoal(func(_ goalPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
		return domain.GoalAutoApprovalStopped{GoalScope: s, At: at}, nil
	}),
	"task.goal_created": decodeTask(goalTaskCreated),
	"task.merged":       decodeTask(taskMerged),
	"task.published":    decodeTask(taskPublished),
	"task.merge_failed": decodeTask(taskMergeFailed),
}

func decodeGoalEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := goalDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

type goalScoped interface{ goalIdentity() string }

func decodeGoal[P goalScoped](build func(p P, s domain.GoalScope, at time.Time) (domain.Event, error)) decoder {
	return func(payload string, at time.Time) (domain.Event, error) {
		p, err := decodePayload[P](payload)
		if err != nil {
			return nil, err
		}
		id, err := domain.ParseGoalID(p.goalIdentity())
		if err != nil {
			return nil, err
		}
		return build(p, domain.GoalScope{GoalID: id}, at)
	}
}

func goalSubmitted(p goalSubmittedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	project, err := domain.ParseProjectID(p.ProjectID)
	if err != nil {
		return nil, err
	}
	bases, err := rootCommits(p.RootBases)
	if err != nil {
		return nil, err
	}
	var target domain.PullTarget
	if p.PullAddress != "" {
		if target, err = domain.ParsePullTarget(p.PullAddress, p.PullBranch, domain.RootID(p.PullRoot)); err != nil {
			return nil, err
		}
	}
	var issue domain.IssueRef
	if p.Issue != "" {
		if issue, err = domain.ParseIssueAddress(p.Issue); err != nil {
			return nil, err
		}
	}
	return domain.GoalSubmitted{GoalScope: s, ProjectID: project, Brief: p.Brief, RootBases: bases, PullTarget: target, Issue: issue, ScheduleID: domain.ScheduleID(p.ScheduleID), At: at}, nil
}

func goalPlanProposed(p goalPlanProposedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	return domain.GoalPlanProposed{GoalScope: s, Plan: p.Plan.input(), At: at}, nil
}

func goalPlanFailed(p goalPlanFailedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	return domain.GoalPlanFailed{GoalScope: s, Problem: p.Problem, At: at}, nil
}

func goalPlanSentBack(p goalPlanSentBackPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	return domain.GoalPlanSentBack{GoalScope: s, Note: p.Note, At: at}, nil
}

func goalApproved(p goalApprovedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	tasks, err := parseTaskIDs(p.TaskIDs)
	if err != nil {
		return nil, err
	}
	by := domain.Approver(p.ApprovedBy)
	if by != domain.ApprovedByOwner && by != domain.ApprovedByEngine {
		return nil, fmt.Errorf("goal.approved: approved_by %q is neither owner nor engine", p.ApprovedBy)
	}
	return domain.GoalApproved{GoalScope: s, TaskIDs: tasks, By: by, Note: p.Note, At: at}, nil
}

func goalAmended(p goalAmendedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	tasks, err := parseTaskIDs(p.TaskIDs)
	if err != nil {
		return nil, err
	}
	by := domain.Approver(p.ApprovedBy)
	if by != domain.ApprovedByOwner && by != domain.ApprovedByEngine {
		return nil, fmt.Errorf("goal.amended: approved_by %q is neither owner nor engine", p.ApprovedBy)
	}
	return domain.GoalAmended{GoalScope: s, Amendment: p.Amendment.input(), TaskIDs: tasks, By: by, Note: p.Note, At: at}, nil
}

func goalAutoApprovalHeld(p goalAutoApprovalHeldPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	until, err := time.Parse(time.RFC3339Nano, p.Until)
	if err != nil {
		return nil, err
	}
	return domain.GoalAutoApprovalHeld{GoalScope: s, Until: until, At: at}, nil
}

func goalShipped(p goalShippedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	landings, err := rootLandings(p.Landings)
	if err != nil {
		return nil, fmt.Errorf("landings: %w", err)
	}
	return domain.GoalShipped{GoalScope: s, Landings: landings, At: at}, nil
}

func goalDelivered(p goalShippedPayload, s domain.GoalScope, at time.Time) (domain.Event, error) {
	landings, err := rootLandings(p.Landings)
	if err != nil {
		return nil, fmt.Errorf("landings: %w", err)
	}
	return domain.GoalDelivered{GoalScope: s, Landings: landings, At: at}, nil
}

func goalTaskCreated(p goalTaskCreatedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	project, err := domain.ParseProjectID(p.ProjectID)
	if err != nil {
		return nil, err
	}
	goal, err := domain.ParseGoalID(p.GoalID)
	if err != nil {
		return nil, err
	}
	deps, err := parseTaskIDs(p.Deps)
	if err != nil {
		return nil, err
	}
	return domain.GoalTaskCreated{
		TaskScope: s, ProjectID: project, GoalID: goal, Deps: deps, Role: domain.Role(p.Role), Kind: domain.TaskKind(p.Kind), Size: domain.Size(p.Size), Priority: p.Priority,
		Contract: p.Contract.record(), Review: p.Review.record(), At: at,
	}, nil
}

func taskMerged(p taskMergedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	goal, err := domain.ParseGoalID(p.GoalID)
	if err != nil {
		return nil, err
	}
	return domain.TaskMerged{TaskScope: s, GoalID: goal, Commit: p.Commit, At: at}, nil
}

func taskPublished(p taskPublishedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	goal, err := domain.ParseGoalID(p.GoalID)
	if err != nil {
		return nil, err
	}
	return domain.TaskPublished{TaskScope: s, GoalID: goal, Record: p.Record, Commit: p.Commit, At: at}, nil
}

func taskMergeFailed(p taskMergeFailedPayload, s domain.TaskScope, at time.Time) (domain.Event, error) {
	root, err := domain.ParseRootID(p.Root)
	if err != nil {
		return nil, err
	}
	return domain.TaskMergeFailed{TaskScope: s, Root: root, Report: p.Report, Conflicts: orNil(p.Conflicts), Base: p.Base, At: at}, nil
}

func parseTaskIDs(texts []string) ([]domain.TaskID, error) {
	var ids []domain.TaskID
	for _, text := range texts {
		id, err := domain.ParseTaskID(text)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
