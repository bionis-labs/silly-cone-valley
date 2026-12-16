package roster

import (
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type HireInput struct {
	PersonaID string
	Desk      *string
}

type SendHomeInput struct {
	PersonaID string
}

func (s *Service) Hire(ctx context.Context, in HireInput) (PersonaView, error) {
	id, err := domain.ParsePersonaID(in.PersonaID)
	if err != nil {
		return PersonaView{}, err
	}
	desk, err := parseOptionalDesk(in.Desk)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		return PersonaView{}, fmt.Errorf("roster: read roster: %w", err)
	}
	if leaving, found := findPersona(snap.Personas, id); found && leaving.GoingHome() {
		if desk != "" {
			return PersonaView{}, &RefusedError{Reason: leaving.Name().String() + " is still on the floor. Hire them without a desk to keep them, then move them to a desk."}
		}
		kept, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			next, events := p.StayOnFloor(domain.DropHired, s.now())
			return next, events, nil
		})
		if err != nil {
			return PersonaView{}, fmt.Errorf("roster: keep %s: %w", id, err)
		}
		s.announceArrival()
		return viewOf(kept), nil
	}
	hired, events, err := domain.HirePersona(snap.Personas, snap.Dismissed, id, desk, s.now())
	if err != nil {
		return PersonaView{}, refused(err)
	}
	var read []domain.PersonaID
	_, rehired := events[0].(domain.PersonaRehired)
	if !rehired {
		hired, events = s.withDefaultRuntimeEvents(hired, events)
	}
	if rehired {
		read = []domain.PersonaID{id}
	}
	seated, err := s.commitWithPins(ctx, snap, []domain.Persona{hired}, read, func(rows map[domain.PersonaID]domain.Persona) ([]domain.Persona, []domain.Event, error) {
		if !rehired {
			return []domain.Persona{hired}, events, nil
		}
		back, events := rows[id].Rehire(s.now())
		placed, placement := back.SetDesk(desk, s.now())
		return []domain.Persona{placed}, append(events, placement...), nil
	})
	if err != nil {
		return PersonaView{}, fmt.Errorf("roster: hire persona: %w", err)
	}
	hired = seated[0]
	s.announceArrival()
	return viewOf(hired), nil
}

func (s *Service) SendHome(ctx context.Context, in SendHomeInput) (PersonaView, error) {
	id, err := domain.ParsePersonaID(in.PersonaID)
	if err != nil {
		return PersonaView{}, err
	}
	if s.activity == nil {
		return PersonaView{}, errors.New("roster: no activity source is wired")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		return PersonaView{}, fmt.Errorf("roster: read roster: %w", err)
	}
	if _, _, err := domain.DismissPersona(snap.Personas, snap.Dismissed, id, s.now()); err != nil {
		return PersonaView{}, refused(err)
	}
	target, _ := findPersona(snap.Personas, id)
	sent, applied, err := s.trySendHome(ctx, snap, target)
	if err != nil {
		return PersonaView{}, refused(err)
	}
	if applied {
		return viewOf(sent), nil
	}
	waiting, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.WaitToGoHome(s.now())
		next, dropped := next.DropHostSwap(domain.DropSentHome, "", s.now())
		return next, append(dropped, events...), nil
	})
	if err != nil {
		return PersonaView{}, fmt.Errorf("roster: queue sending %s home: %w", id, err)
	}
	return viewOf(waiting), nil
}

func holdsSendHome(e domain.Engagement) bool { return e.HoldsSendHome() }

func (s *Service) trySendHome(ctx context.Context, snap Snapshot, target domain.Persona) (domain.Persona, bool, error) {
	id := target.ID()
	if busy, err := s.busy(ctx, target, holdsSendHome); err != nil || busy {
		return domain.Persona{}, false, err
	}
	planned, _ := target.GoHome(s.now())
	var sent domain.Persona
	_, err := s.activity.WhileIdle(ctx, []domain.PersonaID{id}, func() error {
		if engaged, err := s.engaged(ctx, []domain.PersonaID{id}, holdsSendHome); err != nil || engaged {
			return err
		}
		gone, err := s.commitWithPins(ctx, snap, []domain.Persona{planned}, []domain.PersonaID{id}, func(rows map[domain.PersonaID]domain.Persona) ([]domain.Persona, []domain.Event, error) {
			if len(rows[id].Queued()) > 0 {
				return nil, nil, errBusy
			}
			sent, events, err := domain.DismissPersona([]domain.Persona{rows[id]}, nil, id, s.now())
			return []domain.Persona{sent}, events, err
		})
		if errors.Is(err, errBusy) {
			return nil
		}
		if err == nil {
			sent = gone[0]
		}
		return err
	})
	return sent, sent.Dismissed(), err
}
