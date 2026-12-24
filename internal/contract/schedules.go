package contract

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

const (
	scheduleOne = domain.ScheduleID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01")
	scheduleTwo = domain.ScheduleID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02")
)

func sampleScheduleInput() domain.ScheduleInput {
	return domain.ScheduleInput{
		Name: "Errors", Project: sampleProjectID, Every: 15, Path: "/var/log/errors.jsonl", Match: "any", Repeat: "pause", Pause: 3, Action: "goal", Instructions: "Fix <them>.\nThen say so.",
		Rules: []domain.ScheduleRuleInput{
			{Measure: "count", Where: "level=error", Within: 60, Op: ">=", Number: 3},
			{Measure: "avg", Field: "end", Minus: "start", Op: "<", Number: -1.5},
		},
	}
}

func sampleDailyInput() domain.ScheduleInput {
	return domain.ScheduleInput{Name: "Report", Days: []string{"fri"}, Time: "16:00", Action: "tell", Instructions: "Write the report."}
}

func newSchedule(t *testing.T, id domain.ScheduleID, in domain.ScheduleInput) (domain.Schedule, []domain.Event) {
	t.Helper()
	spec, err := domain.ParseSchedule(in)
	require.NoError(t, err)
	return domain.NewSchedule(id, spec, domain.ScheduleByOwner, at)
}

func Schedules(t *testing.T, newStore StoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, StoreFactory){
		"a new store has no schedules":                                             noSchedules,
		"a schedule survives storage with everything it learnt between checks":     schedulesRoundTrip,
		"state between checks is saved without an event":                           scheduleStateHasNoEvent,
		"text with a broken byte is saved as valid text":                           schedulesTakeBrokenBytes,
		"updating a schedule is one step and a refusal changes nothing":            scheduleUpdateIsAtomic,
		"a removed schedule is gone, its event stays and the order of others does": scheduleRemoval,
		"a goal keeps the schedule that started it":                                goalKeepsItsSchedule,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

func noSchedules(t *testing.T, newStore StoreFactory) {
	s := newStore(t)

	snap, err := s.Schedules(t.Context())

	require.NoError(t, err)
	require.Empty(t, snap.Schedules)
	require.Zero(t, snap.AsOf)
	_, err = s.GetSchedule(t.Context(), scheduleOne)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func schedulesRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	watch, events := newSchedule(t, scheduleOne, sampleScheduleInput())
	watch, _ = watch.Checked(domain.ScheduleReading{Rules: []domain.RuleReading{{Value: 4, Known: true, Holds: true}, {}}, Lines: 9, Skipped: 1, Samples: []string{`{"level":"error"}`}}, false, at.Add(time.Minute))
	watch, fired := watch.Fired(goalOne, at.Add(time.Minute))
	watch = watch.Wait("waiting for the host")
	require.NoError(t, s.SaveSchedule(t.Context(), watch, append(events, fired...)...))
	daily, events := newSchedule(t, scheduleTwo, sampleDailyInput())
	daily = daily.Failed("The file could not be read. Check its permissions.", at.Add(time.Hour))
	require.NoError(t, s.SaveSchedule(t.Context(), daily, events...))

	got, err := s.GetSchedule(t.Context(), scheduleOne)
	require.NoError(t, err)
	require.Equal(t, watch, got)
	snap, err := s.Schedules(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Schedule{watch, daily}, snap.Schedules)
	require.EqualValues(t, 3, snap.AsOf)
}

func schedulesTakeBrokenBytes(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	in := sampleScheduleInput()
	in.Name, in.Instructions = "Caf\xe9", "Read \xff this"
	in.Rules[0].Where = "who=Jos\xe9"
	in.Rules[1].Field, in.Rules[1].Minus = "end\xff", "start\xff"
	saved, events := newSchedule(t, scheduleOne, in)
	saved, _ = saved.Checked(domain.ScheduleReading{Samples: []string{"Latin-1 \xf1 line", "cut \xc3"}}, false, at)
	saved = saved.Wait("waiting \xff")
	require.NoError(t, s.SaveSchedule(t.Context(), saved, events...))
	failed, events := newSchedule(t, scheduleTwo, sampleDailyInput())
	failed = failed.Failed("could not read \xff", at).Reported()
	require.NoError(t, s.SaveSchedule(t.Context(), failed, events...))

	snap, err := s.Schedules(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.Schedule{saved, failed}, snap.Schedules)
	require.Equal(t, []string{"Latin-1 \uFFFD line", "cut \uFFFD"}, snap.Schedules[0].Progress().Reading.Samples)
	require.Equal(t, "Caf\uFFFD", snap.Schedules[0].Spec().Name())
	require.Equal(t, "waiting \uFFFD", snap.Schedules[0].Progress().Waiting)
	require.Equal(t, "could not read \uFFFD", snap.Schedules[1].Progress().Failure)
}

func scheduleStateHasNoEvent(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	saved, events := newSchedule(t, scheduleOne, sampleScheduleInput())
	require.NoError(t, s.SaveSchedule(t.Context(), saved, events...))

	next, err := s.UpdateSchedule(t.Context(), scheduleOne, func(current domain.Schedule) (domain.Schedule, []domain.Event, error) {
		checked, _ := current.Checked(domain.ScheduleReading{Lines: 2}, false, at.Add(time.Minute))
		return checked, nil, nil
	})

	require.NoError(t, err)
	got, err := s.GetSchedule(t.Context(), scheduleOne)
	require.NoError(t, err)
	require.Equal(t, next, got)
	require.Equal(t, at.Add(time.Minute), got.Progress().LastCheck)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, []feed.Entry{{Seq: 1, Event: events[0]}}, entries)
}

func scheduleUpdateIsAtomic(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	saved, events := newSchedule(t, scheduleOne, sampleDailyInput())
	require.NoError(t, s.SaveSchedule(t.Context(), saved, events...))
	refused := errors.New("no")

	_, err := s.UpdateSchedule(t.Context(), scheduleOne, func(current domain.Schedule) (domain.Schedule, []domain.Event, error) {
		next, produced := current.Switch(false, at)
		return next, produced, refused
	})

	require.ErrorIs(t, err, refused)
	got, err := s.GetSchedule(t.Context(), scheduleOne)
	require.NoError(t, err)
	require.Equal(t, saved, got)
	_, err = s.UpdateSchedule(t.Context(), scheduleTwo, func(current domain.Schedule) (domain.Schedule, []domain.Event, error) { return current, nil, nil })
	require.ErrorIs(t, err, domain.ErrNotFound)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func scheduleRemoval(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, events := newSchedule(t, scheduleOne, sampleDailyInput())
	require.NoError(t, s.SaveSchedule(t.Context(), first, events...))
	second, events := newSchedule(t, scheduleTwo, sampleDailyInput())
	require.NoError(t, s.SaveSchedule(t.Context(), second, events...))

	require.NoError(t, s.RemoveSchedule(t.Context(), scheduleOne, first.Remove(at)...))

	snap, err := s.Schedules(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Schedule{second}, snap.Schedules)
	require.ErrorIs(t, s.RemoveSchedule(t.Context(), scheduleOne, first.Remove(at)...), domain.ErrNotFound)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 3)
}

func goalKeepsItsSchedule(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	require.NoError(t, s.SaveProject(t.Context(), w.project))
	plain := w.goal(t, goalTwo)
	brief, err := domain.ParseBrief("Fix the errors")
	require.NoError(t, err)
	scheduled, events := domain.SubmitScheduledGoal(goalOne, w.project.ID(), brief, plain.RootBases(), scheduleOne, at, nil)
	require.NoError(t, s.SaveGoal(t.Context(), scheduled, events...))

	got, err := s.GetGoal(t.Context(), goalOne)

	require.NoError(t, err)
	require.Equal(t, scheduleOne, got.Schedule())
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, []feed.Entry{{Seq: 1, Event: events[0]}}, entries)
}
