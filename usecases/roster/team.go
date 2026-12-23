package roster

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type AddInput struct {
	ID    string
	Name  string
	Role  string
	Brief string
}

var errBusy = errors.New("roster: busy")

func refused(err error) error {
	if c, ok := errors.AsType[*domain.ConflictError](err); ok {
		return &RefusedError{Reason: c.Reason}
	}
	return err
}

func (s *Service) Get(ctx context.Context, id string) (PersonaView, error) {
	personaID, err := domain.ParsePersonaID(id)
	if err != nil {
		return PersonaView{}, err
	}
	p, err := s.repo.Get(ctx, personaID)
	if err != nil {
		return PersonaView{}, fmt.Errorf("roster: get persona: %w", err)
	}
	return viewOf(p), nil
}

func (s *Service) Add(ctx context.Context, in AddInput) (PersonaView, error) {
	id, err := domain.ParsePersonaID(in.ID)
	if err != nil {
		return PersonaView{}, err
	}
	name, err := domain.ParseName(in.Name)
	if err != nil {
		return PersonaView{}, err
	}
	role, err := domain.ParseRole(in.Role)
	if err != nil {
		return PersonaView{}, err
	}
	brief, err := domain.ParsePersonaBrief(in.Brief)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		return PersonaView{}, fmt.Errorf("roster: read roster: %w", err)
	}
	added, events, err := domain.AddPersona(snap.Personas, snap.Dismissed, id, name, role, brief, s.now())
	if err != nil {
		return PersonaView{}, refused(err)
	}
	added, events = s.withDefaultRuntimeEvents(added, events)
	if _, err := s.commitWithPins(ctx, snap, []domain.Persona{added}, nil, func(map[domain.PersonaID]domain.Persona) ([]domain.Persona, []domain.Event, error) {
		return []domain.Persona{added}, events, nil
	}); err != nil {
		return PersonaView{}, fmt.Errorf("roster: add persona: %w", err)
	}
	return viewOf(added), nil
}

func (s *Service) withDefaultRuntimeEvents(p domain.Persona, events []domain.Event) (domain.Persona, []domain.Event) {
	next, set, _ := p.SetRuntime(s.newcomerRuntime(), s.now())
	return next, append(events, set...)
}

func (s *Service) busy(ctx context.Context, p domain.Persona, holds func(domain.Engagement) bool) (bool, error) {
	if len(p.Queued()) > 0 {
		return true, nil
	}
	working, err := s.activity.Working(ctx, p.ID())
	if err != nil || working {
		return working, err
	}
	return s.engaged(ctx, []domain.PersonaID{p.ID()}, holds)
}

func (s *Service) engaged(ctx context.Context, ids []domain.PersonaID, holds func(domain.Engagement) bool) (bool, error) {
	for _, id := range ids {
		engagement, err := s.activity.EngagementOf(ctx, id)
		if err != nil {
			return false, fmt.Errorf("roster: read the work of %s: %w", id, err)
		}
		if holds(engagement) {
			return true, nil
		}
	}
	return false, nil
}

func findPersona(team []domain.Persona, id domain.PersonaID) (domain.Persona, bool) {
	i := slices.IndexFunc(team, func(p domain.Persona) bool { return p.ID() == id })
	if i < 0 {
		return domain.Persona{}, false
	}
	return team[i], true
}

func (s *Service) CancelPending(ctx context.Context, personaID string) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.CancelPending(s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	s.announceArrival()
	return viewOf(next), nil
}

func (s *Service) Settle(ctx context.Context) {
	if s.activity == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "roster: the roster could not be read to settle what waits", "error", err)
		return
	}
	var leaving []domain.PersonaID
	for _, p := range snap.Personas {
		if p.GoingHome() {
			leaving = append(leaving, p.ID())
		}
	}
	if incoming, pending := domain.PendingHostSwap(snap.Personas); pending {
		s.settleSwap(ctx, snap, incoming)
	}
	for _, p := range snap.Personas {
		if to, waits := p.RoleChange(); waits {
			if _, _, err := s.tryRole(ctx, p, to); err != nil {
				s.log.WarnContext(ctx, "roster: a role change that waits could not be made yet", "persona", p.ID().String(), "error", err)
			}
		}
	}
	for _, id := range leaving {
		snap, err := s.repo.Snapshot(ctx)
		if err != nil {
			s.log.WarnContext(ctx, "roster: the roster could not be read to send someone home", "persona", id.String(), "error", err)
			return
		}
		target, found := findPersona(snap.Personas, id)
		if !found || !target.GoingHome() {
			continue
		}
		if _, _, err := s.trySendHome(ctx, snap, target); err != nil {
			s.log.WarnContext(ctx, "roster: a persona waiting to go home could not be sent home yet", "persona", id.String(), "error", err)
		}
	}
}

func (s *Service) announceArrival() {
	for _, notify := range s.arrived {
		notify()
	}
}
