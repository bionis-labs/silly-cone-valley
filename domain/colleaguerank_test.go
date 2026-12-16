package domain_test

import (
	"testing"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestRankColleagues(t *testing.T) {
	base := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		facts []domain.ColleagueFact
		want  []domain.PersonaID
	}{
		{"busy ones are left out", []domain.ColleagueFact{{ID: "a"}, {ID: "b", Free: true}}, []domain.PersonaID{"b"}},
		{"someone who worked in the project comes first", []domain.ColleagueFact{
			{ID: "a", Free: true, IdleSince: base},
			{ID: "b", Free: true, WorkedIn: true, IdleSince: base.Add(time.Hour)},
		}, []domain.PersonaID{"b", "a"}},
		{"idle longest comes next", []domain.ColleagueFact{
			{ID: "a", Free: true, IdleSince: base.Add(time.Hour)},
			{ID: "b", Free: true, IdleSince: base},
		}, []domain.PersonaID{"b", "a"}},
		{"never worked counts as idle longest", []domain.ColleagueFact{
			{ID: "a", Free: true, IdleSince: base},
			{ID: "b", Free: true},
		}, []domain.PersonaID{"b", "a"}},
		{"ties go to the smaller id", []domain.ColleagueFact{{ID: "b", Free: true}, {ID: "a", Free: true}}, []domain.PersonaID{"a", "b"}},
		{"nobody", nil, []domain.PersonaID{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := domain.RankColleagues(c.facts)
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("got %v, want %v", got, c.want)
				}
			}
		})
	}
}
