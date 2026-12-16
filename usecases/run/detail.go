package run

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

const (
	defaultHistoryLimit = 500
	maxHistoryLimit     = 1000
)

type RunDetail struct {
	Run    RunView
	Events []feed.Entry
	More   bool
}

func (s *Service) Detail(ctx context.Context, runID string, after uint64, limit int) (RunDetail, error) {
	id, err := domain.ParseRunID(runID)
	if err != nil {
		return RunDetail{}, err
	}
	if limit <= 0 {
		limit = defaultHistoryLimit
	}
	limit = min(limit, maxHistoryLimit)
	r, err := s.getRun(ctx, id)
	if err != nil {
		return RunDetail{}, err
	}
	events, err := s.repo.RunHistory(ctx, id, after, limit+1)
	if err != nil {
		return RunDetail{}, err
	}
	more := len(events) > limit
	return RunDetail{Run: viewOf(r), Events: events[:min(len(events), limit)], More: more}, nil
}
