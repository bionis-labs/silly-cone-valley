package run

import (
	"fmt"
	"maps"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) LiveOn(kind domain.RuntimeKind) []domain.PersonaID {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []domain.PersonaID
	for id, on := range s.kinds {
		if on == kind {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func (s *Service) WhileUnused(kind domain.RuntimeKind, do func()) bool {
	s.mu.Lock()
	if s.replacing[kind] || slices.Contains(slices.Collect(maps.Values(s.kinds)), kind) {
		s.mu.Unlock()
		return false
	}
	s.replacing[kind] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.replacing, kind)
	}()
	do()
	return true
}

func (s *Service) startsOn(persona domain.Persona, regular bool) error {
	kind := domain.RuntimeClaude
	if regular {
		kind = persona.Runtime()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.replacing[kind] {
		return beingUpdated(kind)
	}
	s.kinds[persona.ID()] = kind
	return nil
}

func beingUpdated(kind domain.RuntimeKind) error {
	return classedError{message: fmt.Sprintf("conflict: %s is being updated", kind.Label()), kinds: []error{ErrBeingUpdated, ErrRunBusy, domain.ErrConflict}}
}
