package schedules

import (
	"context"
	"errors"
	"reflect"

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
	if id == "" {
		s.adding.Lock()
		defer s.adding.Unlock()
	} else {
		defer s.lock(domain.ScheduleID(id))()
	}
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
	defer s.lock(domain.ScheduleID(id))()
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
	defer s.lock(domain.ScheduleID(id))()
	schedule, err := s.stored(ctx, id)
	if err != nil {
		return err
	}
	s.delivered.Delete(schedule.ID())
	return s.store.RemoveSchedule(ctx, schedule.ID(), schedule.Remove(s.env.Now())...)
}

func (s *Service) RunNow(ctx context.Context, id string) (Entry, error) {
	seen, err := s.stored(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	var reading domain.ScheduleReading
	var readErr error
	watch := seen.Spec().Watch()
	if watch != nil {
		reading, readErr = s.measure(ctx, watch)
	}
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	if err := s.runNow(ctx, id, watch, reading, readErr); err != nil {
		return Entry{}, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), actionLimit)
	defer cancel()
	if err := s.deliver(ctx, seen.ID()); err != nil {
		s.log.WarnContext(ctx, "schedules: the host could not be told, the message waits", "schedule", id, "error", err)
	}
	saved, err := s.stored(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	return s.entry(saved), nil
}

func (s *Service) runNow(ctx context.Context, id string, watch *domain.ScheduleWatch, reading domain.ScheduleReading, readErr error) error {
	defer s.lock(domain.ScheduleID(id))()
	schedule, err := s.stored(ctx, id)
	if err != nil {
		return err
	}
	there, err := s.projectThere(ctx, schedule.Spec().Project())
	if err != nil {
		return err
	}
	if !there {
		return &domain.ConflictError{Reason: projectGone}
	}
	run := domain.ScheduleRun{ByHand: true}
	read := readErr == nil && reflect.DeepEqual(watch, schedule.Spec().Watch())
	if read && watch != nil {
		run.Reading = watch.Judge(reading)
	}
	goal, err := domain.ParseGoalID(s.env.NewID())
	if err != nil {
		return err
	}
	fired, events, err := s.act(ctx, schedule, goal, run)
	if err != nil {
		return err
	}
	if !read {
		fired = fired.Failing(schedule.Progress().Failure)
	} else if watch != nil {
		fired = fired.Read(run.Reading)
	}
	return s.update(ctx, schedule.ID(), func(domain.Schedule) (domain.Schedule, []domain.Event, error) {
		return fired, events, nil
	})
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
