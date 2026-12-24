package httpapi

import "github.com/bionis-labs/silly-cone-valley/domain"

type contractData struct {
	Title       string   `json:"title"`
	Objective   string   `json:"objective"`
	Criteria    []string `json:"criteria"`
	Constraints []string `json:"constraints"`
	Scope       []string `json:"scope"`
}

type checklistEntryData struct {
	Criterion string `json:"criterion"`
	Met       bool   `json:"met"`
	Evidence  string `json:"evidence"`
}

type projectAddedData struct {
	ProjectID  string `json:"project_id"`
	Name       string `json:"name"`
	Root       string `json:"root"`
	Kind       string `json:"kind"`
	Repository string `json:"repository"`
	BaseBranch string `json:"base_branch"`
}

type taskOnlyData struct {
	TaskID string `json:"task_id"`
}

type taskCreatedData struct {
	TaskID    string       `json:"task_id"`
	ProjectID string       `json:"project_id"`
	Contract  contractData `json:"contract"`
	WorkType  string       `json:"work_type,omitempty"`
	Owner     string       `json:"owner,omitempty"`
	Size      string       `json:"size,omitempty"`
	Review    reviewData   `json:"review,omitzero"`
}

type reviewData struct {
	Level    string       `json:"level"`
	By       string       `json:"by"`
	Reason   string       `json:"reason"`
	Consults []consultDTO `json:"consults,omitempty"`
}

func reviewWire(r domain.ReviewRecord) reviewData {
	return reviewData{Level: string(r.Level), By: string(r.By), Reason: r.Reason, Consults: consultsWire(r.Consults)}
}

func consultsWire(records []domain.ConsultRecord) []consultDTO {
	var out []consultDTO
	for _, c := range records {
		out = append(out, consultDTO{Role: string(c.Role), Ask: c.Ask})
	}
	return out
}

type taskReviewSetData struct {
	TaskID   string       `json:"task_id"`
	From     string       `json:"from"`
	To       string       `json:"to"`
	By       string       `json:"by"`
	Reason   string       `json:"reason"`
	Consults []consultDTO `json:"consults,omitempty"`
}

type taskEditedData struct {
	TaskID   string       `json:"task_id"`
	Contract contractData `json:"contract"`
	Role     string       `json:"role,omitempty"`
}

type taskStartedData struct {
	TaskID    string          `json:"task_id"`
	RunID     string          `json:"run_id"`
	PersonaID string          `json:"persona_id"`
	Attempt   int             `json:"attempt"`
	Bases     []rootCommitDTO `json:"bases"`
}

type taskSubmittedData struct {
	TaskID    string               `json:"task_id"`
	RunID     string               `json:"run_id"`
	Commit    string               `json:"commit"`
	Tree      string               `json:"tree"`
	Delivery  []deliveryDTO        `json:"delivery"`
	Checklist []checklistEntryData `json:"checklist"`
}

type taskRunReasonData struct {
	TaskID string `json:"task_id"`
	RunID  string `json:"run_id"`
	Reason string `json:"reason"`
}

type taskNotedData struct {
	TaskID string `json:"task_id"`
	RunID  string `json:"run_id"`
	Text   string `json:"text"`
}

type taskPageFetchedData struct {
	TaskID    string `json:"task_id"`
	RunID     string `json:"run_id"`
	Requested string `json:"requested"`
	Final     string `json:"final"`
	Status    int    `json:"status"`
}

type taskCheckStalledData struct {
	TaskID string `json:"task_id"`
	Gate   string `json:"gate"`
	Commit string `json:"commit"`
	Reason string `json:"reason"`
}

type taskReviewWaitingData struct {
	TaskID string `json:"task_id"`
	Commit string `json:"commit"`
	Role   string `json:"role"`
}

type taskChangesRequestedData struct {
	TaskID string `json:"task_id"`
	Gate   string `json:"gate"`
	Commit string `json:"commit"`
}

type taskSentBackData struct {
	TaskID   string            `json:"task_id"`
	Commit   string            `json:"commit"`
	Comments []lineCommentData `json:"comments"`
}

type lineCommentData struct {
	Path  string `json:"path"`
	Side  string `json:"side"`
	Line  int    `json:"line"`
	Quote string `json:"quote"`
	Text  string `json:"text"`
}

type taskVerifiedData struct {
	TaskID string `json:"task_id"`
	Commit string `json:"commit"`
	Review string `json:"review,omitempty"`
}

type taskLandedData struct {
	TaskID   string       `json:"task_id"`
	Landings []landingDTO `json:"landings"`
}

type taskReasonData struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
}

type taskBreakerTrippedData struct {
	TaskID   string `json:"task_id"`
	Breaker  string `json:"breaker"`
	Action   string `json:"action"`
	Count    int    `json:"count"`
	Detail   string `json:"detail"`
	Enforced bool   `json:"enforced"`
}

type receiptRecordedData struct {
	TaskID    string `json:"task_id"`
	ReceiptID string `json:"receipt_id"`
	Root      string `json:"root,omitempty"`
	Gate      string `json:"gate"`
	Commit    string `json:"commit"`
	Verdict   string `json:"verdict"`
}

type firstRunClosedData struct {
	State string `json:"state"`
}

type autoApprovalData struct {
	On          bool     `json:"on"`
	MaxItems    int      `json:"max_items"`
	MaxSize     string   `json:"max_size"`
	Kinds       []string `json:"kinds"`
	HoldSeconds int      `json:"hold_seconds"`
}

type projectAutoApprovalSetData struct {
	ProjectID    string           `json:"project_id"`
	AutoApproval autoApprovalData `json:"auto_approval"`
}

func autoApprovalWire(in domain.AutoApprovalSettingsInput) autoApprovalData {
	return autoApprovalData{On: in.On, MaxItems: in.MaxItems, MaxSize: in.MaxSize, Kinds: nonNil(in.Kinds), HoldSeconds: in.HoldSeconds}
}

func contractWire(c domain.ContractRecord) contractData {
	return contractData{Title: c.Title, Objective: c.Objective, Criteria: c.Criteria, Constraints: c.Constraints, Scope: c.Scope}
}

func workEventData(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ProjectAdded:
		return projectAddedData{e.ProjectID.String(), e.Name.String(), e.Root.String(), string(e.Kind), e.Repository, e.BaseBranch}, true
	case domain.ProjectRootAdded, domain.ProjectRootChanged, domain.ProjectRootRemoved:
		return rootEventData(e)
	case domain.ProjectAutoApprovalSet:
		return projectAutoApprovalSetData{e.ProjectID.String(), autoApprovalWire(e.Settings)}, true
	case domain.FirstRunClosed:
		return firstRunClosedData{string(e.State)}, true
	}
	id, ok := domain.TaskOf(e)
	if !ok {
		return nil, false
	}
	task := id.String()
	switch e := e.(type) {
	case domain.TaskCreated:
		return taskCreatedData{task, e.ProjectID.String(), contractWire(e.Contract), string(e.WorkType), e.Owner.String(), string(e.Size), reviewWire(e.Review)}, true
	case domain.TaskReviewSet:
		return taskReviewSetData{task, string(e.From), string(e.To), string(e.By), e.Reason, consultsWire(e.Consults)}, true
	case domain.TaskEdited:
		return taskEditedData{task, contractWire(e.Contract), string(e.Role)}, true
	case domain.TaskMadeReady, domain.TaskUnfrozen, domain.TaskDeferred, domain.TaskUndeferred, domain.TaskCancelled:
		return taskOnlyData{task}, true
	case domain.TaskStarted:
		return taskStartedData{task, e.RunID.String(), e.PersonaID.String(), e.Attempt, rootCommitsWire(e.Bases)}, true
	case domain.TaskSubmitted:
		entries := make([]checklistEntryData, len(e.Checklist))
		for i, c := range e.Checklist {
			entries[i] = checklistEntryData{c.Criterion, c.Met, c.Evidence}
		}
		return taskSubmittedData{task, e.RunID.String(), e.Commit, e.Tree, deliveryWire(e.Delivery), entries}, true
	case domain.TaskBlocked:
		return taskRunReasonData{task, e.RunID.String(), e.Reason}, true
	case domain.TaskNoted:
		return taskNotedData{task, e.RunID.String(), e.Text}, true
	case domain.TaskPageFetched:
		return taskPageFetchedData{task, e.RunID.String(), e.Requested, e.Final, e.Status}, true
	case domain.TaskReviewPageFetched:
		return taskPageFetchedData{task, e.RunID.String(), e.Requested, e.Final, e.Status}, true
	case domain.TaskReleased:
		return taskRunReasonData{task, e.RunID.String(), string(e.Reason)}, true
	case domain.TaskChangesRequested:
		return taskChangesRequestedData{task, e.Gate, e.Commit}, true
	case domain.TaskSentBack:
		data := taskSentBackData{TaskID: task, Commit: e.Commit, Comments: []lineCommentData{}}
		for _, c := range e.Comments {
			data.Comments = append(data.Comments, lineCommentData(c))
		}
		return data, true
	case domain.TaskReviewWaiting:
		return taskReviewWaitingData{task, e.Commit, e.Role.String()}, true
	case domain.TaskCheckStalled:
		return taskCheckStalledData{task, e.Gate, e.Commit, e.Reason}, true
	case domain.TaskVerified:
		return taskVerifiedData{task, e.Commit, string(e.Review)}, true
	case domain.TaskLanded:
		return taskLandedData{task, landingWire(e.Landings)}, true
	case domain.TaskDelivered:
		return taskLandedData{task, landingWire(e.Landings)}, true
	case domain.TaskFrozen:
		return taskReasonData{task, e.Reason}, true
	case domain.TaskBreakerTripped:
		return taskBreakerTrippedData{task, string(e.Breaker), string(e.Action), e.Count, e.Detail, e.Enforced}, true
	case domain.ReceiptRecorded:
		return receiptRecordedData{task, e.ReceiptID, e.Root.String(), e.Gate, e.Commit, string(e.Verdict)}, true
	}
	return nil, false
}
