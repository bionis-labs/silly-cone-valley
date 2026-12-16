package memory

import (
	"context"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

func (s *Store) OpenRoom(_ context.Context, r domain.Room, events ...domain.Event) (domain.Room, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, found := s.rooms[r.ID()]; found {
		return existing, false, nil
	}
	s.rooms[r.ID()] = r
	s.roomList = append(s.roomList, r.ID())
	s.record(events)
	return r, true, nil
}

func (s *Store) UpdateRoom(_ context.Context, id domain.RoomID, change func(domain.Room) (domain.Room, []domain.Event, error)) (domain.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, found := s.rooms[id]
	if !found {
		return domain.Room{}, domain.NotFound("room", id)
	}
	next, events, err := change(current)
	if err == nil && next.ID() != id {
		err = fmt.Errorf("%w: an update cannot change which room it is", domain.ErrConflict)
	}
	if err != nil {
		return current, err
	}
	s.rooms[id] = next
	s.record(events)
	return next, nil
}

func (s *Store) GetRoom(_ context.Context, id domain.RoomID) (domain.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, found := s.rooms[id]
	if !found {
		return domain.Room{}, domain.NotFound("room", id)
	}
	return r, nil
}

func (s *Store) Rooms(_ context.Context, f room.Filter) (room.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Room
	for _, id := range s.roomList {
		r := s.rooms[id]
		trigger := r.Trigger()
		if (f.Task == "" || trigger.TaskID == f.Task) && (f.Goal == "" || trigger.GoalID == f.Goal) && (!f.Conversed || r.Conversed()) && (len(f.States) == 0 || slices.Contains(f.States, r.State())) {
			out = append(out, r)
		}
	}
	return room.Snapshot{AsOf: uint64(len(s.events)), Rooms: out}, nil
}

func (s *Store) RoomHistory(_ context.Context, id domain.RoomID, after uint64, limit int) ([]feed.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []feed.Entry
	for i := after; i < uint64(len(s.events)) && len(out) < limit; i++ {
		if scoped, ok := domain.RoomOf(s.events[i]); ok && scoped == id {
			out = append(out, feed.Entry{Seq: i + 1, Event: s.events[i]})
		}
	}
	return out, nil
}
