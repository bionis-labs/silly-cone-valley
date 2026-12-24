package domain_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestScheduleRule_Read(t *testing.T) {
	rule := func(measure domain.ScheduleMeasure, op domain.ScheduleOperator, number float64) domain.ScheduleRule {
		return domain.ScheduleRule{Measure: measure, Op: op, Number: number}
	}
	holds := map[domain.ScheduleOperator][3]bool{">": {false, false, true}, ">=": {false, true, true}, "<": {true, false, false}, "<=": {true, true, false}, "=": {false, true, false}, "!=": {true, false, true}}
	for op, want := range holds {
		for i, value := range []float64{2, 3, 4} {
			require.Equal(t, domain.RuleReading{Value: value, Known: true, Holds: want[i]}, rule("count", op, 3).Read(value, true), "%s %v", op, value)
		}
	}
	require.Equal(t, domain.RuleReading{}, rule("sum", ">", 3).Read(0, false))
	require.Equal(t, domain.RuleReading{}, rule("sum", "<", 3).Read(math.Inf(1), true))
	require.True(t, rule("silence", ">", 60).Read(0, false).Holds)
	require.True(t, rule("silence", ">=", 60).Read(0, false).Holds)
	require.False(t, rule("silence", "<", 60).Read(0, false).Holds)
}

func watching(t *testing.T, repeat, match string, pause int) domain.Schedule {
	t.Helper()
	spec := parsed(t, func(in *domain.ScheduleInput) {
		in.Action, in.Project, in.Repeat, in.Match, in.Pause = "goal", scheduleProj, repeat, match, pause
		in.Rules = append(in.Rules, domain.ScheduleRuleInput{Measure: "silence", Op: ">", Number: 60})
	})
	s, _ := domain.NewSchedule(scheduleUID, spec, domain.ScheduleByHost, at)
	return s
}

func reading(holds ...bool) domain.ScheduleReading {
	var r domain.ScheduleReading
	for _, h := range holds {
		r.Rules = append(r.Rules, domain.RuleReading{Value: 1, Known: true, Holds: h})
	}
	return r
}

func checks(s domain.Schedule, sequence string, openGoal bool) (domain.Schedule, string) {
	var fired []byte
	for i, c := range sequence {
		var fires bool
		s, fires = s.Checked(reading(c == 'T', c == 'T'), openGoal, at.Add(time.Duration(i+1)*time.Minute))
		if fires {
			fired = append(fired, 'T')
		} else {
			fired = append(fired, '.')
		}
	}
	return s, string(fired)
}

func TestScheduleChecked_EachRepeatModeOverASequenceOfChecks(t *testing.T) {
	const sequence = "TTTFTTTTTF"
	cases := map[string]struct {
		pause    int
		openGoal bool
		want     string
	}{
		"once":         {want: "T...T....."},
		"every":        {want: "TTT.TTTTT."},
		"no_open_goal": {want: "TTT.TTTTT."},
		"pause":        {pause: 2, want: "T..." + "T..T.."},
	}
	for mode, c := range cases {
		t.Run(mode, func(t *testing.T) {
			_, fired := checks(watching(t, mode, "all", c.pause), sequence, c.openGoal)

			require.Equal(t, c.want, fired)
		})
	}
	_, fired := checks(watching(t, "no_open_goal", "all", 0), sequence, true)
	require.Equal(t, "..........", fired)
}

func TestScheduleChecked_SwitchingOffAndOnOrEditingStartsFresh(t *testing.T) {
	for _, mode := range []string{"once", "pause"} {
		pause := 0
		if mode == "pause" {
			pause = 5
		}
		s, _ := checks(watching(t, mode, "all", pause), "T", false)
		off, _ := s.Switch(false, at.Add(time.Hour))
		on, _ := off.Switch(true, at.Add(time.Hour))
		_, fired := checks(on, "T", false)
		require.Equal(t, "T", fired, "%s switched", mode)

		spec := watching(t, mode, "any", pause).Spec()
		edited, events := s.Edit(spec, domain.ScheduleByOwner, at.Add(time.Hour))
		require.Len(t, events, 1)
		_, fired = checks(edited, "T", false)
		require.Equal(t, "T", fired, "%s edited", mode)

		same, events := s.Edit(s.Spec(), domain.ScheduleByOwner, at.Add(time.Hour))
		require.Empty(t, events, "saving the same definition changes nothing")
		_, fired = checks(same, "T", false)
		require.Equal(t, ".", fired)
	}
}

func TestScheduleChecked_AllOrAnyRulesMustHold(t *testing.T) {
	for match, want := range map[string]bool{"all": false, "any": true} {
		s, fires := watching(t, "once", match, 0).Checked(reading(true, false), false, at)

		require.Equal(t, want, fires, match)
		require.Equal(t, want, s.Progress().Reading.Holds, match)
	}
	_, fires := watching(t, "once", "any", 0).Checked(domain.ScheduleReading{}, false, at)
	require.False(t, fires, "nothing was measured")
}

func TestSchedule_ItsStateSaysWhatItIsDoing(t *testing.T) {
	s := watching(t, "once", "all", 0)
	require.Equal(t, domain.ScheduleWaiting, s.State())

	firing, _ := checks(s, "T", false)
	require.Equal(t, domain.ScheduleFiring, firing.State())
	paused, _ := checks(watching(t, "pause", "all", 2), "T", false)
	require.Equal(t, domain.SchedulePaused, paused.State())
	busy := firing.Wait("first").Wait("second")
	require.Equal(t, domain.ScheduleHostBusy, busy.State())
	require.Equal(t, "first", busy.Progress().Waiting)
	require.Equal(t, domain.ScheduleFiring, busy.Sent().State())

	failed := busy.Failed("The project is gone. Pick another one.", at.Add(time.Hour))
	require.Equal(t, domain.ScheduleFailed, failed.State())
	recovered, _ := checks(failed.Sent(), "F", false)
	require.Equal(t, domain.ScheduleWaiting, recovered.State())

	off, events := busy.Switch(false, at)
	require.Equal(t, domain.ScheduleOff, off.State())
	require.Empty(t, off.Progress().Waiting)
	require.Equal(t, []domain.Event{domain.ScheduleSwitched{ScheduleID: scheduleUID, On: false, At: at}}, events)
	_, events = off.Switch(false, at)
	require.Empty(t, events)
}

func TestSchedule_FiringRecordsTheRunAndLeavesTheClockAsItWas(t *testing.T) {
	s := every(t, 15, at)
	goal := s.GoalIDFor(at.Add(15 * time.Minute))

	fired, events := s.Fired(goal, at.Add(time.Minute))

	require.Equal(t, []domain.Event{domain.ScheduleFired{ScheduleID: scheduleUID, GoalID: goal, At: at.Add(time.Minute)}}, events)
	require.Equal(t, goal, fired.Progress().LastGoal)
	require.Equal(t, at.Add(time.Minute), fired.Progress().LastRun)
	require.Equal(t, s.Next(at, time.UTC), fired.Next(at, time.UTC))
}

func TestSchedule_OneGoalPerScheduleAndDueTime(t *testing.T) {
	s := every(t, 15, at)
	santiago := time.FixedZone("CLT", -3*3600)

	first := s.GoalIDFor(at)

	require.Equal(t, first, s.GoalIDFor(at.In(santiago)))
	require.NotEqual(t, first, s.GoalIDFor(at.Add(time.Minute)))
	_, err := domain.ParseGoalID(first.String())
	require.NoError(t, err)
}

func TestSchedule_SurvivesItsSnapshot(t *testing.T) {
	s, _ := checks(watching(t, "pause", "any", 3), "T", false)
	s = s.Wait("hello")

	restored, err := domain.RestoreSchedule(s.Snapshot())

	require.NoError(t, err)
	require.Equal(t, s, restored)
}

func TestSubmitScheduledGoal_KeepsItsSchedule(t *testing.T) {
	brief, err := domain.ParseBrief("Fix the errors")
	require.NoError(t, err)

	goal, events := domain.SubmitScheduledGoal(goalID(t), projectUID, brief, nil, scheduleUID, at, nil)

	require.Equal(t, domain.ScheduleID(scheduleUID), goal.Schedule())
	require.Equal(t, domain.ScheduleID(scheduleUID), events[0].(domain.GoalSubmitted).ScheduleID)
	restored, err := domain.RestoreGoal(goal.Snapshot())
	require.NoError(t, err)
	require.Equal(t, goal.Schedule(), restored.Schedule())
}
