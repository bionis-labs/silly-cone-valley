package claudecli_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func startsACommand(e run.Event) bool { _, ok := e.(run.ToolRequested); return ok }

func backgroundOf(events []run.Event) [][]domain.BackgroundWork {
	var lists [][]domain.BackgroundWork
	for _, e := range events {
		if changed, ok := e.(run.BackgroundChanged); ok {
			lists = append(lists, changed.Work)
		}
	}
	return lists
}

func startServer(t *testing.T, yields bool) run.Session {
	t.Helper()
	spec := fakeSpec(t, &scriptedController{})
	spec.YieldsToMessages = yields
	session := startFakeSpec(t, fakeRuntime("server"), spec)
	require.NoError(t, session.Send(t.Context(), "start the server"))
	drain(t, session, startsACommand)
	return session
}

func TestSend_AMessageDuringACommandThatNeverEndsMovesItToTheBackgroundAndIsRead(t *testing.T) {
	for name, wait := range map[string]time.Duration{"before the command can be moved": 0, "while it runs": 600 * time.Millisecond} {
		t.Run(name, func(t *testing.T) {
			session := startServer(t, true)
			time.Sleep(wait)

			require.NoError(t, session.Send(t.Context(), "are you there?"))

			events := drain(t, session, turnDone)
			require.Contains(t, texts(events), "read: are you there?")
			lists := backgroundOf(events)
			require.Len(t, lists, 1)
			require.Len(t, lists[0], 1)
			require.Equal(t, "Start the dev server", lists[0][0].Description)
			require.WithinDuration(t, time.Now(), lists[0][0].StartedAt, 10*time.Second)

			require.NoError(t, session.(run.BackgroundStopper).StopBackground(t.Context(), lists[0][0].ID))
			stopped := drain(t, session, func(e run.Event) bool { _, ok := e.(run.BackgroundChanged); return ok })
			require.Empty(t, backgroundOf(stopped)[0])
		})
	}
}

func TestSend_ARunThatTakesNoMessagesKeepsItsCommandInFront(t *testing.T) {
	session := startServer(t, false)

	require.NoError(t, session.Send(t.Context(), "an answer"))

	select {
	case e := <-session.Events():
		t.Fatalf("nothing should move, got %#v", e)
	case <-time.After(700 * time.Millisecond):
	}
}
