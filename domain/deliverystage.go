package domain

type DeliveryStage string

const (
	StageLocal   DeliveryStage = "local"
	StagePushed  DeliveryStage = "pushed"
	StageDraftPR DeliveryStage = "draft_pr"
	StageOpenPR  DeliveryStage = "open_pr"
	StageMerged  DeliveryStage = "merged"
)

const DefaultDeliveryTarget = StageDraftPR

var deliveryStages = []DeliveryStage{StageLocal, StagePushed, StageDraftPR, StageOpenPR, StageMerged}

func DeliveryStages() []DeliveryStage { return append([]DeliveryStage(nil), deliveryStages...) }

func ParseDeliveryStage(raw string) (DeliveryStage, error) {
	for _, stage := range deliveryStages {
		if string(stage) == raw {
			return stage, nil
		}
	}
	return "", invalid("stage", "is not one of local, pushed, draft_pr, open_pr or merged")
}

func ParseDeliveryTarget(raw string) (DeliveryStage, error) {
	stage, err := ParseDeliveryStage(raw)
	if err != nil || stage == StageMerged {
		return "", invalid("delivery", "is not one of local, pushed, draft_pr or open_pr")
	}
	return stage, nil
}

func (s DeliveryStage) rank() int {
	for i, stage := range deliveryStages {
		if stage == s {
			return i
		}
	}
	return -1
}

func (s DeliveryStage) CappedAt(limit DeliveryStage) DeliveryStage {
	if s.rank() > limit.rank() {
		return limit
	}
	return s
}

func (s DeliveryStage) Reaches(other DeliveryStage) bool { return s.rank() >= other.rank() }

func (s DeliveryStage) HasPullRequest() bool { return s.rank() >= StageDraftPR.rank() }

type PullPhase string

const (
	PullPhaseDraft  PullPhase = "draft"
	PullPhaseOpen   PullPhase = "open"
	PullPhaseMerged PullPhase = "merged"
	PullPhaseClosed PullPhase = "closed"
)

func (l Landing) Stage(phase PullPhase) DeliveryStage {
	switch {
	case l.pullRequest != "":
		switch phase {
		case PullPhaseMerged:
			return StageMerged
		case PullPhaseOpen:
			return StageOpenPR
		case PullPhaseClosed:
			return StagePushed
		}
		return StageDraftPR
	case l.pushed:
		return StagePushed
	}
	return StageLocal
}
