package roster

import (
	"context"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) SetBrief(ctx context.Context, personaID, text string) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	brief, err := domain.ParsePersonaBrief(text)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetBrief(brief, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetLook(ctx context.Context, personaID string, parts *domain.LookParts) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	var look domain.Look
	if parts != nil {
		if look, err = domain.ParseLook(*parts); err != nil {
			return PersonaView{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetLook(look, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetJobTitle(ctx context.Context, personaID, title string) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	parsed, err := domain.ParseJobTitle(title)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetJobTitle(parsed, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetDeskProps(ctx context.Context, personaID string, props []string) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	parsed, err := domain.ParseDeskProps(props)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetDeskProps(parsed, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetModel(ctx context.Context, personaID string, tier, name *string) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	parsedTier, parsedName := domain.ModelTierNone, domain.Model{}
	if tier != nil {
		if parsedTier, err = domain.ParseModelTier(*tier); err != nil {
			return PersonaView{}, err
		}
	}
	if name != nil {
		if parsedName, err = domain.ParseModelName(*name); err != nil {
			return PersonaView{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetModel(parsedTier, parsedName, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetNotes(ctx context.Context, personaID string, enabled, proposals *bool) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		on, ask := p.NotesEnabled(), p.NotesProposed()
		if enabled != nil {
			on = *enabled
		}
		if proposals != nil {
			ask = *proposals
		}
		return p.SetNotes(on, ask, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetRuntime(ctx context.Context, personaID, runtime string) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	kind, err := domain.ParseRuntimeKind(runtime)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetRuntime(kind, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetOwnSetup(ctx context.Context, personaID string, on bool) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetOwnSetup(on, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetChrome(ctx context.Context, personaID string, choice *string) (PersonaView, error) {
	id, err := domain.ParsePersonaID(personaID)
	if err != nil {
		return PersonaView{}, err
	}
	parsed := domain.ChromeDefault
	if choice != nil {
		if parsed, err = domain.ParseChromeChoice(*choice); err != nil {
			return PersonaView{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.repo.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetChrome(parsed, s.now())
	})
	if err != nil {
		return PersonaView{}, refused(err)
	}
	return viewOf(next), nil
}

func (s *Service) SetRuntimeAll(ctx context.Context, runtime string) (int, error) {
	kind, err := domain.ParseRuntimeKind(runtime)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.repo.Snapshot(ctx)
	if err != nil {
		return 0, fmt.Errorf("roster: read roster: %w", err)
	}
	moved := 0
	for _, p := range slices.Concat(snap.Personas, snap.Dismissed) {
		if p.Runtime() == kind {
			continue
		}
		if _, err := s.repo.UpdatePersona(ctx, p.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			return p.SetRuntime(kind, s.now())
		}); err != nil {
			return moved, refused(err)
		}
		moved++
	}
	return moved, nil
}
