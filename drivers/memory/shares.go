package memory

import (
	"context"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
)

func (s *Store) AddShare(_ context.Context, share domain.Share, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.shares[share.ID()]; found {
		return fmt.Errorf("%w: the share already exists", domain.ErrConflict)
	}
	s.shares[share.ID()] = share
	s.shareList = append(s.shareList, share.ID())
	base := len(s.events)
	s.record(events)
	for i, e := range events {
		if _, added := e.(domain.ShareAdded); added {
			s.shareSeq[share.ID()] = uint64(base + i + 1)
		}
	}
	return nil
}

func (s *Store) UpdateShare(_ context.Context, id domain.ShareID, change func(domain.Share) (domain.Share, []domain.Event, error)) (domain.Share, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, found := s.shares[id]
	if !found {
		return domain.Share{}, domain.NotFound("share", id)
	}
	next, events, err := change(current)
	if err == nil && next.ID() != id {
		err = fmt.Errorf("%w: an update cannot change which share it is", domain.ErrConflict)
	}
	if err != nil {
		return current, err
	}
	s.shares[id] = next
	s.record(events)
	return next, nil
}

func (s *Store) GetShare(_ context.Context, id domain.ShareID) (domain.Share, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	share, found := s.shares[id]
	if !found {
		return domain.Share{}, domain.NotFound("share", id)
	}
	return share, nil
}

func (s *Store) Shares(_ context.Context, filter shares.Filter) (shares.Listing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := shares.Listing{AsOf: uint64(len(s.events))}
	for _, id := range s.shareList {
		share := s.shares[id]
		origin := share.Origin()
		if share.Removed() || filter.Persona != "" && origin.Persona != filter.Persona || filter.Task != "" && origin.Task != filter.Task {
			continue
		}
		out.Shares = append(out.Shares, shares.Shared{Seq: s.shareSeq[id], Share: share})
	}
	slices.Reverse(out.Shares)
	return out, nil
}
