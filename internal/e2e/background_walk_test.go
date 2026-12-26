package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func (w *taskWorld) personaSaid(t *testing.T, persona, text string) bool {
	t.Helper()
	for _, item := range w.threadOf(t, persona).Items {
		if item.Kind == thread.ItemPersona && item.Text == text {
			return true
		}
	}
	return false
}

func TestBackgroundWalk_AMessageReachesTheHostWhoseCommandNeverEndsAndTheOwnerStopsTheCommand(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	served, err := w.b.Thread.Send(t.Context(), "erlich", "fake:server")
	require.NoError(t, err)
	eventually.Until(t, func() bool { return w.threadOf(t, "erlich").TurnRunning }, time.Minute, 20*time.Millisecond, "the server turn runs")

	asked, err := w.b.Thread.Send(t.Context(), "erlich", "are you there?")

	require.NoError(t, err)
	require.Equal(t, served.RunID, asked.RunID)
	eventually.Until(t, func() bool { return w.personaSaid(t, "erlich", "read: are you there?") }, time.Minute, 20*time.Millisecond, "the host reads the message while the server runs")
	w.awaitTurns(t, served.RunID, 1)
	running := w.threadOf(t, "erlich").Background
	require.Len(t, running, 1)
	require.Equal(t, "Start the dev server", running[0].Description)

	require.NoError(t, w.b.Run.StopBackground(t.Context(), served.RunID, running[0].ID))

	eventually.Until(t, func() bool { return len(w.threadOf(t, "erlich").Background) == 0 }, time.Minute, 20*time.Millisecond, "nothing runs any more")
	require.True(t, w.threadOf(t, "erlich").Live, "the conversation stays open")
}
