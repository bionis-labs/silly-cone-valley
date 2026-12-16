package domain

import (
	"slices"
	"strings"
)

type WorkType string

const (
	WorkFeature  WorkType = "feature"
	WorkFix      WorkType = "fix"
	WorkRefactor WorkType = "refactor"
	WorkTests    WorkType = "tests"
	WorkChore    WorkType = "chore"
	WorkSpike    WorkType = "spike"
)

var workTypes = []WorkType{WorkFeature, WorkFix, WorkRefactor, WorkTests, WorkChore, WorkSpike}

func WorkTypes() []WorkType { return slices.Clone(workTypes) }

func ParseWorkType(s string) (WorkType, error) {
	if workType := WorkType(strings.ToLower(strings.TrimSpace(s))); slices.Contains(workTypes, workType) {
		return workType, nil
	}
	return "", invalid("work_type", "must be feature, fix, refactor, tests, chore or spike")
}

func (w WorkType) String() string { return string(w) }

type TaskLabelsInput struct {
	WorkType string
	Owner    string
	Size     string
	Review   string
}

type TaskLabels struct {
	workType WorkType
	owner    PersonaID
	size     Size
	review   ReviewChoice
}

func ParseTaskLabels(in TaskLabelsInput) (TaskLabels, error) {
	var labels TaskLabels
	var err error
	if strings.TrimSpace(in.WorkType) != "" {
		if labels.workType, err = ParseWorkType(in.WorkType); err != nil {
			return TaskLabels{}, err
		}
	}
	if strings.TrimSpace(in.Owner) != "" {
		if labels.owner, err = ParsePersonaID(strings.TrimSpace(in.Owner)); err != nil {
			return TaskLabels{}, invalid("owner", "must be the id of a persona")
		}
	}
	if strings.TrimSpace(in.Size) != "" {
		if labels.size, err = ParseTaskSize(in.Size); err != nil {
			return TaskLabels{}, err
		}
	}
	if strings.TrimSpace(in.Review) != "" {
		if labels.review, err = ParseReviewChoice(ReviewChoiceInput{Level: in.Review}, ChosenByOwner); err != nil {
			return TaskLabels{}, err
		}
	}
	return labels, nil
}

func (l TaskLabels) WorkType() WorkType { return l.workType }

func (l TaskLabels) Owner() PersonaID { return l.owner }

func (l TaskLabels) Size() Size { return l.size }

func (l TaskLabels) Review() ReviewChoice { return l.review }
