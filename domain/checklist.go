package domain

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxEvidenceRunes = 4000

type ChecklistEntry struct {
	Criterion string
	Met       bool
	Evidence  string
}

type Checklist struct{ entries []ChecklistEntry }

func ParseChecklist(criteria []Criterion, entries []ChecklistEntry) (Checklist, error) {
	if len(entries) != len(criteria) {
		return Checklist{}, invalid("checklist", "must have exactly one entry for each acceptance criterion")
	}
	parsed := make([]ChecklistEntry, 0, len(entries))
	for _, criterion := range criteria {
		i := slices.IndexFunc(entries, func(e ChecklistEntry) bool { return e.Criterion == criterion.ID })
		if i < 0 {
			return Checklist{}, invalid("checklist", "has no entry for "+criterion.ID)
		}
		evidence := strings.TrimSpace(entries[i].Evidence)
		if evidence == "" || utf8.RuneCountInString(evidence) > maxEvidenceRunes {
			return Checklist{}, invalid("checklist", "needs 1 to "+strconv.Itoa(maxEvidenceRunes)+" characters of evidence for "+criterion.ID)
		}
		parsed = append(parsed, ChecklistEntry{Criterion: criterion.ID, Met: entries[i].Met, Evidence: evidence})
	}
	return Checklist{entries: parsed}, nil
}

func (c Checklist) Entries() []ChecklistEntry { return slices.Clone(c.entries) }

func (c Checklist) Unmet() []string {
	var unmet []string
	for _, e := range c.entries {
		if !e.Met {
			unmet = append(unmet, e.Criterion)
		}
	}
	return unmet
}
