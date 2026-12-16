package domain

import (
	"cmp"
	"slices"
	"time"
)

type ColleagueFact struct {
	ID        PersonaID
	Free      bool
	WorkedIn  bool
	IdleSince time.Time
}

func RankColleagues(facts []ColleagueFact) []PersonaID {
	free := slices.DeleteFunc(slices.Clone(facts), func(f ColleagueFact) bool { return !f.Free })
	slices.SortStableFunc(free, func(a, b ColleagueFact) int {
		if a.WorkedIn != b.WorkedIn {
			if a.WorkedIn {
				return -1
			}
			return 1
		}
		if c := a.IdleSince.Compare(b.IdleSince); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	ids := make([]PersonaID, len(free))
	for i, f := range free {
		ids[i] = f.ID
	}
	return ids
}
