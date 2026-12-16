package roster

import (
	"context"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type SetDeskInput struct {
	PersonaID string
	Desk      *string
}

type SwapDesksInput struct {
	A string
	B string
}

func parseOptionalDesk(desk *string) (domain.DeskID, error) {
	if desk == nil {
		return "", nil
	}
	return domain.ParseDesk(*desk)
}

func (s *Service) SetDesk(ctx context.Context, in SetDeskInput) (PersonaView, error) {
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
	planned, _, err := domain.SetPersonaDesk(snap.Personas, snap.Dismissed, id, desk, s.now())
	if err != nil {
		return PersonaView{}, refused(err)
	}
	moved, err := s.commitWithPins(ctx, snap, []domain.Persona{planned}, []domain.PersonaID{id}, func(rows map[domain.PersonaID]domain.Persona) ([]domain.Persona, []domain.Event, error) {
		next, events := rows[id].SetDesk(desk, s.now())
		return []domain.Persona{next}, events, nil
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(moved[0]), nil
}

func (s *Service) SwapDesks(ctx context.Context, in SwapDesksInput) ([]PersonaView, error) {
	a, err := domain.ParsePersonaID(in.A)
	if err != nil {
		return nil, err
	}
	b, err := domain.ParsePersonaID(in.B)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("roster: read roster: %w", err)
	}
	planned, _, err := domain.SwapPersonaDesks(snap.Personas, snap.Dismissed, a, b, s.now())
	if err != nil {
		return nil, refused(err)
	}
	swapped, err := s.commitWithPins(ctx, snap, planned, []domain.PersonaID{a, b}, func(rows map[domain.PersonaID]domain.Persona) ([]domain.Persona, []domain.Event, error) {
		var events []domain.Event
		next := make([]domain.Persona, 0, len(planned))
		for _, want := range planned {
			moved, moves := rows[want.ID()].SetDesk(want.Desk(), s.now())
			next = append(next, moved)
			events = append(events, moves...)
		}
		return next, events, nil
	})
	if err != nil {
		return nil, refused(err)
	}
	views := make([]PersonaView, 0, len(swapped))
	for _, p := range swapped {
		views = append(views, viewOf(p))
	}
	return views, nil
}

type edit func(rows map[domain.PersonaID]domain.Persona) ([]domain.Persona, []domain.Event, error)

func withPersonas(everyone []domain.Persona, changed ...domain.Persona) []domain.Persona {
	out := slices.Clone(everyone)
	for _, c := range changed {
		if i := slices.IndexFunc(out, func(p domain.Persona) bool { return p.ID() == c.ID() }); i >= 0 {
			out[i] = c
		} else {
			out = append(out, c)
		}
	}
	return out
}

func (s *Service) commitWithPins(ctx context.Context, snap Snapshot, planned []domain.Persona, read []domain.PersonaID, apply edit) ([]domain.Persona, error) {
	named := make([]domain.PersonaID, 0, len(planned))
	for _, p := range planned {
		named = append(named, p.ID())
	}
	pins := domain.PinBystanders(snap.Everyone, withPersonas(snap.Everyone, planned...), named...)
	ids := slices.Clone(read)
	for _, pin := range pins {
		if !slices.Contains(ids, pin.ID) {
			ids = append(ids, pin.ID)
		}
	}
	var kept int
	result, err := s.repo.UpdatePersonas(ctx, ids, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		rows := make(map[domain.PersonaID]domain.Persona, len(current))
		for _, p := range current {
			rows[p.ID()] = p
		}
		var events []domain.Event
		for _, pin := range pins {
			moved, moves := rows[pin.ID].SetDesk(pin.Desk, s.now())
			rows[pin.ID] = moved
			events = append(events, moves...)
		}
		changed, more, err := apply(rows)
		if err != nil {
			return nil, nil, err
		}
		kept = len(changed)
		for _, pin := range pins {
			if !slices.ContainsFunc(changed, func(p domain.Persona) bool { return p.ID() == pin.ID }) {
				changed = append(changed, rows[pin.ID])
			}
		}
		return changed, append(events, more...), nil
	})
	if err != nil {
		return nil, err
	}
	return result[:kept], nil
}
