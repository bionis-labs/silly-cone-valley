package schedules

import (
	"context"
	"errors"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) entry(schedule domain.Schedule) Entry {
	now := s.env.Now()
	return Entry{Schedule: schedule, NextAt: schedule.Next(now, now.Location())}
}

func (s *Service) List(ctx context.Context) (List, error) {
	all, err := s.store.Schedules(ctx)
	if err != nil {
		return List{}, err
	}
	list := List{AsOf: all.AsOf, Entries: make([]Entry, len(all.Schedules))}
	for i, schedule := range all.Schedules {
		list.Entries[i] = s.entry(schedule)
	}
	return list, nil
}

func (s *Service) Save(ctx context.Context, id string, in domain.ScheduleInput, by domain.ScheduleMaker) (Entry, error) {
	spec, err := domain.ParseSchedule(in)
	if err != nil {
		return Entry{}, err
	}
	s.acting.Lock()
	defer s.acting.Unlock()
	there, err := s.projectThere(ctx, spec.Project())
	if err != nil {
		return Entry{}, err
	}
	if !there {
		return Entry{}, &domain.ValidationError{Field: "project", Reason: "is not a project of the company"}
	}
	var saved domain.Schedule
	if id == "" {
		saved, err = s.add(ctx, spec, by)
	} else {
		saved, err = s.change(ctx, id, func(current domain.Schedule) (domain.Schedule, []domain.Event) {
			return current.Edit(spec, by, s.env.Now())
		})
	}
	if err != nil {
		return Entry{}, err
	}
	return s.entry(saved), nil
}

func (s *Service) add(ctx context.Context, spec domain.ScheduleSpec, by domain.ScheduleMaker) (domain.Schedule, error) {
	all, err := s.store.Schedules(ctx)
	if err != nil {
		return domain.Schedule{}, err
	}
	if err := domain.CheckScheduleCount(len(all.Schedules)); err != nil {
		return domain.Schedule{}, err
	}
	id, err := domain.ParseScheduleID(s.env.NewID())
	if err != nil {
		return domain.Schedule{}, err
	}
	schedule, events := domain.NewSchedule(id, spec, by, s.env.Now())
	if err := s.store.SaveSchedule(ctx, schedule, events...); err != nil {
		return domain.Schedule{}, err
	}
	s.wake()
	return schedule, nil
}

func (s *Service) change(ctx context.Context, id string, apply func(domain.Schedule) (domain.Schedule, []domain.Event)) (domain.Schedule, error) {
	scheduleID, err := domain.ParseScheduleID(id)
	if err != nil {
		return domain.Schedule{}, err
	}
	changed, err := s.store.UpdateSchedule(ctx, scheduleID, func(current domain.Schedule) (domain.Schedule, []domain.Event, error) {
		next, events := apply(current)
		return next, events, nil
	})
	if err == nil {
		s.wake()
	}
	return changed, err
}

func (s *Service) Switch(ctx context.Context, id string, on bool) (Entry, error) {
	s.acting.Lock()
	defer s.acting.Unlock()
	switched, err := s.change(ctx, id, func(current domain.Schedule) (domain.Schedule, []domain.Event) {
		return current.Switch(on, s.env.Now())
	})
	if err != nil {
		return Entry{}, err
	}
	return s.entry(switched), nil
}

func (s *Service) stored(ctx context.Context, id string) (domain.Schedule, error) {
	scheduleID, err := domain.ParseScheduleID(id)
	if err != nil {
		return domain.Schedule{}, err
	}
	return s.store.GetSchedule(ctx, scheduleID)
}

func (s *Service) Remove(ctx context.Context, id string) error {
	s.acting.Lock()
	defer s.acting.Unlock()
	schedule, err := s.stored(ctx, id)
	if err != nil {
		return err
	}
	delete(s.delivered, schedule.ID())
	return s.store.RemoveSchedule(ctx, schedule.ID(), schedule.Remove(s.env.Now())...)
}

func (s *Service) RunNow(ctx context.Context, id string) (Entry, error) {
	s.acting.Lock()
	defer s.acting.Unlock()
	schedule, err := s.stored(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	there, err := s.projectThere(ctx, schedule.Spec().Project())
	if err != nil {
		return Entry{}, err
	}
	if !there {
		return Entry{}, &domain.ConflictError{Reason: projectGone}
	}
	run := domain.ScheduleRun{ByHand: true}
	if watch := schedule.Spec().Watch(); watch != nil {
		if reading, err := s.measure(ctx, watch); err == nil {
			run.Reading = watch.Judge(reading)
		}
	}
	goal, err := domain.ParseGoalID(s.env.NewID())
	if err != nil {
		return Entry{}, err
	}
	fired, events, err := s.act(ctx, schedule, goal, run)
	if err != nil {
		return Entry{}, err
	}
	saved, err := s.store.UpdateSchedule(ctx, schedule.ID(), func(domain.Schedule) (domain.Schedule, []domain.Event, error) {
		return fired, events, nil
	})
	if err != nil {
		return Entry{}, err
	}
	if err := s.deliver(ctx, saved.ID()); err != nil {
		s.log.WarnContext(ctx, "schedules: the host could not be told, the message waits", "schedule", id, "error", err)
	}
	if saved, err = s.store.GetSchedule(ctx, saved.ID()); err != nil {
		return Entry{}, err
	}
	return s.entry(saved), nil
}

func (s *Service) Preview(ctx context.Context, draft domain.ScheduleInput) (domain.ScheduleReading, error) {
	spec, err := domain.ParseSchedule(domain.ScheduleInput{
		Name: "Draft", Every: 1, Action: string(domain.ActionTell), Instructions: "Draft",
		Path: draft.Path, Rules: draft.Rules, Match: draft.Match,
	})
	if err != nil {
		return domain.ScheduleReading{}, err
	}
	watch := spec.Watch()
	if watch == nil {
		return domain.ScheduleReading{}, &domain.ValidationError{Field: "path", Reason: "names the file the rules read"}
	}
	reading, err := s.measure(ctx, watch)
	if errors.Is(err, errSlowFile) {
		err = &domain.ValidationError{Field: "path", Reason: errSlowFile.Error()}
	}
	if err != nil {
		return domain.ScheduleReading{}, err
	}
	return watch.Judge(reading), nil
}
