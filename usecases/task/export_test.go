package task

import "github.com/bionis-labs/silly-cone-valley/domain"

func (s *Service) SpyOnClaims(spy func(tasks []domain.Task, stop func() bool) domain.ClaimsReport) {
	s.compare = spy
}
