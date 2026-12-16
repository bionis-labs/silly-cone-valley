package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func (w *taskWorld) unfinishedRunsOf(t *testing.T, persona string) []string {
	t.Helper()
	desk, err := w.b.Run.Snapshot(t.Context())
	require.NoError(t, err)
	var ids []string
	for _, v := range desk.Runs {
		if v.PersonaID == persona {
			ids = append(ids, v.ID)
		}
	}
	return ids
}

func TestThreadWalk_AFreshHelloAfterARestartReplacesTheParkedConversationRunAndTheConversationGoesOnInTheSameSession(t *testing.T) {
	t.Parallel()
	for name, restart := range map[string]func(*taskWorld, *testing.T){
		"after a clean stop": func(w *taskWorld, t *testing.T) { w.restart(t) },
		"after a crash": func(w *taskWorld, t *testing.T) {
			require.NoError(t, w.b.Close())
			w.open(t)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newHostWorld(t, "hostplan")
			hello, err := w.b.Thread.Send(t.Context(), "erlich", "hello")
			require.NoError(t, err)
			w.awaitTurns(t, hello.RunID, 1)
			conversation := w.threadOf(t, "erlich").Conversation
			require.NotEmpty(t, conversation)

			restart(w, t)
			parked := w.unfinishedRunsOf(t, "erlich")
			require.Equal(t, []string{hello.RunID}, parked, "the run waits on the desk after the restart")

			again, err := w.b.Thread.Send(t.Context(), "erlich", "hello again")
			require.NoError(t, err)
			require.NotEqual(t, hello.RunID, again.RunID)
			w.awaitTurns(t, again.RunID, 1)

			require.Equal(t, []string{again.RunID}, w.unfinishedRunsOf(t, "erlich"), "one live run and no parked one")
			old, err := w.b.Run.Detail(t.Context(), hello.RunID, 0, 1)
			require.NoError(t, err)
			require.Equal(t, "ended", old.Run.State)
			require.Equal(t, string(domain.OutcomeReplaced), old.Run.EndedAs)
			fresh, err := w.b.Run.Detail(t.Context(), again.RunID, 0, 1)
			require.NoError(t, err)
			require.True(t, fresh.Run.Resumes, "the new run resumes the persona's session")
			require.Equal(t, conversation, fresh.Run.Session, "the same session, so the conversation keeps its context")
			require.Equal(t, conversation, w.threadOf(t, "erlich").Conversation)
			var said []string
			eventually.Until(t, func() bool {
				said = said[:0]
				for _, item := range w.threadOf(t, "erlich").Items {
					if item.Kind == thread.ItemOwner {
						said = append(said, item.Text)
					}
				}
				return len(said) == 2
			}, time.Minute, 50*time.Millisecond, "both messages show in the thread")
			require.Equal(t, []string{"hello", "hello again"}, said)
		})
	}
}
