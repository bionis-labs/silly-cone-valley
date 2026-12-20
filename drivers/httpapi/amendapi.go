package httpapi

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type amendItemPayload struct {
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Objective   string   `json:"objective"`
	Criteria    []string `json:"criteria"`
	Constraints []string `json:"constraints"`
	Scope       []string `json:"scope"`
	Kind        string   `json:"kind"`
	Role        string   `json:"role"`
	Size        string   `json:"size"`
	DependsOn   []string `json:"depends_on"`
	Review      string   `json:"review"`
	ReviewWhy   string   `json:"review_reason"`
}

type amendPayload struct {
	GoalID string             `json:"goal_id"`
	Reason string             `json:"reason"`
	Brief  string             `json:"brief"`
	Add    []amendItemPayload `json:"add"`
	Drop   []string           `json:"drop"`
}

func (p amendPayload) input() domain.AmendmentInput {
	in := domain.AmendmentInput{Reason: p.Reason, Brief: p.Brief, Drop: p.Drop}
	for _, item := range p.Add {
		in.Add = append(in.Add, domain.PlanItemInput{
			Key: item.Key, Kind: item.Kind, Role: item.Role, Size: item.Size, DependsOn: item.DependsOn,
			Contract: domain.ContractInput{Title: item.Title, Objective: item.Objective, Criteria: item.Criteria, Constraints: item.Constraints, Scope: item.Scope},
			Review:   domain.ReviewChoiceInput{Level: item.Review, Reason: item.ReviewWhy},
		})
	}
	return in
}

type rejectAmendmentPayload struct {
	GoalID string `json:"goal_id"`
	Note   string `json:"note"`
}

func (s *Server) amendGoal(ctx context.Context, p amendPayload) (any, error) {
	view, err := s.opts.Goal.Amend(ctx, p.GoalID, p.input())
	if err != nil {
		return nil, err
	}
	return toGoalDTO(view), nil
}

func (s *Server) rejectAmendment(ctx context.Context, p rejectAmendmentPayload) (any, error) {
	view, err := s.opts.Goal.RejectAmendment(ctx, p.GoalID, p.Note)
	if err != nil {
		return nil, err
	}
	return toGoalDTO(view), nil
}
