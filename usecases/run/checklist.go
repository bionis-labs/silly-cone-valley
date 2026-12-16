package run

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) WithChecklists(checklists Checklists) *Service {
	s.checklists = checklists
	return s
}

func (s *Service) checklistOf(ctx context.Context, a *actor) string {
	if s.checklists == nil || !domain.KeepsChecklist(a.gateway) {
		return ""
	}
	list, err := s.checklists.Checklist(ctx, a.runID)
	if err != nil {
		s.settings.Logger.Warn("run: the checklist could not be read, the run starts without it", "run", a.runID.String(), "error", err)
		return ""
	}
	return domain.ProgressSection(a.runID, list)
}
