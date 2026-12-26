package httpapi

import (
	"cmp"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type planItemData struct {
	Key       string       `json:"key"`
	Contract  contractData `json:"contract"`
	Kind      string       `json:"kind,omitempty"`
	Role      string       `json:"role"`
	Size      string       `json:"size"`
	DependsOn []string     `json:"depends_on"`
	Review    reviewData   `json:"review,omitzero"`
}

type planData struct {
	Rationale string         `json:"rationale"`
	Items     []planItemData `json:"items"`
	TeamNeeds []teamNeedDTO  `json:"team_needs"`
}

type goalOnlyData struct {
	GoalID string `json:"goal_id"`
}

type goalSubmittedData struct {
	GoalID      string          `json:"goal_id"`
	ProjectID   string          `json:"project_id"`
	Brief       string          `json:"brief"`
	RootBases   []rootCommitDTO `json:"root_bases"`
	PullAddress string          `json:"pull_address,omitempty"`
	PullBranch  string          `json:"pull_branch,omitempty"`
	PullRoot    string          `json:"pull_root,omitempty"`
	Issue       string          `json:"issue,omitempty"`
	ScheduleID  string          `json:"schedule_id,omitempty"`
}

type goalPlanProposedData struct {
	GoalID string   `json:"goal_id"`
	Plan   planData `json:"plan"`
}

type goalPlanFailedData struct {
	GoalID  string `json:"goal_id"`
	Problem string `json:"problem"`
}

type goalRootAddedData struct {
	GoalID string `json:"goal_id"`
	Root   string `json:"root"`
	Commit string `json:"commit"`
}

type goalRepliedData struct {
	GoalID string `json:"goal_id"`
	Answer string `json:"answer"`
}

type goalPlanSentBackData struct {
	GoalID string `json:"goal_id"`
	Note   string `json:"note"`
}

type goalApprovedData struct {
	GoalID     string   `json:"goal_id"`
	TaskIDs    []string `json:"task_ids"`
	ApprovedBy string   `json:"approved_by"`
	Note       string   `json:"note"`
}

type goalAutoApprovalHeldData struct {
	GoalID string `json:"goal_id"`
	Until  string `json:"until"`
}

type amendmentData struct {
	Reason string         `json:"reason"`
	Brief  string         `json:"brief,omitempty"`
	Add    []planItemData `json:"add"`
	Drop   []string       `json:"drop"`
}

type goalAmendmentProposedData struct {
	GoalID    string        `json:"goal_id"`
	Amendment amendmentData `json:"amendment"`
}

type goalAmendmentRejectedData struct {
	GoalID string `json:"goal_id"`
	Note   string `json:"note"`
}

type goalAmendedData struct {
	GoalID     string        `json:"goal_id"`
	Amendment  amendmentData `json:"amendment"`
	TaskIDs    []string      `json:"task_ids"`
	ApprovedBy string        `json:"approved_by"`
	Note       string        `json:"note"`
}

func amendmentWire(in domain.AmendmentInput) amendmentData {
	return amendmentData{Reason: in.Reason, Brief: in.Brief, Add: planWire(domain.PlanInput{Items: in.Add}).Items, Drop: append([]string{}, in.Drop...)}
}

type goalShippedData struct {
	GoalID   string       `json:"goal_id"`
	Landings []landingDTO `json:"landings"`
}

type goalTaskCreatedData struct {
	TaskID    string       `json:"task_id"`
	ProjectID string       `json:"project_id"`
	GoalID    string       `json:"goal_id"`
	Deps      []string     `json:"deps"`
	Role      string       `json:"role"`
	Kind      string       `json:"kind,omitempty"`
	Size      string       `json:"size"`
	Priority  int          `json:"priority"`
	Contract  contractData `json:"contract"`
	Review    reviewData   `json:"review,omitzero"`
}

type taskMergedData struct {
	TaskID string `json:"task_id"`
	GoalID string `json:"goal_id"`
	Commit string `json:"commit"`
}

type taskPublishedData struct {
	TaskID string `json:"task_id"`
	GoalID string `json:"goal_id"`
	Record string `json:"record"`
	Commit string `json:"commit"`
}

type taskMergeFailedData struct {
	TaskID    string   `json:"task_id"`
	Root      string   `json:"root"`
	Report    string   `json:"report"`
	Conflicts []string `json:"conflicts,omitempty"`
	Base      string   `json:"base"`
}

func planConsults(in []domain.ConsultInput) []domain.ConsultRecord {
	var out []domain.ConsultRecord
	for _, c := range in {
		out = append(out, domain.ConsultRecord{Role: domain.Role(c.Role), Ask: c.Ask})
	}
	return out
}

func planWire(in domain.PlanInput) planData {
	items := make([]planItemData, len(in.Items))
	for i, item := range in.Items {
		items[i] = planItemData{
			Key: item.Key, Contract: contractWire(domain.ContractRecord(item.Contract)), Kind: item.Kind, Role: item.Role, Size: item.Size, DependsOn: item.DependsOn,
			Review: reviewWire(domain.ReviewRecord{Level: domain.ReviewLevel(item.Review.Level), Reason: item.Review.Reason, Consults: planConsults(item.Consults)}),
		}
	}
	needs := make([]teamNeedDTO, len(in.TeamNeeds))
	for i, need := range in.TeamNeeds {
		needs[i] = teamNeedDTO{Role: need.Role, Count: need.Count, Reason: need.Reason}
	}
	return planData{Rationale: in.Rationale, Items: items, TeamNeeds: needs}
}

func taskIDsWire(ids []domain.TaskID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func goalEventData(e domain.Event) (any, bool) {
	if id, ok := domain.GoalOf(e); ok {
		goal := id.String()
		switch e := e.(type) {
		case domain.GoalSubmitted:
			return goalSubmittedData{goal, e.ProjectID.String(), e.Brief, rootCommitsWire(e.RootBases), e.PullTarget.Address(), e.PullTarget.Branch().String(), e.PullTarget.Root().String(), e.Issue.Address(), e.ScheduleID.String()}, true
		case domain.GoalRootAdded:
			return goalRootAddedData{goal, e.Root.String(), e.Commit}, true
		case domain.GoalPlanProposed:
			return goalPlanProposedData{goal, planWire(e.Plan)}, true
		case domain.GoalPlanFailed:
			return goalPlanFailedData{goal, e.Problem}, true
		case domain.GoalReplied:
			return goalRepliedData{goal, e.Answer}, true
		case domain.GoalPlanSentBack:
			return goalPlanSentBackData{goal, e.Note}, true
		case domain.GoalApproved:
			return goalApprovedData{goal, taskIDsWire(e.TaskIDs), string(cmp.Or(e.By, domain.ApprovedByOwner)), e.Note}, true
		case domain.GoalAutoApprovalHeld:
			return goalAutoApprovalHeldData{goal, e.Until.UTC().Format(time.RFC3339Nano)}, true
		case domain.GoalAmendmentProposed:
			return goalAmendmentProposedData{goal, amendmentWire(e.Amendment)}, true
		case domain.GoalAmendmentRejected:
			return goalAmendmentRejectedData{goal, e.Note}, true
		case domain.GoalAmended:
			return goalAmendedData{goal, amendmentWire(e.Amendment), taskIDsWire(e.TaskIDs), string(cmp.Or(e.By, domain.ApprovedByOwner)), e.Note}, true
		case domain.GoalReady, domain.GoalCancelled, domain.GoalReplanning, domain.GoalPublished, domain.GoalAutoApprovalStopped:
			return goalOnlyData{goal}, true
		case domain.GoalShipped:
			return goalShippedData{goal, landingWire(e.Landings)}, true
		case domain.GoalDelivered:
			return goalShippedData{goal, landingWire(e.Landings)}, true
		}
		return nil, false
	}
	id, ok := domain.TaskOf(e)
	if !ok {
		return nil, false
	}
	task := id.String()
	switch e := e.(type) {
	case domain.GoalTaskCreated:
		return goalTaskCreatedData{task, e.ProjectID.String(), e.GoalID.String(), taskIDsWire(e.Deps), string(e.Role), string(e.Kind), string(e.Size), e.Priority, contractWire(e.Contract), reviewWire(e.Review)}, true
	case domain.TaskMerged:
		return taskMergedData{task, e.GoalID.String(), e.Commit}, true
	case domain.TaskPublished:
		return taskPublishedData{task, e.GoalID.String(), e.Record, e.Commit}, true
	case domain.TaskMergeFailed:
		return taskMergeFailedData{task, e.Root.String(), e.Report, e.Conflicts, e.Base}, true
	}
	return nil, false
}
