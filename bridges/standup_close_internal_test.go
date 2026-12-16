package bridges

import (
	"context"
	"log/slog"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

type heldState struct {
	entered chan struct{}
	release chan struct{}
}

func (s heldState) Gather(context.Context, standup.Window) (standup.Gathered, error) {
	s.entered <- struct{}{}
	<-s.release
	return standup.Gathered{}, nil
}

func TestClose_AStandupBeingWrittenFinishesAgainstAnOpenVaultBeforeTheVaultIsClosed(t *testing.T) {
	cfg := teamConfig(t, t.TempDir())
	b, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(memory.NewStore()))
	require.NoError(t, err)
	b.Records.Start()
	<-b.Records.Ready()
	state := heldState{entered: make(chan struct{}), release: make(chan struct{})}
	b.Standup = standup.New(state, b.Records, b.Environment)
	type outcome struct {
		result standup.Result
		err    error
	}
	written := make(chan outcome, 1)
	go func() {
		result, err := b.Standup.Write(t.Context())
		written <- outcome{result, err}
	}()
	<-state.entered
	closed := make(chan error, 1)
	go func() { closed <- b.Close() }()

	select {
	case <-closed:
		t.Fatal("the bridges closed while a standup was still being written")
	case <-time.After(200 * time.Millisecond):
	}
	close(state.release)

	got := <-written
	require.NoError(t, got.err, "the write ran to its end against an open vault")
	require.NoError(t, <-closed)
	require.FileExists(t, filepath.Join(cfg.VaultDir(), got.result.RecordID+".md"))
	log := exec.CommandContext(t.Context(), "git", "-C", cfg.VaultDir(), "log", "--format=%an %s", "--", got.result.RecordID+".md")
	log.Env = append(log.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := log.Output()
	require.NoError(t, err)
	require.Contains(t, string(out), "engine standup: Standup ")
}
