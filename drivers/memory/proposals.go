package memory

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
)

func (s *Store) AddProposal(_ context.Context, p domain.NoteProposal, events ...domain.Event) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.proposals[p.ID()]; found {
		return 0, fmt.Errorf("%w: the proposal already exists", domain.ErrConflict)
	}
	own, total := 0, 0
	for _, existing := range s.proposals {
		if existing.Pending() {
			total++
			if existing.PersonaID() == p.PersonaID() {
				own++
			}
		}
	}
	if err := domain.CheckProposalRoom(own, total); err != nil {
		return 0, err
	}
	s.proposals[p.ID()] = p
	s.proposalList = append(s.proposalList, p.ID())
	s.record(events)
	return own + 1, nil
}

func (s *Store) UpdateProposal(_ context.Context, id domain.ProposalID, change func(domain.NoteProposal) (domain.NoteProposal, []domain.Event, error)) (domain.NoteProposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, found := s.proposals[id]
	if !found {
		return domain.NoteProposal{}, domain.NotFound("note proposal", id)
	}
	next, events, err := change(current)
	if err == nil && next.ID() != id {
		err = fmt.Errorf("%w: an update cannot change which proposal it is", domain.ErrConflict)
	}
	if err != nil {
		return current, err
	}
	s.proposals[id] = next
	s.record(events)
	return next, nil
}

func (s *Store) GetProposal(_ context.Context, id domain.ProposalID) (domain.NoteProposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, found := s.proposals[id]
	if !found {
		return domain.NoteProposal{}, domain.NotFound("note proposal", id)
	}
	return p, nil
}

func (s *Store) Proposals(_ context.Context, decided int) (proposals.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := proposals.Snapshot{AsOf: uint64(len(s.events))}
	var decidedOnes []domain.NoteProposal
	for _, id := range s.proposalList {
		if p := s.proposals[id]; p.Pending() {
			out.Proposals = append(out.Proposals, p)
		} else {
			decidedOnes = append(decidedOnes, p)
		}
	}
	out.Proposals = append(out.Proposals, decidedOnes[max(0, len(decidedOnes)-decided):]...)
	return out, nil
}
