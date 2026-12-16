package schedule

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type TaskRef struct {
	ID    domain.TaskID
	Title string
}

type HireNeed struct {
	Role       domain.Role
	Reason     string
	Tasks      []TaskRef
	Candidates []domain.PersonaID
}

func Needs(s Snapshot, waiting map[domain.TaskID]Reason) []HireNeed {
	byRole := map[domain.Role]*HireNeed{}
	var roles []domain.Role
	for _, t := range s.Tasks {
		ask := waiting[t.ID].Hire
		if ask.IsZero() {
			continue
		}
		need, seen := byRole[ask.Role]
		if !seen {
			need = &HireNeed{Role: ask.Role}
			byRole[ask.Role] = need
			roles = append(roles, ask.Role)
		}
		need.Tasks = append(need.Tasks, TaskRef{ID: t.ID, Title: t.Title})
		if ask.Persona != "" && !slices.Contains(need.Candidates, ask.Persona) {
			need.Candidates = append(need.Candidates, ask.Persona)
		}
	}
	order := domain.Roles()
	slices.SortStableFunc(roles, func(a, b domain.Role) int { return slices.Index(order, a) - slices.Index(order, b) })
	needs := make([]HireNeed, 0, len(roles))
	for _, role := range roles {
		need := *byRole[role]
		for _, c := range s.Candidates {
			if s.OfficeFull {
				break
			}
			if c.Role == role && !slices.Contains(need.Candidates, c.ID) {
				need.Candidates = append(need.Candidates, c.ID)
			}
		}
		need.Reason = reasonOf(role, len(need.Tasks))
		if s.OfficeFull {
			need.Candidates = nil
			need.Reason = strings.TrimSuffix(need.Reason, ".") + ", and the office has no free desk."
		}
		needs = append(needs, need)
	}
	return needs
}

func reasonOf(role domain.Role, tasks int) string {
	if tasks == 1 {
		return fmt.Sprintf("1 task is waiting for %s.", role.Indefinite())
	}
	return fmt.Sprintf("%d tasks are waiting for %s.", tasks, role.Indefinite())
}
