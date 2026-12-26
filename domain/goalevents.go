package domain

import "time"

type GoalScope struct{ GoalID GoalID }

func (s GoalScope) GoalIdentity() GoalID { return s.GoalID }

func GoalOf(e Event) (GoalID, bool) {
	scoped, ok := e.(interface{ GoalIdentity() GoalID })
	if !ok {
		return "", false
	}
	return scoped.GoalIdentity(), true
}

type GoalSubmitted struct {
	GoalScope
	ProjectID  ProjectID
	Brief      string
	RootBases  []RootCommit
	PullTarget PullTarget
	Issue      IssueRef
	ScheduleID ScheduleID
	At         time.Time
}

func (GoalSubmitted) EventName() string { return "goal.submitted" }

func (e GoalSubmitted) OccurredAt() time.Time { return e.At }

type GoalRootAdded struct {
	GoalScope
	Root   RootID
	Commit string
	At     time.Time
}

func (GoalRootAdded) EventName() string { return "goal.root_added" }

func (e GoalRootAdded) OccurredAt() time.Time { return e.At }

type GoalPlanProposed struct {
	GoalScope
	Plan PlanInput
	At   time.Time
}

func (GoalPlanProposed) EventName() string { return "goal.plan_proposed" }

func (e GoalPlanProposed) OccurredAt() time.Time { return e.At }

type GoalPlanFailed struct {
	GoalScope
	Problem string
	At      time.Time
}

func (GoalPlanFailed) EventName() string { return "goal.plan_failed" }

func (e GoalPlanFailed) OccurredAt() time.Time { return e.At }

type GoalReplied struct {
	GoalScope
	Answer string
	At     time.Time
}

func (GoalReplied) EventName() string { return "goal.replied" }

func (e GoalReplied) OccurredAt() time.Time { return e.At }

type GoalReplanning struct {
	GoalScope
	At time.Time
}

func (GoalReplanning) EventName() string { return "goal.replanning" }

func (e GoalReplanning) OccurredAt() time.Time { return e.At }

type GoalPlanSentBack struct {
	GoalScope
	Note string
	At   time.Time
}

func (GoalPlanSentBack) EventName() string { return "goal.plan_sent_back" }

func (e GoalPlanSentBack) OccurredAt() time.Time { return e.At }

type GoalApproved struct {
	GoalScope
	TaskIDs []TaskID
	By      Approver
	Note    string
	At      time.Time
}

func (GoalApproved) EventName() string { return "goal.approved" }

func (e GoalApproved) OccurredAt() time.Time { return e.At }

type GoalReady struct {
	GoalScope
	At time.Time
}

func (GoalReady) EventName() string { return "goal.ready" }

func (e GoalReady) OccurredAt() time.Time { return e.At }

type GoalShipped struct {
	GoalScope
	Landings []RootLanding
	At       time.Time
}

func (GoalShipped) EventName() string { return "goal.shipped" }

func (e GoalShipped) OccurredAt() time.Time { return e.At }

type GoalDelivered struct {
	GoalScope
	Landings []RootLanding
	At       time.Time
}

func (GoalDelivered) EventName() string { return "goal.delivered" }

func (e GoalDelivered) OccurredAt() time.Time { return e.At }

type GoalPublished struct {
	GoalScope
	At time.Time
}

func (GoalPublished) EventName() string { return "goal.published" }

func (e GoalPublished) OccurredAt() time.Time { return e.At }

type GoalCancelled struct {
	GoalScope
	At time.Time
}

func (GoalCancelled) EventName() string { return "goal.cancelled" }

func (e GoalCancelled) OccurredAt() time.Time { return e.At }

type GoalAutoApprovalHeld struct {
	GoalScope
	Until time.Time
	At    time.Time
}

func (GoalAutoApprovalHeld) EventName() string { return "goal.auto_approval_held" }

func (e GoalAutoApprovalHeld) OccurredAt() time.Time { return e.At }

type GoalAutoApprovalStopped struct {
	GoalScope
	At time.Time
}

func (GoalAutoApprovalStopped) EventName() string { return "goal.auto_approval_stopped" }

func (e GoalAutoApprovalStopped) OccurredAt() time.Time { return e.At }

type GoalAmendmentProposed struct {
	GoalScope
	Amendment AmendmentInput
	At        time.Time
}

func (GoalAmendmentProposed) EventName() string { return "goal.amendment_proposed" }

func (e GoalAmendmentProposed) OccurredAt() time.Time { return e.At }

type GoalAmendmentRejected struct {
	GoalScope
	Note string
	At   time.Time
}

func (GoalAmendmentRejected) EventName() string { return "goal.amendment_rejected" }

func (e GoalAmendmentRejected) OccurredAt() time.Time { return e.At }

type GoalAmended struct {
	GoalScope
	Amendment AmendmentInput
	TaskIDs   []TaskID
	By        Approver
	Note      string
	At        time.Time
}

func (GoalAmended) EventName() string { return "goal.amended" }

func (e GoalAmended) OccurredAt() time.Time { return e.At }

func GoalStateAfter(e Event) (GoalState, bool) {
	switch event := e.(type) {
	case GoalSubmitted, GoalPlanSentBack:
		return GoalStatePlanning, true
	case GoalPlanProposed:
		return GoalStateProposed, true
	case GoalApproved:
		return GoalStateRunning, true
	case GoalAmended:
		return GoalStateRunning, len(event.Amendment.Add) > 0
	case GoalReady:
		return GoalStateReadyToShip, true
	case GoalShipped, GoalPublished:
		return GoalStateShipped, true
	case GoalCancelled:
		return GoalStateCancelled, true
	}
	return "", false
}
