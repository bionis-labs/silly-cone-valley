//go:build !windows

package bridges

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type quietReviewer struct{}

func (quietReviewer) Brief(context.Context, domain.RunID) (review.Brief, error) {
	return review.Brief{}, nil
}

func (quietReviewer) Diff(context.Context, domain.RunID, review.DiffQuery) (review.DiffPage, error) {
	return review.DiffPage{}, nil
}

func (quietReviewer) Verdict(context.Context, domain.RunID, domain.VerdictInput) (review.VerdictAck, error) {
	return review.VerdictAck{}, nil
}

func (quietReviewer) HasInputs(context.Context, domain.RunID) (bool, error) { return false, nil }

func (quietReviewer) ReadRecord(context.Context, domain.RunID, string, int) (string, error) {
	return "", nil
}

func (quietReviewer) FetchPage(context.Context, domain.RunID, string, int) (string, error) {
	return "", nil
}

type quietBuilder struct{}

func (quietBuilder) Submit(context.Context, domain.RunID, []domain.ChecklistEntry) (work.Submission, error) {
	return work.Submission{}, nil
}
func (quietBuilder) SubmitReport(context.Context, domain.RunID, domain.ResearchInput) (work.Submission, error) {
	return work.Submission{}, nil
}
func (quietBuilder) HasInputs(context.Context, domain.RunID) (bool, error) { return false, nil }
func (quietBuilder) ReadRecord(context.Context, domain.RunID, string, int) (string, error) {
	return "", domain.ErrNotFound
}
func (quietBuilder) FetchPage(context.Context, domain.RunID, string, int) (string, error) {
	return "", domain.ErrConflict
}
func (quietBuilder) Block(context.Context, domain.RunID, string, string) (string, error) {
	return "", nil
}
func (quietBuilder) Note(context.Context, domain.RunID, string) error { return nil }

func envRecordingBridges(t *testing.T) *Bridges {
	t.Helper()
	return envRecordingBridgesOn(t, memory.NewStore())
}

func envRecordingBridgesOn(t *testing.T, store *memory.Store) *Bridges {
	t.Helper()
	b, _ := envRecordingBridgesWithConfig(t, store)
	return b
}

func envRecordingBridgesWithConfig(t *testing.T, store *memory.Store) (*Bridges, config.Config) {
	t.Helper()
	bin := FakeClaude
	wrapper := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(wrapper, []byte("#!/bin/sh\ncase \"$1\" in -p) env > started.env;; esac\nexec '"+bin+"' \"$@\"\n"), 0o755))
	env := map[string]string{"USERPROFILE": t.TempDir(), "SCV_ROOT": filepath.Join(t.TempDir(), "root"), "SCV_CLAUDE_BIN": wrapper, "SCV_TEAM": "full"}
	cfg, err := config.Load(func(name string) string { return env[name] })
	require.NoError(t, err)
	b, err := New(t.Context(), cfg, slog.New(slog.DiscardHandler), WithStore(store), WithStartGap(time.Millisecond))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	return b, cfg
}

func newRunFolder(t *testing.T, b *Bridges) (domain.RunID, string) {
	t.Helper()
	id, err := domain.ParseRunID(b.Environment.NewID())
	require.NoError(t, err)
	dir, err := b.Workspaces.Create(t.Context(), id.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Run.Stop(context.Background(), id.String()) })
	return id, dir
}
