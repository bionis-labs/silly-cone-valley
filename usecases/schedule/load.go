package schedule

import (
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func Loads(s Snapshot, waiting map[domain.TaskID]Reason) []domain.RoleLoad {
	var loads []domain.RoleLoad
	for _, role := range domain.Roles() {
		if !slices.Contains(workingRoles, role) {
			continue
		}
		load := domain.RoleLoad{Role: role}
		for _, p := range s.Personas {
			if p.Role == role {
				load.People++
				if p.Busy {
					load.Busy++
				}
			}
		}
		for _, t := range s.Tasks {
			if t.Role == role && queued(t, s, waiting) {
				load.Waiting++
			}
		}
		if load.People > 0 || load.Waiting > 0 {
			loads = append(loads, load)
		}
	}
	return loads
}

func queued(t Task, s Snapshot, waiting map[domain.TaskID]Reason) bool {
	if t.Goal == "" || (t.State != domain.TaskStateReady && t.State != domain.TaskStateChangesRequested) {
		return false
	}
	reason, held := waiting[t.ID]
	return held && !reason.NeedsYou && membership(t, s.Goals).IsZero()
}

func (s *Service) Load(ctx context.Context) []domain.RoleLoad {
	reasons, snapshot := s.reasons(ctx)
	return Loads(snapshot, reasons)
}
