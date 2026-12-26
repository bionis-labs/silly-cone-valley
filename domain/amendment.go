package domain

import (
	"slices"
	"strconv"
	"strings"
)

type AmendmentInput struct {
	Reason string
	Brief  string
	Add    []PlanItemInput
	Drop   []string
}

type Amendment struct {
	reason  string
	brief   Brief
	added   []PlanItem
	dropped []PlanKey
}

func (a Amendment) Reason() string { return a.reason }

func (a Amendment) Brief() (Brief, bool) { return a.brief, a.brief.text != "" }

func (a Amendment) Added() []PlanItem { return slices.Clone(a.added) }

func (a Amendment) Dropped() []PlanKey { return slices.Clone(a.dropped) }

func (a Amendment) Input() AmendmentInput {
	in := AmendmentInput{Reason: a.reason, Brief: a.brief.text}
	in.Add = Plan{items: a.added}.Input().Items
	for _, key := range a.dropped {
		in.Drop = append(in.Drop, key.String())
	}
	return in
}

func (a Amendment) Empty() bool { return a.reason == "" }

func unstartedStates(state TaskState) bool {
	switch state {
	case TaskStateDraft, TaskStateReady, TaskStateDeferred, TaskStateFrozen:
		return true
	}
	return false
}

func ParseAmendment(plan Plan, states map[PlanKey]TaskState, in AmendmentInput) (Amendment, error) {
	return parseAmendment(plan, states, in, proposedItemRules, true)
}

func restoreAmendment(plan Plan, in AmendmentInput) (Amendment, error) {
	return parseAmendment(plan, nil, in, storedItemRules, false)
}

func parseAmendment(plan Plan, states map[PlanKey]TaskState, in AmendmentInput, rules itemRules, proposed bool) (Amendment, error) {
	reason, err := boundedText("reason", in.Reason, maxNoteRunes)
	if err != nil {
		return Amendment{}, err
	}
	a := Amendment{reason: reason}
	if strings.TrimSpace(in.Brief) != "" {
		if a.brief, err = ParseBrief(in.Brief); err != nil {
			return Amendment{}, err
		}
	}
	if len(in.Add) == 0 && len(in.Drop) == 0 && a.brief.text == "" {
		return Amendment{}, invalid("amendment", "changes nothing: add tasks, drop tasks or give a new brief")
	}
	if a.dropped, err = parseDrops(plan, states, in.Drop); err != nil {
		return Amendment{}, err
	}
	if a.added, err = parseAdditions(plan, in.Add, rules, proposed); err != nil {
		return Amendment{}, err
	}
	if proposed {
		if err := checkAmendedDependencies(plan, a, states); err != nil {
			return Amendment{}, err
		}
	}
	return a, nil
}

func parseDrops(plan Plan, states map[PlanKey]TaskState, raw []string) ([]PlanKey, error) {
	var dropped []PlanKey
	for _, text := range raw {
		key := PlanKey(text)
		index := slices.IndexFunc(plan.items, func(item PlanItem) bool { return item.key == key })
		switch {
		case index < 0:
			return nil, invalid("drop", strconv.Quote(clip(text, maxKeyEcho))+" is not a task of this goal")
		case slices.Contains(dropped, key):
			return nil, invalid("drop", "lists "+strconv.Quote(text)+" twice")
		case states == nil:
		case !unstartedStates(states[key]):
			return nil, invalid("drop", strconv.Quote(text)+" is "+string(states[key])+", and only a task that has not started can be dropped")
		}
		dropped = append(dropped, key)
	}
	return dropped, nil
}

func parseAdditions(plan Plan, add []PlanItemInput, rules itemRules, proposed bool) ([]PlanItem, error) {
	if len(add) == 0 {
		return nil, nil
	}
	if proposed && len(add) > maxPlanItems {
		return nil, invalid("add", "has "+strconv.Itoa(len(add))+" tasks and at most "+strconv.Itoa(maxPlanItems)+" are allowed at a time")
	}
	combined := plan.Input()
	combined.Items = append(combined.Items, add...)
	amended, err := parsePlan(combined, rules, proposed, maxGoalTasks)
	if err != nil {
		return nil, err
	}
	return slices.Clone(amended.items[len(plan.items):]), nil
}

func checkAmendedDependencies(plan Plan, a Amendment, states map[PlanKey]TaskState) error {
	gone := func(key PlanKey) bool { return slices.Contains(a.dropped, key) || states[key] == TaskStateCancelled }
	for _, item := range a.added {
		for _, dep := range item.dependsOn {
			if gone(dep) {
				return invalid("add", "the task "+strconv.Quote(item.key.String())+" would wait for "+strconv.Quote(dep.String())+", which is dropped or cancelled and never finishes")
			}
		}
	}
	for _, item := range plan.items {
		if gone(item.key) || states[item.key].Terminal() {
			continue
		}
		for _, dep := range item.dependsOn {
			if slices.Contains(a.dropped, dep) {
				return invalid("drop", "the task "+strconv.Quote(item.key.String())+" waits for "+strconv.Quote(dep.String())+", so drop it as well or keep "+strconv.Quote(dep.String()))
			}
		}
	}
	return nil
}
