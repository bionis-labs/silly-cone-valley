package asks

import (
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type reading struct {
	ask    domain.AskID
	run    domain.RunID
	route  domain.AskRoute
	goesOn bool
	said   bool
	result bool
	read   bool
	gone   bool
}

func (r *reading) see(e domain.Event) bool {
	if id, ok := domain.RunOf(e); !ok || id != r.run || r.read || r.gone {
		return false
	}
	switch e := e.(type) {
	case domain.RunMessage:
		if e.Role == domain.RoleOwner {
			r.said = r.said || strings.Contains(e.Text, r.ask.String())
			return false
		}
		r.read = r.result
	case domain.ToolCompleted:
		r.result = r.said
		return false
	case domain.ToolRequested:
		r.read = r.result
	case domain.RunTurnCompleted:
		r.read = r.said && !e.IsError && (r.result || r.goesOn)
	case domain.RunEnded, domain.RunInterrupted, domain.RunHibernated:
		r.gone = true
	}
	return r.read || r.gone
}

func (s *Service) saw(e domain.Event) bool {
	if _, ok := domain.RunOf(e); !ok {
		return false
	}
	s.readingMu.Lock()
	defer s.readingMu.Unlock()
	settled := false
	for _, r := range s.reading {
		settled = r.see(e) || settled
	}
	return settled
}

func (s *Service) track(a domain.Ask, run domain.RunID, route domain.AskRoute) {
	s.readingMu.Lock()
	defer s.readingMu.Unlock()
	s.reading[a.ID()] = &reading{ask: a.ID(), run: run, route: route, goesOn: !a.Origin().In.EndsWithItsTurn()}
}

func (s *Service) readingOf(id domain.AskID) (reading, bool) {
	s.readingMu.Lock()
	defer s.readingMu.Unlock()
	r, ok := s.reading[id]
	if !ok {
		return reading{}, false
	}
	return *r, true
}

func (s *Service) forget(id domain.AskID) {
	s.readingMu.Lock()
	defer s.readingMu.Unlock()
	delete(s.reading, id)
}
