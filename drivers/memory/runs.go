package memory

import (
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (s *Store) SaveRun(_ context.Context, r domain.Run, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.runs[r.ID()]; !exists {
		s.runOrder = append(s.runOrder, r.ID())
	}
	s.runs[r.ID()] = r
	s.record(events)
	return nil
}

func (s *Store) GetRun(_ context.Context, id domain.RunID) (domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.runs[id]
	if !ok {
		return domain.Run{}, domain.NotFound("run", id)
	}
	return r, nil
}

func (s *Store) Runs(context.Context) (run.RunsSnapshot, error) {
	return s.snapshotWhere(func(domain.Run) bool { return true }), nil
}

func (s *Store) LiveRuns(context.Context) (run.RunsSnapshot, error) {
	return s.snapshotWhere(func(r domain.Run) bool { return r.State() != domain.RunStateEnded }), nil
}

func (s *Store) RunsBefore(_ context.Context, persona domain.PersonaID, cursor uint64, limit int) (run.RunsPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 {
		return run.RunsPage{}, nil
	}
	end := len(s.runOrder)
	if cursor != 0 {
		end = min(end, int(cursor)-1)
	}
	page := run.RunsPage{}
	for i := end - 1; i >= 0; i-- {
		r := s.runs[s.runOrder[i]]
		if persona != "" && r.PersonaID() != persona {
			continue
		}
		if len(page.Runs) == limit {
			page.Next = uint64(positionOf(s.runOrder, page.Runs[limit-1].ID()))
			break
		}
		page.Runs = append(page.Runs, r)
	}
	return page, nil
}

func positionOf(order []domain.RunID, id domain.RunID) int {
	return slices.Index(order, id) + 1
}

func (s *Store) RunOfApproval(_ context.Context, id domain.ApprovalID) (domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, runID := range s.runOrder {
		r := s.runs[runID]
		for _, a := range r.Approvals() {
			if a.ID() == id {
				return r, nil
			}
		}
	}
	return domain.Run{}, domain.NotFound("approval", id)
}

func (s *Store) RunsIn(_ context.Context, workspace domain.Workspace) ([]domain.Run, error) {
	return s.snapshotWhere(func(r domain.Run) bool { return r.Workspace() == workspace }).Runs, nil
}

func (s *Store) snapshotWhere(keep func(domain.Run) bool) run.RunsSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	var runs []domain.Run
	for _, id := range s.runOrder {
		if r := s.runs[id]; keep(r) {
			runs = append(runs, r)
		}
	}
	return run.RunsSnapshot{AsOf: uint64(len(s.events)), Runs: runs}
}

func (s *Store) RunsTouchedAfter(_ context.Context, after uint64) (run.RunsTouched, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	touched := run.RunsTouched{AsOf: uint64(len(s.events))}
	seen := map[domain.RunID]bool{}
	for i := after; i < uint64(len(s.events)); i++ {
		if id, ok := domain.RunOf(s.events[i]); ok && !seen[id] {
			seen[id] = true
			touched.Runs = append(touched.Runs, id)
		}
	}
	return touched, nil
}

func (s *Store) RunHistory(_ context.Context, id domain.RunID, after uint64, limit int) ([]feed.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []feed.Entry
	for i := after; i < uint64(len(s.events)) && len(out) < limit; i++ {
		if owner, ok := domain.RunOf(s.events[i]); ok && owner == id {
			out = append(out, feed.Entry{Seq: i + 1, Event: s.events[i]})
		}
	}
	return out, nil
}
