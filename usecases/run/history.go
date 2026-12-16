package run

import (
	"context"
	"errors"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultRunsPage = 50
	maxRunsPage     = 200
)

func (s *Service) History(ctx context.Context, persona domain.PersonaID, cursor uint64, limit int) (HistoryView, error) {
	if limit <= 0 {
		limit = defaultRunsPage
	}
	page, err := s.repo.RunsBefore(ctx, persona, cursor, min(limit, maxRunsPage))
	if err != nil {
		return HistoryView{}, err
	}
	view := HistoryView{Next: page.Next}
	for _, r := range page.Runs {
		view.Runs = append(view.Runs, viewOf(r))
	}
	return view, nil
}

func (s *Service) OpenApproval(ctx context.Context, id domain.ApprovalID) (PendingApproval, bool, error) {
	owner, err := s.repo.RunOfApproval(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return PendingApproval{}, false, nil
		}
		return PendingApproval{}, false, err
	}
	for _, a := range viewOf(owner).Approvals {
		if a.ID == id.String() {
			return PendingApproval{PersonaID: owner.PersonaID().String(), Approval: a}, true, nil
		}
	}
	return PendingApproval{}, false, nil
}
