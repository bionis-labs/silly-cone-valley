package bridges

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

func ledeFolders(t *testing.T, b *Bridges) []string {
	t.Helper()
	probe, err := b.Workspaces.Create(t.Context(), "probe")
	require.NoError(t, err)
	found, err := filepath.Glob(filepath.Join(filepath.Dir(probe), standup.LedeScratch+"*"))
	require.NoError(t, err)
	return found
}

func TestHostLede_AFolderIsNotLeftBehindWhenTheRunRefusesToStartAndTheErrorIsNotASkip(t *testing.T) {
	b := envRecordingBridges(t)
	b.lede.settings = func() domain.LiveSettings {
		return domain.LiveSettings{Models: domain.ModelTable{Fast: domain.ModelSetting{Model: "a mistyped model"}}}
	}

	_, err := b.lede.Ask(t.Context(), standup.LedeRequest{Standup: "x"})

	require.Error(t, err)
	require.NotErrorIs(t, err, standup.ErrNoLede, "a mistyped model is a failure to log loudly, not a benign skip")
	require.Empty(t, ledeFolders(t, b))
}

func TestHostLede_APausedLaneIsASkipThatStartsNoRunAndMakesNoFolder(t *testing.T) {
	b := envRecordingBridges(t)
	b.Run.HoldLane()

	_, err := b.lede.Ask(t.Context(), standup.LedeRequest{Standup: "x"})

	require.ErrorIs(t, err, standup.ErrNoLede)
	require.Empty(t, ledeFolders(t, b))
	desk, err := b.Run.Snapshot(t.Context())
	require.NoError(t, err)
	require.Empty(t, desk.Runs)
}

func TestHostLede_ARunThatCompletesItsTurnEndsOrIsInterruptedSettlesTheWait(t *testing.T) {
	settlers := map[string]func(l *hostLede, id domain.RunID){
		"a completed turn":   func(l *hostLede, id domain.RunID) { l.TurnCompleted(id) },
		"an ended run":       func(l *hostLede, id domain.RunID) { l.RunEnded(id, domain.OutcomeStopped) },
		"an interrupted run": func(l *hostLede, id domain.RunID) { l.RunInterrupted(id, domain.InterruptProcessExit) },
	}
	for name, settle := range settlers {
		t.Run(name, func(t *testing.T) {
			l := newHostLede(nil, nil, nil, nil, func() domain.LiveSettings {
				return domain.LiveSettings{Models: domain.ModelTable{Fast: domain.ModelSetting{Model: "haiku"}}}
			}, nil)
			id := domain.RunID("11111111-1111-4111-8111-111111111111")
			other := domain.RunID("22222222-2222-4222-8222-222222222222")
			waiting, unrelated := l.watch(id), l.watch(other)

			settle(l, id)

			select {
			case <-waiting:
			case <-time.After(time.Second):
				t.Fatal("the wait for the run was not settled")
			}
			select {
			case <-unrelated:
				t.Fatal("the wait of another run was settled")
			default:
			}
			settle(l, id)
		})
	}
}
