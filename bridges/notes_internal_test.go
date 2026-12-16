package bridges

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

type noLog struct{}

func (noLog) Entries(context.Context, domain.PersonaID, domain.Role) ([]memory.LogEntry, error) {
	return nil, nil
}

func TestRecordNotes_ANoteThatCannotBeReadDoesNotStopRecallOrRemember(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not stop this user")
	}
	dir := filepath.Join(t.TempDir(), "vault")
	vault, err := vaultfs.Open(dir, vaultfs.Git{PathEnv: os.Getenv("PATH"), Scratch: filepath.Join(t.TempDir(), "scratch")})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	store := memorydriver.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	at := time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)
	svc := memory.New(recordNotes{records: records.New(vault, vault, atTime{at})}, noLog{}, store, func() time.Time { return at })
	const chatRun domain.RunID = "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61"
	_, err = svc.Remember(t.Context(), "dinesh", chatRun, "Kept", "this one is readable")
	require.NoError(t, err)
	_, err = svc.Remember(t.Context(), "dinesh", chatRun, "Locked", "this one is not")
	require.NoError(t, err)
	locked, err := filepath.Glob(filepath.Join(dir, "personas", "dinesh", "notes", "*-locked.md"))
	require.NoError(t, err)
	require.Len(t, locked, 1)
	require.NoError(t, os.Chmod(locked[0], 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked[0], 0o600) })

	got, err := svc.Recall(t.Context(), "dinesh", "", "")
	require.NoError(t, err)
	_, rememberErr := svc.Remember(t.Context(), "dinesh", chatRun, "Later", "still works")

	require.Len(t, got.Notes, 1, "the locked note is skipped")
	require.Equal(t, "Kept", got.Notes[0].Title)
	require.NoError(t, rememberErr)
	all, err := svc.Notes(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Len(t, all, 2)
}

type busyHistory struct{}

func (busyHistory) Commit(context.Context, records.Commit) error {
	return &records.CommitFailure{Reason: "git is busy", Cause: errors.New("the lock file exists")}
}

func (busyHistory) Sync(context.Context, string) (records.Changes, error) {
	return records.Changes{}, nil
}

func (busyHistory) Log(context.Context, string, int) ([]records.Revision, error) { return nil, nil }

func (busyHistory) Diff(context.Context, string, string) (records.RevisionDiff, error) {
	return records.RevisionDiff{}, nil
}

func (busyHistory) DecidedItems(context.Context) ([]string, error) { return nil, nil }

func (busyHistory) DecidedAt(context.Context) ([]records.DecidedAt, error) { return nil, nil }

func (busyHistory) State() records.State { return records.State{} }

type atTime struct{ at time.Time }

func (a atTime) Now() time.Time { return a.at }

func TestRecordNotes_ANoteThatIsSavedButNotCommittedStillSavesAndWarnsOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	vault, err := vaultfs.Open(dir, vaultfs.Git{PathEnv: os.Getenv("PATH"), Scratch: filepath.Join(t.TempDir(), "scratch")})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	var logged bytes.Buffer
	notes := recordNotes{records: records.New(vault, busyHistory{}, atTime{time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)}), log: slog.New(slog.NewTextHandler(&logged, nil))}

	err = notes.Save(t.Context(), "dinesh", "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61", memory.Note{Title: "Kept", Text: "text", At: time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)})

	require.NoError(t, err)
	saved, err := notes.List(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Len(t, saved, 1)
	require.Regexp(t, `^personas/dinesh/notes/20261127-093000-kept$`, saved[0].ID)
	require.Equal(t, 1, strings.Count(logged.String(), "level=WARN"))
	require.Contains(t, logged.String(), "git is busy")
	require.Contains(t, logged.String(), "the lock file exists")
}
