package e2e_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
)

func TestScheduleWalk_ErrorLinesStartAGoalAndTellTheHostAndAClearedFileMakesItReadyAgain(t *testing.T) {
	t.Parallel()
	clock := fakeclock.New(time.Now())
	w := newTaskWorldOpts(t, true, nil, []bridges.Option{bridges.WithScheduleClock(clock)}, "SCV_FAKE_CLAUDE=hostplan")
	log := filepath.Join(w.b.Schedules.SignalsFolder(), "errors.jsonl")
	watch := domain.ScheduleInput{
		Name: "Errors", Project: w.project, Every: 1, Path: log, Action: "goal", Instructions: "Fix the errors.",
		Rules: []domain.ScheduleRuleInput{{Measure: "count", Where: "level=error", Op: ">=", Number: 3}},
	}
	goalSchedule, err := w.b.Schedules.Save(t.Context(), "", watch, domain.ScheduleByOwner)
	require.NoError(t, err)
	watch.Name, watch.Action = "Tell me", "tell"
	_, err = w.b.Schedules.Save(t.Context(), "", watch, domain.ScheduleByHost)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(log, []byte(strings.Repeat(`{"level":"error","msg":"boom"}`+"\n", 3)), 0o600))

	state := func() []domain.ScheduleState {
		list, err := w.b.Schedules.List(t.Context())
		require.NoError(t, err)
		var states []domain.ScheduleState
		for _, entry := range list.Entries {
			states = append(states, entry.Schedule.State())
		}
		return states
	}
	step := func(done func() bool) {
		eventually.Until(t, func() bool {
			clock.Advance(time.Minute)
			return done()
		}, time.Minute, 2*time.Second, "the schedules settle, they are %v", state())
	}
	scheduled := func() []string {
		goals, err := w.b.Goal.List(t.Context())
		require.NoError(t, err)
		var briefs []string
		for _, g := range goals.Goals {
			if g.Schedule == goalSchedule.Schedule.ID().String() {
				briefs = append(briefs, g.Brief)
			}
		}
		return briefs
	}
	step(func() bool {
		return len(scheduled()) == 1 && slices.ContainsFunc(w.hostRecords(t), func(r hostRecord) bool {
			return slices.ContainsFunc(r.owner, func(text string) bool { return strings.HasPrefix(text, "Scheduled: Tell me") })
		})
	})
	require.NotContains(t, scheduled()[0], "boom")
	require.Contains(t, scheduled()[0], "Fix the errors.")
	step(func() bool {
		return slices.ContainsFunc(w.hostRecords(t), func(r hostRecord) bool {
			return slices.ContainsFunc(r.owner, func(text string) bool {
				return strings.Contains(text, `Goal, started by the schedule "Errors"`) && strings.Contains(text, `{"level":"error","msg":"boom"}`)
			})
		})
	})

	require.NoError(t, os.Remove(log))
	step(func() bool {
		return slices.Equal(state(), []domain.ScheduleState{domain.ScheduleWaiting, domain.ScheduleWaiting})
	})
	require.Len(t, scheduled(), 1)
}
