package domain

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

func (g Goal) Amendment() (Amendment, bool) { return g.pending, !g.pending.Empty() }

func (g Goal) Amendable() bool { return g.state == GoalStateRunning || g.state == GoalStateReadyToShip }

func (g Goal) TaskOf(key PlanKey) (TaskID, bool) {
	if len(g.tasks) != len(g.plan.items) {
		return "", false
	}
	index := slices.IndexFunc(g.plan.items, func(item PlanItem) bool { return item.key == key })
	if index < 0 {
		return "", false
	}
	return g.tasks[index], true
}

func (g Goal) requireAmendable(action string) error {
	if !g.Amendable() {
		return conflict("a " + string(g.state) + " goal cannot " + action)
	}
	return nil
}

func (g Goal) ProposeAmendment(a Amendment, verdict AutoApprovalVerdict, at time.Time) (Goal, []Event, error) {
	if err := g.requireAmendable("be amended"); err != nil {
		return g, nil, err
	}
	switch {
	case !g.pending.Empty():
		return g, nil, conflict("an amendment of this goal already waits to be decided")
	case a.Empty():
		return g, nil, invalid("amendment", "comes from the amendment rule")
	}
	g.pending = a
	g.check, g.checkedAt, g.heldUntil = AutoApprovalVerdict{}, time.Time{}, time.Time{}
	events := []Event{GoalAmendmentProposed{GoalID: g.id, Amendment: a.Input(), At: at}}
	if !verdict.checked {
		return g, events, nil
	}
	g.check, g.checkedAt = AutoApprovalVerdict{checked: true, reason: verdict.reason}, at.Round(0)
	if verdict.Qualifies() {
		g.heldUntil = at.Round(0).Add(verdict.hold)
		events = append(events, GoalAutoApprovalHeld{GoalID: g.id, Until: g.heldUntil, At: at})
	}
	return g, events, nil
}

func (g Goal) RejectAmendment(note string, at time.Time) (Goal, []Event, error) {
	if g.pending.Empty() {
		return g, nil, conflict("this goal has no amendment waiting to be decided")
	}
	if note = strings.TrimSpace(note); note != "" {
		var err error
		if note, err = boundedText("note", note, maxNoteRunes); err != nil {
			return g, nil, err
		}
	}
	g = g.withoutPending()
	return g, []Event{GoalAmendmentRejected{GoalID: g.id, Note: note, At: at}}, nil
}

func (g Goal) withoutPending() Goal {
	g.pending, g.check, g.checkedAt, g.heldUntil = Amendment{}, AutoApprovalVerdict{}, time.Time{}, time.Time{}
	return g
}

func (g Goal) Amend(a Amendment, tasks []TaskID, at time.Time) (Goal, []Event, error) {
	waiting := g
	if len(g.plan.items)+len(g.pending.added)+len(a.added) > maxGoalTasks {
		return g, nil, invalid("add", "would give the goal more than "+strconv.Itoa(maxGoalTasks)+" tasks with the change that waits")
	}
	for _, added := range a.added {
		if slices.ContainsFunc(g.pending.added, func(item PlanItem) bool { return item.key == added.key }) {
			return g, nil, invalid("add", "the key "+strconv.Quote(added.key.String())+" is already used by a task of the change that waits")
		}
	}
	g, events, err := g.amend(a, tasks, ApprovedByOwner, "", at)
	if err != nil {
		return waiting, nil, err
	}
	g.pending, g.check, g.checkedAt, g.heldUntil = waiting.pending, waiting.check, waiting.checkedAt, waiting.heldUntil
	return g, events, nil
}

func (g Goal) CheckAmendment(states map[PlanKey]TaskState) error {
	return checkAmendedDependencies(g.plan, g.pending, states)
}

func (g Goal) ApproveAmendment(tasks []TaskID, at time.Time) (Goal, []Event, error) {
	if g.pending.Empty() {
		return g, nil, conflict("this goal has no amendment waiting to be decided")
	}
	return g.amend(g.pending, tasks, ApprovedByOwner, "", at)
}

func (g Goal) ApproveHeldAmendment(tasks []TaskID, host Name, at time.Time) (Goal, []Event, error) {
	switch {
	case g.pending.Empty():
		return g, nil, conflict("this goal has no amendment waiting to be decided")
	case !g.Held():
		return g, nil, conflict("this amendment is not waiting to be approved automatically")
	case at.Before(g.heldUntil):
		return g, nil, conflict("the hold of this amendment has not ended yet")
	case host.String() == "":
		return g, nil, invalid("host", "names the host who proposed the amendment")
	}
	return g.amend(g.pending, tasks, ApprovedByEngine, AmendmentNote(g.pending, host), at)
}

func AmendmentNote(a Amendment, host Name) string {
	return autoApprovalNotePart + host.String() + ": " + strconv.Itoa(len(a.added)) + " added, " + strconv.Itoa(len(a.dropped)) + " dropped, rule: " + AutoApprovalRule
}

func (g Goal) amend(a Amendment, tasks []TaskID, by Approver, note string, at time.Time) (Goal, []Event, error) {
	if err := g.requireAmendable("be amended"); err != nil {
		return g, nil, err
	}
	switch {
	case a.Empty():
		return g, nil, invalid("amendment", "changes nothing")
	case len(tasks) != len(a.added):
		return g, nil, invalid("tasks", "needs one task id for each of the "+strconv.Itoa(len(a.added))+" added items")
	case slices.Contains(tasks, ""):
		return g, nil, invalid("tasks", "has an empty task id")
	case hasDuplicates(tasks) || slices.ContainsFunc(tasks, func(id TaskID) bool { return slices.Contains(g.tasks, id) }):
		return g, nil, invalid("tasks", "has a task id the goal already has")
	case len(g.plan.items)+len(a.added) > maxGoalTasks:
		return g, nil, invalid("add", "would give the goal more than "+strconv.Itoa(maxGoalTasks)+" tasks")
	}
	for _, added := range a.added {
		if slices.ContainsFunc(g.plan.items, func(item PlanItem) bool { return item.key == added.key }) {
			return g, nil, invalid("add", "the key "+strconv.Quote(added.key.String())+" is already used by a task of this goal")
		}
	}
	g = g.withoutPending()
	g.plan.items = append(slices.Clone(g.plan.items), a.added...)
	g.tasks = append(slices.Clone(g.tasks), tasks...)
	if brief, changed := a.Brief(); changed {
		g.brief = brief
	}
	if len(a.added) > 0 {
		g.state = GoalStateRunning
	}
	return g, []Event{GoalAmended{GoalID: g.id, Amendment: a.Input(), TaskIDs: slices.Clone(tasks), By: by, Note: note, At: at}}, nil
}
