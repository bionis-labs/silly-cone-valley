package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type ReviewLevel string

const (
	ReviewNone  ReviewLevel = "none"
	ReviewLight ReviewLevel = "light"
	ReviewFull  ReviewLevel = "full"
)

var reviewLevels = []ReviewLevel{ReviewNone, ReviewLight, ReviewFull}

const maxReviewReasonRunes = 1000

func ParseReviewLevel(s string) (ReviewLevel, error) {
	if level := ReviewLevel(strings.TrimSpace(s)); slices.Contains(reviewLevels, level) {
		return level, nil
	}
	return "", invalid("review", "the level must be none, light or full")
}

func (l ReviewLevel) String() string { return string(l) }

func (l ReviewLevel) Above(other ReviewLevel) bool {
	return slices.Index(reviewLevels, l) > slices.Index(reviewLevels, other)
}

type ReviewChooser string

const (
	ChosenByHost    ReviewChooser = "host"
	ChosenByBuilder ReviewChooser = "builder"
	ChosenByEngine  ReviewChooser = "engine"
	ChosenByOwner   ReviewChooser = "owner"
)

var reviewChoosers = []ReviewChooser{ChosenByHost, ChosenByBuilder, ChosenByEngine, ChosenByOwner}

type ReviewChoiceInput struct {
	Level  string
	Reason string
}

type ReviewRecord struct {
	Level    ReviewLevel
	By       ReviewChooser
	Reason   string
	Consults []ConsultRecord
}

func (r ReviewRecord) IsZero() bool {
	return r.Level == "" && r.By == "" && r.Reason == "" && len(r.Consults) == 0
}

type ReviewChoice struct {
	level    ReviewLevel
	by       ReviewChooser
	reason   string
	consults []Consult
}

func ParseReviewChoice(in ReviewChoiceInput, by ReviewChooser) (ReviewChoice, error) {
	level, err := ParseReviewLevel(in.Level)
	if err != nil {
		return ReviewChoice{}, err
	}
	if !slices.Contains(reviewChoosers, by) {
		return ReviewChoice{}, invalid("review", "names nobody who may choose it")
	}
	reason, err := reviewReason(in.Reason, by == ChosenByHost || by == ChosenByBuilder)
	if err != nil {
		return ReviewChoice{}, err
	}
	return ReviewChoice{level: level, by: by, reason: reason}, nil
}

func reviewReason(s string, required bool) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "" && !required:
		return "", nil
	case s == "" || utf8.RuneCountInString(s) > maxReviewReasonRunes || strings.ContainsFunc(s, unicode.IsControl):
		return "", invalid("review", "needs a reason of 1 to 1000 characters on one line")
	}
	return s, nil
}

func engineReview(level ReviewLevel, reason string) ReviewChoice {
	return ReviewChoice{level: level, by: ChosenByEngine, reason: ClipRunes(OneLine(reason), maxReviewReasonRunes)}
}

func RestoreReviewChoice(r ReviewRecord) (ReviewChoice, error) {
	consults, err := restoreConsults(r.Consults)
	if err != nil {
		return ReviewChoice{}, err
	}
	if r.Level == "" && r.By == "" && r.Reason == "" {
		return ReviewChoice{consults: consults}, nil
	}
	if !slices.Contains(reviewLevels, r.Level) || r.By != "" && !slices.Contains(reviewChoosers, r.By) {
		return ReviewChoice{}, invalid("review", "is not a review level and who chose it")
	}
	if reason, err := reviewReason(r.Reason, false); err != nil || reason != r.Reason {
		return ReviewChoice{}, invalid("review", "has a reason that no choice could have")
	}
	return ReviewChoice{level: r.Level, by: r.By, reason: r.Reason, consults: consults}, nil
}

func (c ReviewChoice) Level() ReviewLevel { return cmp.Or(c.level, ReviewFull) }

func (c ReviewChoice) By() ReviewChooser { return c.by }

func (c ReviewChoice) Reason() string { return c.reason }

func (c ReviewChoice) Consults() []Consult { return slices.Clone(c.consults) }

func (c ReviewChoice) WithConsults(consults []Consult) ReviewChoice {
	c.consults = slices.Clone(consults)
	return c
}

func (c ReviewChoice) IsZero() bool { return c.Record().IsZero() }

func (c ReviewChoice) Equal(other ReviewChoice) bool {
	return c.level == other.level && c.by == other.by && c.reason == other.reason && slices.Equal(c.consults, other.consults)
}

func (c ReviewChoice) Wants(kind TaskKind, gate GateID) bool {
	return slices.ContainsFunc(reviewGates(kind, c), func(g Gate) bool { return g.id == gate })
}

func (c ReviewChoice) Record() ReviewRecord {
	return ReviewRecord{Level: c.level, By: c.by, Reason: c.reason, Consults: consultRecords(c.consults)}
}

func (c ReviewChoice) input() ReviewChoiceInput {
	return ReviewChoiceInput{Level: c.level.String(), Reason: c.reason}
}

var reviewChangeable = []TaskState{TaskStateDraft, TaskStateReady, TaskStateActive, TaskStateVerifying, TaskStateChangesRequested, TaskStateFrozen, TaskStateDeferred}

func (t Task) Review() ReviewChoice { return t.review }

func (t Task) SetReview(choice ReviewChoice, at time.Time) (Task, []Event, error) {
	if choice.by != ChosenByOwner {
		return t, nil, invalid("review", "only the owner sets a task's review to any level")
	}
	if err := t.require("have its review changed", reviewChangeable...); err != nil {
		return t, nil, err
	}
	if t.review.Equal(choice) {
		return t, nil, nil
	}
	return t.changeReview(choice, at)
}

func (t Task) AskForReview(choice ReviewChoice, at time.Time) (Task, []Event, error) {
	if choice.by != ChosenByBuilder && choice.by != ChosenByEngine {
		return t, nil, invalid("review", "only the builder and the engine ask for more review")
	}
	if err := t.require("have its review raised", reviewChangeable...); err != nil {
		return t, nil, err
	}
	if !choice.Level().Above(t.review.Level()) {
		return t, nil, nil
	}
	return t.changeReview(choice.WithConsults(t.review.consults), at)
}

func (t Task) changeReview(choice ReviewChoice, at time.Time) (Task, []Event, error) {
	from := t.review.Level()
	t.review = choice
	return t, []Event{TaskReviewSet{TaskScope: TaskScope{TaskID: t.id}, From: from, To: choice.Level(), By: choice.by, Reason: choice.reason, Consults: consultRecords(choice.consults), At: at}}, nil
}

type TaskReviewSet struct {
	TaskScope
	From     ReviewLevel
	To       ReviewLevel
	By       ReviewChooser
	Reason   string
	Consults []ConsultRecord
	At       time.Time
}

func (TaskReviewSet) EventName() string { return "task.review_set" }

func (e TaskReviewSet) OccurredAt() time.Time { return e.At }

var (
	fullRaiseRules  = []GuardRule{GuardDeleted, GuardGutted, GuardReplaced}
	lightRaiseRules = []GuardRule{GuardOutsideScope, GuardNotDocument}
)

func RaiseReview(t Task, history []Event, receipts []Receipt) (ReviewChoice, bool) {
	handedInSince, failed := false, ""
	for _, e := range history[ownersLastChoice(history)+1:] {
		switch e := e.(type) {
		case TaskSubmitted:
			handedInSince = true
		case TaskChangesRequested:
			if handedInSince && failed == "" {
				failed = e.Gate
			}
		}
	}
	if !handedInSince {
		return ReviewChoice{}, false
	}
	level, reason := guardRaise(receipts, t.delivery)
	if failed != "" && ReviewLight.Above(level) {
		level, reason = ReviewLight, "An earlier hand-in of this task failed the "+failed+" check."
	}
	if !level.Above(t.review.Level()) {
		return ReviewChoice{}, false
	}
	return engineReview(level, reason), true
}

func ownersLastChoice(history []Event) int {
	for i := len(history) - 1; i >= 0; i-- {
		if set, ok := history[i].(TaskReviewSet); ok && set.By == ChosenByOwner {
			return i
		}
	}
	return -1
}

func guardRaise(receipts []Receipt, delivery Delivery) (ReviewLevel, string) {
	level, reason := ReviewNone, ""
	for _, r := range receipts {
		if !r.On(delivery) {
			continue
		}
		for _, e := range r.evidence {
			found := ReviewNone
			for _, rule := range e.Rules {
				switch {
				case slices.Contains(fullRaiseRules, rule.Rule):
					found = ReviewFull
				case slices.Contains(lightRaiseRules, rule.Rule) && found == ReviewNone:
					found = ReviewLight
				}
			}
			if !found.Above(level) {
				continue
			}
			level, reason = found, "The engine's guard noticed a change the task did not ask for."
			if len(e.Notes) > 0 {
				reason = e.Notes[0]
				if r.root != "" {
					reason = r.root.String() + ": " + reason
				}
			}
		}
	}
	return level, reason
}
