package e2e_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type walkedScheduleThread struct {
	Items []struct {
		Kind     string `json:"kind"`
		Seq      uint64 `json:"seq"`
		RunID    string `json:"run_id"`
		Schedule *struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Change  string `json:"change"`
			Current *struct {
				MadeBy string `json:"made_by"`
				Time   string `json:"time"`
				On     bool   `json:"on"`
			} `json:"current"`
		} `json:"schedule"`
	} `json:"items"`
}

func TestScheduleWalk_TheOwnerAsksTheHostAndTheCardStandsInTheChat(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOpts(t, true, nil, nil, "SCV_FAKE_CLAUDE=hostplan")
	a := serveAPI(t, w)
	cards := func() (found walkedScheduleThread) {
		var thread walkedScheduleThread
		a.get("/api/v1/snapshot/thread/erlich", &thread)
		for _, item := range thread.Items {
			if item.Kind == "schedule" {
				found.Items = append(found.Items, item)
			}
		}
		return found
	}
	said := func(run, part string) {
		eventually.Until(t, func() bool {
			texts, _ := w.runTexts(t, run)
			return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, part) })
		}, time.Minute, 20*time.Millisecond, "the host says %q", part)
	}

	sent, err := w.b.Thread.Send(t.Context(), "erlich", "fake:schedule")
	require.NoError(t, err)
	said(sent.RunID, "Every Friday at 16:00, next on Fri ")

	list, err := w.b.Schedules.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list.Entries, 1)
	id := list.Entries[0].Schedule.ID().String()
	made := cards()
	require.Len(t, made.Items, 1)
	card := made.Items[0]
	require.NotZero(t, card.Seq)
	require.Equal(t, sent.RunID, card.RunID)
	require.Equal(t, id, card.Schedule.ID)
	require.Equal(t, "made", card.Schedule.Change)
	require.Equal(t, "host", card.Schedule.Current.MadeBy)
	require.Equal(t, "16:00", card.Schedule.Current.Time)
	require.True(t, card.Schedule.Current.On)

	a.ok("schedule.switch", `{"schedule_id":"`+id+`","on":false}`)
	require.False(t, cards().Items[0].Schedule.Current.On)

	eventually.Until(t, func() bool {
		live, held, err := w.b.Run.LiveOf(t.Context(), "erlich")
		require.NoError(t, err)
		return held && !live.TurnRunning
	}, time.Minute, 20*time.Millisecond, "the host is free")
	a.ok("schedule.run", `{"schedule_id":"`+id+`"}`)
	said(sent.RunID, "did not start with the owner's own message")
	list, err = w.b.Schedules.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list.Entries, 1, "a schedule's message makes no schedule")

	a.ok("schedule.remove", `{"schedule_id":"`+id+`"}`)
	removed := cards()
	require.Len(t, removed.Items, 1)
	require.Equal(t, "Weekly summary", removed.Items[0].Schedule.Name)
	require.Nil(t, removed.Items[0].Schedule.Current)
}
