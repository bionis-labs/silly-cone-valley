package roster

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type MakeHostInput struct {
	PersonaID   string
	OldHostRole string
}

type HostChange struct {
	NewHost    PersonaView
	OldHost    PersonaView
	WaitingFor []string
}

func (s *Service) MakeHost(ctx context.Context, in MakeHostInput) (HostChange, error) {
	id, err := domain.ParsePersonaID(in.PersonaID)
	if err != nil {
		return HostChange{}, err
	}
	if s.activity == nil {
		return HostChange{}, errors.New("roster: no activity source is wired")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		return HostChange{}, fmt.Errorf("roster: read roster: %w", err)
	}
	incoming, found := findPersona(snap.Personas, id)
	if !found {
		return HostChange{}, domain.NotFound("persona", id)
	}
	if incoming.Role() == domain.RoleHost {
		return HostChange{}, &RefusedError{Reason: incoming.Name().String() + " is already the host."}
	}
	oldRole := cmp.Or(domain.Role(in.OldHostRole), incoming.Role())
	current, incoming, err := domain.CheckHostSwap(snap.Personas, id, oldRole)
	if err == nil {
		err = current.SuggestionsHoldSwap()
	}
	if err != nil {
		return HostChange{}, refused(err)
	}
	change, err := s.trySwap(ctx, snap, current, incoming, oldRole)
	if err != nil || len(change.WaitingFor) == 0 {
		return change, refused(err)
	}
	ids := []domain.PersonaID{id}
	if previous, pending := domain.PendingHostSwap(snap.Personas); pending && previous.ID() != id {
		ids = append(ids, previous.ID())
	}
	queued, err := s.repo.UpdatePersonas(ctx, ids, func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		next, events := rows[0].WaitToHost(oldRole, s.now())
		next, kept := next.StayOnFloor(domain.DropMadeHost, s.now())
		changed := []domain.Persona{next}
		events = append(events, kept...)
		for _, previous := range rows[1:] {
			replaced, dropped := previous.DropHostSwap(domain.DropReplaced, "", s.now())
			changed = append(changed, replaced)
			events = append(dropped, events...)
		}
		return changed, events, nil
	})
	if err != nil {
		return HostChange{}, fmt.Errorf("roster: queue the host swap: %w", err)
	}
	change.NewHost = viewOf(queued[0])
	return change, nil
}

func (s *Service) trySwap(ctx context.Context, snap Snapshot, current, incoming domain.Persona, oldRole domain.Role) (HostChange, error) {
	waiting, err := s.swapWaitsFor(ctx, current, incoming)
	if err != nil {
		return HostChange{}, err
	}
	if len(waiting) == 0 {
		swapped, applied, err := s.applySwap(ctx, snap, current, incoming, oldRole)
		if err != nil || applied {
			return swapped, err
		}
		waiting = []string{current.Name().String()}
	}
	return HostChange{NewHost: viewOf(incoming), OldHost: viewOf(current), WaitingFor: waiting}, nil
}

func (s *Service) swapWaitsFor(ctx context.Context, current, incoming domain.Persona) ([]string, error) {
	hostBusy, err := s.busy(ctx, current, engagedAtAll)
	if err != nil {
		return nil, err
	}
	hostBusy = hostBusy || current.SuggestionsHoldSwap() != nil
	if !hostBusy {
		ran, err := s.activity.WhileNotPlanning(ctx, func() error { return nil })
		if err != nil {
			return nil, err
		}
		hostBusy = !ran
	}
	incomingBusy, err := s.busy(ctx, incoming, engagedAtAll)
	if err != nil {
		return nil, err
	}
	var waiting []string
	if hostBusy {
		waiting = append(waiting, current.Name().String())
	}
	if incomingBusy {
		waiting = append(waiting, incoming.Name().String())
	}
	return waiting, nil
}

func engagedAtAll(e domain.Engagement) bool { return e != domain.EngagementNone }

func (s *Service) applySwap(ctx context.Context, snap Snapshot, current, incoming domain.Persona, oldRole domain.Role) (HostChange, bool, error) {
	planned, err := domain.SwapHost(snap.Personas, incoming.ID(), oldRole, s.now())
	if err != nil {
		return HostChange{}, false, err
	}
	read := []domain.PersonaID{incoming.ID(), current.ID()}
	if previous, pending := domain.PendingHostSwap(snap.Personas); pending && previous.ID() != incoming.ID() {
		read = append(read, previous.ID())
	}
	var change HostChange
	applied := false
	_, err = s.activity.WhileIdle(ctx, read[:2], func() error {
		if engaged, err := s.engaged(ctx, read[:2], engagedAtAll); err != nil || engaged {
			return err
		}
		_, err := s.activity.WhileNotPlanning(ctx, func() error {
			swapped, err := s.commitWithPins(ctx, snap, []domain.Persona{planned.NewHost, planned.OldHost}, read, func(rows map[domain.PersonaID]domain.Persona) ([]domain.Persona, []domain.Event, error) {
				host := rows[current.ID()]
				if len(host.Queued()) > 0 || host.SuggestionsHoldSwap() != nil {
					return nil, nil, errBusy
				}
				swap, err := domain.SwapHost([]domain.Persona{rows[incoming.ID()], host}, incoming.ID(), oldRole, s.now())
				if err != nil {
					return nil, nil, err
				}
				changed, events := []domain.Persona{swap.NewHost, swap.OldHost}, swap.Events
				for _, id := range read[2:] {
					replaced, dropped := rows[id].DropHostSwap(domain.DropReplaced, "", s.now())
					changed, events = append(changed, replaced), append(dropped, events...)
				}
				return changed, events, nil
			})
			if errors.Is(err, errBusy) {
				return nil
			}
			if err != nil {
				return err
			}
			change, applied = HostChange{NewHost: viewOf(swapped[0]), OldHost: viewOf(swapped[1])}, true
			return nil
		})
		return err
	})
	return change, applied, err
}

func (s *Service) settleSwap(ctx context.Context, snap Snapshot, pending domain.Persona) {
	id := pending.ID()
	oldRole, _ := pending.HostSwap()
	current, incoming, err := domain.CheckHostSwap(snap.Personas, id, oldRole)
	if err == nil {
		_, err = s.trySwap(ctx, snap, current, incoming, oldRole)
	}
	conflict, refusal := errors.AsType[*domain.ConflictError](err)
	if !refusal {
		if err != nil {
			s.log.WarnContext(ctx, "roster: a waiting host swap could not be tried", "persona", id.String(), "error", err)
		}
		return
	}
	if _, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		dropped, events := p.DropHostSwap(domain.DropRefused, conflict.Reason, s.now())
		return dropped, events, nil
	}); err != nil {
		s.log.WarnContext(ctx, "roster: a host swap that can no longer happen could not be dropped", "persona", id.String(), "error", err)
	}
}
