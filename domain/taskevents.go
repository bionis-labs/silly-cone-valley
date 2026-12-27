package domain

import "time"

type TaskScope struct{ TaskID TaskID }

func (s TaskScope) TaskIdentity() TaskID { return s.TaskID }

func TaskOf(e Event) (TaskID, bool) {
	scoped, ok := e.(interface{ TaskIdentity() TaskID })
	if !ok {
		return "", false
	}
	return scoped.TaskIdentity(), true
}

type ContractRecord struct {
	Title       string
	Objective   string
	Criteria    []string
	Constraints []string
	Scope       []string
}

type ProjectAdded struct {
	ProjectID  ProjectID
	Name       Name
	Root       RootID
	Kind       RootKind
	Repository string
	BaseBranch string
	At         time.Time
}

func (ProjectAdded) EventName() string { return "project.added" }

func (e ProjectAdded) OccurredAt() time.Time { return e.At }

type ProjectAutoApprovalSet struct {
	ProjectID ProjectID
	Settings  AutoApprovalSettingsInput
	At        time.Time
}

func (ProjectAutoApprovalSet) EventName() string { return "project.auto_approval_set" }

func (e ProjectAutoApprovalSet) OccurredAt() time.Time { return e.At }

type ProjectRootAdded struct {
	ProjectID  ProjectID
	Root       RootID
	Kind       RootKind
	Repository string
	Branch     string
	At         time.Time
}

func (ProjectRootAdded) EventName() string { return "project.root_added" }

func (e ProjectRootAdded) OccurredAt() time.Time { return e.At }

type ProjectRootChanged struct {
	ProjectID ProjectID
	Root      RootID
	Branch    string
	At        time.Time
}

func (ProjectRootChanged) EventName() string { return "project.root_changed" }

func (e ProjectRootChanged) OccurredAt() time.Time { return e.At }

type ProjectRootRemoved struct {
	ProjectID ProjectID
	Root      RootID
	At        time.Time
}

func (ProjectRootRemoved) EventName() string { return "project.root_removed" }

func (e ProjectRootRemoved) OccurredAt() time.Time { return e.At }

type TaskCreated struct {
	TaskScope
	ProjectID ProjectID
	Contract  ContractRecord
	WorkType  WorkType
	Owner     PersonaID
	Size      Size
	Review    ReviewRecord
	At        time.Time
}

func (TaskCreated) EventName() string { return "task.created" }

func (e TaskCreated) OccurredAt() time.Time { return e.At }

type TaskEdited struct {
	TaskScope
	Contract ContractRecord
	Role     Role
	At       time.Time
}

func (TaskEdited) EventName() string { return "task.edited" }

func (e TaskEdited) OccurredAt() time.Time { return e.At }

type TaskMadeReady struct {
	TaskScope
	At time.Time
}

func (TaskMadeReady) EventName() string { return "task.ready" }

func (e TaskMadeReady) OccurredAt() time.Time { return e.At }

type TaskStarted struct {
	TaskScope
	RunID     RunID
	PersonaID PersonaID
	Attempt   int
	Bases     []RootCommit
	At        time.Time
}

func (TaskStarted) EventName() string { return "task.started" }

func (e TaskStarted) OccurredAt() time.Time { return e.At }

type TaskSubmitted struct {
	TaskScope
	RunID     RunID
	Commit    string
	Tree      string
	Bases     []RootCommit
	Delivery  []RootSubject
	Checklist []ChecklistEntry
	At        time.Time
}

func (TaskSubmitted) EventName() string { return "task.submitted" }

func (e TaskSubmitted) OccurredAt() time.Time { return e.At }

type TaskBlocked struct {
	TaskScope
	RunID  RunID
	Reason string
	At     time.Time
}

func (TaskBlocked) EventName() string { return "task.blocked" }

func (e TaskBlocked) OccurredAt() time.Time { return e.At }

type TaskNoted struct {
	TaskScope
	RunID RunID
	Text  string
	At    time.Time
}

func (TaskNoted) EventName() string { return "task.noted" }

func (e TaskNoted) OccurredAt() time.Time { return e.At }

type TaskReleased struct {
	TaskScope
	RunID  RunID
	Reason ReleaseReason
	At     time.Time
}

func (TaskReleased) EventName() string { return "task.released" }

func (e TaskReleased) OccurredAt() time.Time { return e.At }

type TaskChangesRequested struct {
	TaskScope
	Gate   string
	Commit string
	At     time.Time
}

func (TaskChangesRequested) EventName() string { return "task.changes_requested" }

func (e TaskChangesRequested) OccurredAt() time.Time { return e.At }

type TaskVerified struct {
	TaskScope
	Commit string
	Review ReviewLevel
	At     time.Time
}

func (TaskVerified) EventName() string { return "task.verified" }

func (e TaskVerified) OccurredAt() time.Time { return e.At }

type TaskLanded struct {
	TaskScope
	Landings []RootLanding
	At       time.Time
}

func (TaskLanded) EventName() string { return "task.landed" }

func (e TaskLanded) OccurredAt() time.Time { return e.At }

type TaskDelivered struct {
	TaskScope
	Landings []RootLanding
	At       time.Time
}

func (TaskDelivered) EventName() string { return "task.delivered" }

func (e TaskDelivered) OccurredAt() time.Time { return e.At }

type TaskFrozen struct {
	TaskScope
	Reason string
	At     time.Time
}

func (TaskFrozen) EventName() string { return "task.frozen" }

func (e TaskFrozen) OccurredAt() time.Time { return e.At }

type TaskUnfrozen struct {
	TaskScope
	At time.Time
}

func (TaskUnfrozen) EventName() string { return "task.unfrozen" }

func (e TaskUnfrozen) OccurredAt() time.Time { return e.At }

type TaskDeferred struct {
	TaskScope
	At time.Time
}

func (TaskDeferred) EventName() string { return "task.deferred" }

func (e TaskDeferred) OccurredAt() time.Time { return e.At }

type TaskUndeferred struct {
	TaskScope
	At time.Time
}

func (TaskUndeferred) EventName() string { return "task.undeferred" }

func (e TaskUndeferred) OccurredAt() time.Time { return e.At }

type TaskCancelled struct {
	TaskScope
	At time.Time
}

func (TaskCancelled) EventName() string { return "task.cancelled" }

func (e TaskCancelled) OccurredAt() time.Time { return e.At }

type ReceiptRecorded struct {
	TaskScope
	ReceiptID string
	Root      RootID
	Gate      string
	Commit    string
	Verdict   ReceiptVerdict
	At        time.Time
}

func (ReceiptRecorded) EventName() string { return "receipt.recorded" }

func (e ReceiptRecorded) OccurredAt() time.Time { return e.At }

type GoalTaskCreated struct {
	TaskScope
	ProjectID ProjectID
	GoalID    GoalID
	Deps      []TaskID
	Role      Role
	Kind      TaskKind
	Size      Size
	Priority  int
	Contract  ContractRecord
	Review    ReviewRecord
	At        time.Time
}

func (GoalTaskCreated) EventName() string { return "task.goal_created" }

func (e GoalTaskCreated) OccurredAt() time.Time { return e.At }

type TaskMerged struct {
	TaskScope
	GoalID GoalID
	Commit string
	At     time.Time
}

func (TaskMerged) EventName() string { return "task.merged" }

func (e TaskMerged) OccurredAt() time.Time { return e.At }

type TaskPublished struct {
	TaskScope
	GoalID GoalID
	Record string
	Commit string
	At     time.Time
}

func (TaskPublished) EventName() string { return "task.published" }

func (e TaskPublished) OccurredAt() time.Time { return e.At }

type TaskMergeFailed struct {
	TaskScope
	Root      RootID
	Report    string
	Conflicts []string
	Base      string
	At        time.Time
}

func (TaskMergeFailed) EventName() string { return "task.merge_failed" }

func (e TaskMergeFailed) OccurredAt() time.Time { return e.At }

type TaskReviewWaiting struct {
	TaskScope
	Commit string
	Role   Role
	At     time.Time
}

func (TaskReviewWaiting) EventName() string { return "task.review_waiting" }

func (e TaskReviewWaiting) OccurredAt() time.Time { return e.At }

type TaskCheckStalled struct {
	TaskScope
	Gate   string
	Commit string
	Reason string
	At     time.Time
}

func (TaskCheckStalled) EventName() string { return "task.check_stalled" }

func (e TaskCheckStalled) OccurredAt() time.Time { return e.At }

type TaskSentBack struct {
	TaskScope
	Commit   string
	Comments []LineComment
	At       time.Time
}

func (TaskSentBack) EventName() string { return "task.sent_back" }

func (e TaskSentBack) OccurredAt() time.Time { return e.At }
