package memory

import (
	"context"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
)

func (s *Store) ParkConfirmation(_ context.Context, c domain.Confirmation, events ...domain.Event) (domain.Confirmation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if held, found := s.confirmationByKey(c.Key); found {
		return held, nil
	}
	if i := slices.IndexFunc(s.confirms, func(held domain.Confirmation) bool {
		return held.State == domain.ConfirmationOpen && held.Same(c.Command, c.Digest)
	}); i >= 0 {
		s.confirmKeys[c.Key] = s.confirms[i].ID
		return s.confirms[i], nil
	}
	s.confirms = append(s.confirms, c)
	s.record(events)
	return c, nil
}

func (s *Store) UpdateConfirmation(_ context.Context, id domain.ConfirmationID, change func(domain.Confirmation) (domain.Confirmation, []domain.Event, error)) (domain.Confirmation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.confirms, func(c domain.Confirmation) bool { return c.ID == id })
	if i < 0 {
		return domain.Confirmation{}, domain.NotFound("confirmation", id)
	}
	next, events, err := change(s.confirms[i])
	if err == nil && next.ID != id {
		err = fmt.Errorf("%w: an update cannot change which confirmation it is", domain.ErrConflict)
	}
	if err != nil || len(events) == 0 {
		return s.confirms[i], err
	}
	s.confirms[i] = next
	s.record(events)
	return next, nil
}

func (s *Store) GetConfirmation(_ context.Context, id domain.ConfirmationID) (domain.Confirmation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.confirms, func(c domain.Confirmation) bool { return c.ID == id })
	if i < 0 {
		return domain.Confirmation{}, domain.NotFound("confirmation", id)
	}
	return s.confirms[i], nil
}

func (s *Store) ConfirmationByKey(_ context.Context, key string) (domain.Confirmation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, found := s.confirmationByKey(key)
	return held, found, nil
}

func (s *Store) confirmationByKey(key string) (domain.Confirmation, bool) {
	id, bound := s.confirmKeys[key]
	i := slices.IndexFunc(s.confirms, func(c domain.Confirmation) bool { return c.Key == key || bound && c.ID == id })
	if i < 0 {
		return domain.Confirmation{}, false
	}
	return s.confirms[i], true
}

func (s *Store) Confirmations(_ context.Context, settled int) (confirmations.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := confirmations.Snapshot{AsOf: uint64(len(s.events))}
	for _, c := range s.confirms {
		if c.State == domain.ConfirmationOpen || c.Unfinished() {
			out.Live = append(out.Live, c)
		}
	}
	for _, c := range slices.Backward(s.confirms) {
		if len(out.Settled) < settled && c.State != domain.ConfirmationOpen && !c.Unfinished() {
			out.Settled = append(out.Settled, c)
		}
	}
	return out, nil
}
