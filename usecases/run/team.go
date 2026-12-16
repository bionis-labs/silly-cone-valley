package run

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) WithTeam(team Team) *Service {
	s.team = team
	return s
}

func (s *Service) teamGuidance(ctx context.Context, gateway []string, own domain.Role) string {
	var counts map[domain.Role]int
	if s.team != nil {
		got, err := s.team.Counts(ctx)
		if err != nil {
			s.settings.Logger.Warn("run: who is on the floor could not be read, the directory goes without counts", "error", err)
		} else {
			counts = got
		}
	}
	text := domain.TeamGuidance(gateway, counts, own)
	if text == "" {
		return ""
	}
	return "\n\n" + text
}
