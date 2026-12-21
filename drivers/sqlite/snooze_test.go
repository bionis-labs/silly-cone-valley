package sqlite_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestStore_SnoozesAndTheirEventsSurviveAReopenAndTheChainStaysValid(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	first, events := domain.Snoozes{}.Snooze("ask:b2", at.Add(time.Hour), at)
	both, more := first.Snooze("approval:a1", at.Add(4*time.Hour), at)
	require.NoError(t, s.SaveSnoozes(t.Context(), both, append(events, more...)...))
	woken, wakeEvents := both.Wake("ask:b2", at.Add(time.Minute))
	require.NoError(t, s.SaveSnoozes(t.Context(), woken, wakeEvents...))
	same, none := woken.Wake("ask:unknown", at.Add(2*time.Minute))
	require.Empty(t, none)
	require.NoError(t, s.SaveSnoozes(t.Context(), same, none...))

	reopened := open(t, path)
	got, err := reopened.Snoozes(t.Context())

	require.NoError(t, err)
	require.Equal(t, map[string]time.Time{"approval:a1": at.Add(4 * time.Hour)}, got.Rows())
	require.True(t, got.Hides("approval:a1", at.Add(time.Hour)))
	require.False(t, got.Hides("ask:b2", at))
	entries, err := reopened.After(t.Context(), 0, 10)
	require.NoError(t, err)
	var kinds []string
	for _, e := range entries {
		kinds = append(kinds, e.Event.EventName())
	}
	require.Equal(t, []string{"need.snoozed", "need.snoozed", "need.woken"}, kinds)
	require.NoError(t, reopened.VerifyChain(t.Context()))
}
