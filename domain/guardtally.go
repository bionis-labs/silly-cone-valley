package domain

import "slices"

const GuardReplaced GuardRule = "protected_replaced"

type RuleCount struct {
	Rule  GuardRule
	Count int
}

var tallyOrder = []GuardRule{GuardDeleted, GuardReplaced, GuardGutted, GuardOutsideScope, GuardNotDocument, GuardNotReport}

func NotesOf(receipts []Receipt, delivery Delivery) []string {
	var notes []string
	for _, r := range receipts {
		if !r.On(delivery) {
			continue
		}
		for _, e := range r.evidence {
			for _, note := range e.Notes {
				if r.root != "" {
					note = r.root.String() + ": " + note
				}
				if !slices.Contains(notes, note) {
					notes = append(notes, note)
				}
			}
		}
	}
	return notes
}

func TallyGuard(spec GuardSpec, changes []FileChange, violations []Violation) []RuleCount {
	counts := map[GuardRule]int{}
	for _, v := range violations {
		counts[v.Rule]++
	}
	deleted := map[int]int{}
	added := map[int]int{}
	for _, c := range changes {
		group := slices.IndexFunc(spec.protected, func(p PathPattern) bool { return p.Matches(c.Path) })
		switch {
		case group < 0:
		case c.Kind == ChangeDeleted:
			deleted[group]++
		case c.Kind == ChangeAdded:
			added[group]++
		}
	}
	for group, gone := range deleted {
		counts[GuardReplaced] += min(gone, added[group])
	}
	var tally []RuleCount
	for _, rule := range tallyOrder {
		if counts[rule] > 0 {
			tally = append(tally, RuleCount{Rule: rule, Count: counts[rule]})
		}
	}
	return tally
}
