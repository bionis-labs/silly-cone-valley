package memory

import (
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
)

func (s *Store) Schedules(context.Context) (schedules.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return schedules.Snapshot{AsOf: uint64(len(s.events)), Schedules: slices.Clone(s.schedules)}, nil
}

func (s *Store) GetSchedule(_ context.Context, id domain.ScheduleID) (domain.Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, err := s.scheduleAt(id)
	if err != nil {
		return domain.Schedule{}, err
	}
	return s.schedules[i], nil
}

func (s *Store) SaveSchedule(_ context.Context, schedule domain.Schedule, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i, err := s.scheduleAt(schedule.ID()); err == nil {
		s.schedules[i] = schedule
	} else {
		s.schedules = append(s.schedules, schedule)
	}
	s.record(events)
	return nil
}

func (s *Store) UpdateSchedule(_ context.Context, id domain.ScheduleID, change func(domain.Schedule) (domain.Schedule, []domain.Event, error)) (domain.Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, err := s.scheduleAt(id)
	if err != nil {
		return domain.Schedule{}, err
	}
	next, events, err := change(s.schedules[i])
	if err != nil {
		return s.schedules[i], err
	}
	s.schedules[i] = next
	s.record(events)
	return next, nil
}

func (s *Store) RemoveSchedule(_ context.Context, id domain.ScheduleID, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, err := s.scheduleAt(id)
	if err != nil {
		return err
	}
	s.schedules = slices.Delete(s.schedules, i, i+1)
	s.record(events)
	return nil
}

func (s *Store) scheduleAt(id domain.ScheduleID) (int, error) {
	i := slices.IndexFunc(s.schedules, func(schedule domain.Schedule) bool { return schedule.ID() == id })
	if i < 0 {
		return 0, domain.NotFound("schedule", id)
	}
	return i, nil
}
