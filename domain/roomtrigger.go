package domain

import (
	"crypto/sha256"
	"slices"
	"strconv"
	"uuid"
)

type RoomTriggerKind string

const (
	RoomTriggerReviewPingPong RoomTriggerKind = "review_pingpong"
	RoomTriggerWorkBlock      RoomTriggerKind = "work_block"
	RoomTriggerMergeConflict  RoomTriggerKind = "merge_conflict"
	RoomTriggerOwner          RoomTriggerKind = "owner"
)

const conflictedMergesToOpenARoom = 2

type RoomTrigger struct {
	Kind        RoomTriggerKind
	TaskID      TaskID
	OtherTaskID TaskID
	GoalID      GoalID
	ProjectID   ProjectID
	Attempt     int
}

func (t RoomTrigger) validate() error {
	if t.Kind == RoomTriggerOwner {
		if t != (RoomTrigger{Kind: RoomTriggerOwner}) {
			return invalid("trigger", "an owner room names no task, goal, project or attempt")
		}
		return nil
	}
	if t.Kind != RoomTriggerReviewPingPong && t.Kind != RoomTriggerWorkBlock && t.Kind != RoomTriggerMergeConflict {
		return invalid("trigger", "has an unknown kind")
	}
	if !canonicalUUID(string(t.TaskID)) {
		return invalid("trigger", "needs the task that is stuck")
	}
	if !canonicalUUID(string(t.GoalID)) {
		return invalid("trigger", "needs the goal of the task")
	}
	if !canonicalUUID(string(t.ProjectID)) {
		return invalid("trigger", "needs the project of the task")
	}
	if t.Attempt < 1 {
		return invalid("trigger", "needs the attempt the task was on")
	}
	return t.validateOther()
}

func (t RoomTrigger) validateOther() error {
	if t.Kind == RoomTriggerReviewPingPong {
		if t.OtherTaskID != "" {
			return invalid("trigger", "a review ping-pong has no other task")
		}
		return nil
	}
	if !canonicalUUID(string(t.OtherTaskID)) || t.OtherTaskID == t.TaskID {
		return invalid("trigger", "needs another task than the stuck one")
	}
	return nil
}

func (t RoomTrigger) DerivedID() (RoomID, bool) {
	if t.Kind == RoomTriggerOwner {
		return "", false
	}
	sum := sha256.Sum256([]byte("scv-room\x00" + string(t.Kind) + "\x00" + t.TaskID.String() + "\x00" + strconv.Itoa(t.Attempt)))
	var id uuid.UUID
	copy(id[:], sum[:16])
	id[6] = id[6]&0x0f | 0x50
	id[8] = id[8]&0x3f | 0x80
	return RoomID(id.String()), true
}

func MainReviews(receipts []Receipt) []Receipt {
	return slices.DeleteFunc(slices.Clone(receipts), func(r Receipt) bool { return r.review.verdict == "" || r.gate.text != reviewGateName })
}

func ReviewPingPong(receipts []Receipt) []string {
	reviews := MainReviews(receipts)
	if len(reviews) < 2 {
		return nil
	}
	older, newer := reviews[len(reviews)-2], reviews[len(reviews)-1]
	if older.review.verdict != ReviewChangesRequested || newer.review.verdict != ReviewChangesRequested || older.subject.commit == newer.subject.commit {
		return nil
	}
	var shared []string
	for _, f := range newer.review.findings {
		if !slices.Contains(shared, f.Category) && slices.ContainsFunc(older.review.findings, func(o Finding) bool { return o.Category == f.Category }) {
			shared = append(shared, f.Category)
		}
	}
	return shared
}

func canonicalUUID(s string) bool {
	parsed, err := parseUUID("id", s)
	return err == nil && parsed == s
}

func ConflictStreak(history []Event, pending []string) bool {
	if len(pending) == 0 {
		return false
	}
	streak := 1
	for _, e := range slices.Backward(history) {
		failed, isFailure := e.(TaskMergeFailed)
		_, merged := e.(TaskMerged)
		if merged || isFailure && !slices.ContainsFunc(failed.Conflicts, func(path string) bool { return slices.Contains(pending, path) }) {
			break
		}
		if isFailure {
			streak++
		}
	}
	return streak >= conflictedMergesToOpenARoom
}

func NewestReviewIs(receipts []Receipt, subject Subject) bool {
	for _, r := range slices.Backward(receipts) {
		if r.review.verdict != "" {
			return r.subject == subject
		}
	}
	return false
}
