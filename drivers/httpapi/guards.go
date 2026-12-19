package httpapi

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type guarded struct {
	text     string
	persona  domain.PersonaID
	approval domain.ApprovalID
}

func (s *Server) guardOf(ctx context.Context, req commandRequest) (*guarded, error) {
	if !domain.IsGuarded(req.Type) {
		return nil, nil
	}
	facts, confirm, err := s.guardFacts(ctx, req)
	if err != nil || !domain.NeedsConfirmation(req.Type, facts) {
		return nil, err
	}
	return &guarded{text: domain.Confirm(req.Type, confirm), persona: facts.Persona, approval: facts.Approval}, nil
}

func (s *Server) guardFacts(ctx context.Context, req commandRequest) (domain.GuardFacts, domain.ConfirmFacts, error) {
	switch req.Type {
	case "goal.ship":
		return s.shipFacts(ctx, req)
	case "task.approve":
		return s.taskFacts(ctx, req)
	case "approval.decide":
		return s.decideFacts(ctx, req)
	case "project.set_auto_approval":
		return s.autoApprovalFacts(ctx, req)
	case "phone.pair_allow":
		return s.pairingFacts(req)
	case "phone.remove":
		return s.phoneRemovalFacts(ctx, req)
	}
	return domain.GuardFacts{}, domain.ConfirmFacts{}, fmt.Errorf("httpapi: %s is in the guarded table but has no facts", req.Type)
}

func changedRoots(delivery []task.DeliveryView) (roots, folders []string) {
	for _, d := range delivery {
		switch {
		case d.Changes != nil:
			folders = append(folders, d.Root)
		case d.Commit != "":
			roots = append(roots, d.Root)
		}
	}
	return roots, folders
}

func payloadOf[P any](req commandRequest) (P, error) {
	var p P
	if err := decodeStrict(nonEmpty(req.Payload), &p); err != nil {
		return p, fmt.Errorf("%w: the payload of %s does not match", domain.ErrInvalid, req.Type)
	}
	return p, nil
}

func nonEmpty(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte("{}")
	}
	return raw
}

func (s *Server) shipFacts(ctx context.Context, req commandRequest) (domain.GuardFacts, domain.ConfirmFacts, error) {
	p, err := payloadOf[shipPayload](req)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	stage, err := s.deliveryStageOf(ctx, p.Stage)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	view, err := s.opts.Goal.Get(ctx, p.GoalID)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	return domain.GuardFacts{}, domain.ConfirmFacts{Project: s.projectName(ctx, view.Project), Branch: view.Branch, Brief: view.Brief, Roots: view.ShipRoots, Folders: view.FolderRoots, Stage: stage}, nil
}

func (s *Server) taskFacts(ctx context.Context, req commandRequest) (domain.GuardFacts, domain.ConfirmFacts, error) {
	p, err := payloadOf[approvePayloadTask](req)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	stage, err := s.deliveryStageOf(ctx, p.Stage)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	view, err := s.opts.Task.Get(ctx, p.TaskID)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	roots, folders := changedRoots(view.Delivery)
	return domain.GuardFacts{}, domain.ConfirmFacts{Task: view.Title, Roots: roots, Folders: folders, Stage: stage}, nil
}

func (s *Server) projectName(ctx context.Context, id string) string {
	board, err := s.opts.Task.Board(ctx)
	if err != nil {
		return id
	}
	for _, project := range board.Projects {
		if project.ID == id {
			return project.Name
		}
	}
	return id
}

func (s *Server) personaName(ctx context.Context, id string) string {
	if id == "" {
		return ""
	}
	view, err := s.opts.Roster.Get(ctx, id)
	if err != nil {
		return id
	}
	return view.Name
}

func (s *Server) decideFacts(ctx context.Context, req commandRequest) (domain.GuardFacts, domain.ConfirmFacts, error) {
	p, err := payloadOf[decidePayload](req)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	id, idErr := domain.ParseApprovalID(p.ApprovalID)
	decision, decisionErr := domain.ParseApprovalDecision(p.Decision)
	if idErr != nil || decisionErr != nil || decision == domain.ApprovalDenied {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, nil
	}
	pending, found, err := s.opts.Run.OpenApproval(ctx, id)
	if err != nil || !found {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	a := pending.Approval
	if !domain.CardPublishes(a.Tool, []byte(a.Input)) {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, nil
	}
	facts := domain.ConfirmFacts{Persona: s.personaName(ctx, pending.PersonaID), Tool: a.Tool, Value: domain.ConfirmValue(a.Tool, []byte(a.Input))}
	return domain.GuardFacts{Publishes: true, Persona: domain.PersonaID(pending.PersonaID), Approval: id}, facts, nil
}

func (s *Server) autoApprovalFacts(ctx context.Context, req commandRequest) (domain.GuardFacts, domain.ConfirmFacts, error) {
	p, err := payloadOf[autoApprovalPayload](req)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	after, err := domain.ParseAutoApprovalSettings(p.settings())
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	board, err := s.opts.Task.Board(ctx)
	if err != nil {
		return domain.GuardFacts{}, domain.ConfirmFacts{}, err
	}
	for _, project := range board.Projects {
		if project.ID != p.ProjectID {
			continue
		}
		before, err := domain.ParseAutoApprovalSettings(project.AutoApproval)
		if err != nil {
			before = domain.AutoApprovalSettings{}
		}
		if p.HoldSeconds == nil {
			after = after.KeepingHoldOf(before)
		}
		return domain.GuardFacts{WidensAutoApproval: domain.WidensAutoApproval(before, after)}, domain.ConfirmFacts{Project: project.Name, AutoBefore: before.Input(), AutoAfter: after.Input()}, nil
	}
	return domain.GuardFacts{}, domain.ConfirmFacts{}, nil
}
