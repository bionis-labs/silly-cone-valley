package roster

import (
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) SetRole(ctx context.Context, personaID, role string) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	to, err := domain.ParseRole(role)
	if err != nil {
		return PersonaView{}, err
	}
	if s.activity == nil {
		return PersonaView{}, errors.New("roster: no activity source is wired")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target, err := s.repo.Get(ctx, id)
	if err != nil {
		return PersonaView{}, fmt.Errorf("roster: read persona: %w", err)
	}
	if err := target.CheckRoleChange(to); err != nil {
		return PersonaView{}, refused(err)
	}
	if target.Role() != to {
		changed, applied, err := s.tryRole(ctx, target, to)
		if err != nil {
			return PersonaView{}, refused(err)
		}
		if applied {
			return viewOf(changed), nil
		}
	}
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		if err := p.CheckRoleChange(to); err != nil {
			return p, nil, err
		}
		if p.Role() == to {
			kept, events := p.DropRoleChange(domain.DropCancelled, s.now())
			return kept, events, nil
		}
		waiting, events := p.WaitForRole(to, s.now())
		return waiting, events, nil
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) tryRole(ctx context.Context, target domain.Persona, to domain.Role) (domain.Persona, bool, error) {
	id := target.ID()
	if busy, err := s.busy(ctx, target, engagedAtAll); err != nil || busy {
		return domain.Persona{}, false, err
	}
	var changed domain.Persona
	applied := false
	_, err := s.activity.WhileIdle(ctx, []domain.PersonaID{id}, func() error {
		if engaged, err := s.engaged(ctx, []domain.PersonaID{id}, engagedAtAll); err != nil || engaged {
			return err
		}
		next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			if len(p.Queued()) > 0 {
				return p, nil, errBusy
			}
			if err := p.CheckRoleChange(to); err != nil {
				return p, nil, err
			}
			next, events := p.ChangeRole(to, s.now())
			return next, events, nil
		})
		if errors.Is(err, errBusy) {
			return nil
		}
		if err != nil {
			return err
		}
		changed, applied = next, true
		return nil
	})
	if applied {
		s.announceArrival()
	}
	return changed, applied, err
}
