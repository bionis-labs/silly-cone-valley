package memory

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
)

func (s *Store) AddAsk(_ context.Context, a domain.Ask, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.asks[a.ID()]; found {
		return fmt.Errorf("%w: the question already exists", domain.ErrConflict)
	}
	s.asks[a.ID()] = a
	s.askList = append(s.askList, a.ID())
	base := len(s.events)
	s.record(events)
	for i, e := range events {
		if _, opened := e.(domain.AskOpened); opened {
			s.askSeq[a.ID()] = uint64(base + i + 1)
		}
	}
	return nil
}

func (s *Store) AskedBy(_ context.Context, persona domain.PersonaID) ([]asks.Asked, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []asks.Asked
	for _, id := range s.askList {
		if a := s.asks[id]; a.PersonaID() == persona {
			out = append(out, asks.Asked{Seq: s.askSeq[id], Ask: a})
		}
	}
	return out, nil
}

func (s *Store) UpdateAsk(_ context.Context, id domain.AskID, change func(domain.Ask) (domain.Ask, []domain.Event, error)) (domain.Ask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, found := s.asks[id]
	if !found {
		return domain.Ask{}, domain.NotFound("question", id)
	}
	next, events, err := change(current)
	if err == nil && next.ID() != id {
		err = fmt.Errorf("%w: an update cannot change which question it is", domain.ErrConflict)
	}
	if err != nil {
		return current, err
	}
	s.asks[id] = next
	base := len(s.events)
	s.record(events)
	for i, e := range events {
		if d, ok := e.(domain.AskDelivered); ok && d.Route == domain.AskRouteColleague {
			s.handedSeq[id] = uint64(base + i + 1)
		}
	}
	return next, nil
}

func (s *Store) HandedTo(_ context.Context, persona domain.PersonaID) ([]asks.Asked, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []asks.Asked
	for _, id := range s.askList {
		if a := s.asks[id]; a.HandedTo().Persona == persona {
			out = append(out, asks.Asked{Seq: s.handedSeq[id], Ask: a})
		}
	}
	slices.SortStableFunc(out, func(x, y asks.Asked) int { return cmp.Compare(x.Seq, y.Seq) })
	return out, nil
}

func (s *Store) GetAsk(_ context.Context, id domain.AskID) (domain.Ask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, found := s.asks[id]
	if !found {
		return domain.Ask{}, domain.NotFound("question", id)
	}
	return a, nil
}

func (s *Store) Asks(_ context.Context, closed int) (asks.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := asks.Snapshot{AsOf: uint64(len(s.events))}
	var done []domain.Ask
	for _, id := range s.askList {
		if a := s.asks[id]; a.Open() {
			out.Open = append(out.Open, a)
		} else {
			done = append(done, a)
		}
	}
	slices.Reverse(done)
	slices.SortStableFunc(done, func(a, b domain.Ask) int { return b.ClosedAt().Compare(a.ClosedAt()) })
	out.Closed = done[:min(len(done), max(closed, 0))]
	return out, nil
}

func (s *Store) Undelivered(_ context.Context) ([]domain.Ask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Ask
	for _, id := range s.askList {
		if a := s.asks[id]; a.AwaitsDelivery() {
			out = append(out, a)
		}
	}
	return out, nil
}
