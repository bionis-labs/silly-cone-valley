package run

import (
	"context"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (a *actor) backgroundWork() []domain.BackgroundWork {
	if work := a.background.Load(); work != nil {
		return *work
	}
	return nil
}

func (s *Service) StopBackground(ctx context.Context, runID, workID string) error {
	id, err := domain.ParseRunID(runID)
	if err != nil {
		return err
	}
	a, err := s.actorOf(ctx, id)
	if err != nil {
		return err
	}
	session, ok := a.session.(BackgroundStopper)
	running := slices.ContainsFunc(a.backgroundWork(), func(w domain.BackgroundWork) bool { return w.ID == workID })
	if !ok || !running {
		return fmt.Errorf("%w: that is not running any more", domain.ErrConflict)
	}
	return session.StopBackground(ctx, workID)
}
