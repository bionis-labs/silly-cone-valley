package goal

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const approvalPage = 500

type Approval struct {
	Goal GoalView
	At   time.Time
	Host domain.PersonaID
	By   domain.Approver
	Note string
}

func (s *Service) Approved(ctx context.Context) ([]Approval, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return nil, err
	}
	var out []Approval
	var host domain.PersonaID
	for _, g := range board.Goals {
		if len(g.Tasks()) == 0 {
			continue
		}
		approvals, err := s.approvalsOf(ctx, g.ID())
		if err != nil {
			return nil, err
		}
		if len(approvals) == 0 {
			continue
		}
		if host == "" {
			if host, err = s.host(ctx); err != nil {
				return nil, err
			}
		}
		view, err := s.view(ctx, g)
		if err != nil {
			return nil, err
		}
		for _, approved := range approvals {
			out = append(out, Approval{Goal: view, At: approved.At, Host: host, By: approved.By, Note: approved.Note})
		}
	}
	return out, nil
}

func (s *Service) approvalsOf(ctx context.Context, id domain.GoalID) ([]domain.GoalApproved, error) {
	var approvals []domain.GoalApproved
	var after uint64
	for {
		page, err := s.store.GoalHistory(ctx, id, after, approvalPage)
		if err != nil {
			return nil, err
		}
		for _, e := range page {
			if approved, ok := e.Event.(domain.GoalApproved); ok {
				approvals = append(approvals, approved)
			}
			after = e.Seq
		}
		if len(page) < approvalPage {
			return approvals, nil
		}
	}
}
