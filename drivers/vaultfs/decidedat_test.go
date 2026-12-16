package vaultfs_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const roomUUID = "9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f"

func roomDecisionAt(at time.Time) records.RoomDecisionInput {
	return records.RoomDecisionInput{
		Room: roomUUID, Topic: "Where does the limiter live?", Opened: "The owner opened this war room.", Host: "erlich", HostName: "Erlich", Parties: []string{"Dinesh", "Gilfoyle"},
		Decision: "Keep it in the middleware.", DecidedBy: "owner", DecidedAt: at,
	}
}

func TestDecidedAt_ListsTheItemAndTheDecisionTimeOfEveryDecisionCommittedAndKeepsListingThemAfterTheOwnerDeletedTheFiles(t *testing.T) {
	r, svc := decisionRig(t)
	first := time.Date(2026, 12, 1, 10, 15, 20, 700_000_000, time.UTC)
	second := first.Add(time.Hour)
	for _, at := range []time.Time{first, second} {
		_, written, err := svc.WriteRoomDecision(t.Context(), roomDecisionAt(at))
		require.NoError(t, err)
		require.True(t, written)
	}
	want := []records.DecidedAt{
		{Item: goalUUID, Since: time.Date(2026, 11, 27, 12, 4, 31, 0, time.UTC)},
		{Item: roomUUID, Since: first.Truncate(time.Second)}, {Item: roomUUID, Since: second.Truncate(time.Second)},
	}

	got, err := r.vault.DecidedAt(t.Context())
	require.NoError(t, err)
	require.ElementsMatch(t, want, got)

	for _, path := range filesIn(t, filepath.Join(r.dir, "decisions")) {
		require.NoError(t, os.Remove(path))
	}
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	gone, err := r.vault.DecidedAt(t.Context())
	require.NoError(t, err)
	require.ElementsMatch(t, want, gone)
}

func TestDecidedAt_ANoteOrAnOwnersFileIsNotADecisionAndAVaultWithoutACommitHasNone(t *testing.T) {
	r := newRig(t)
	svc := startService(t, r.vault)
	_, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Cache keys", Body: "One per line.", At: morning})
	require.NoError(t, err)
	r.write(t, "decisions/2026-11-27-by-hand.md", "an owner's own file")
	_, err = r.vault.Sync(t.Context(), "")
	require.NoError(t, err)

	got, err := r.vault.DecidedAt(t.Context())

	require.NoError(t, err)
	require.Empty(t, got)
}

func TestDecidedAt_ACommitOfAnOlderEngineWithoutASinceTrailerIsLeftOutBecauseItNamesNoTime(t *testing.T) {
	r := newRig(t)
	r.write(t, "decisions/2026-11-27-old.md", "text")
	r.git(t, "add", "decisions/2026-11-27-old.md")
	r.git(t, "commit", "--quiet", "-m", "old\n\nSilly-Cone-Valley-Item: "+goalUUID)

	got, err := r.vault.DecidedAt(t.Context())

	require.NoError(t, err)
	require.Empty(t, got)
}

func TestDecidedAt_RefusesATamperedGitFolderInsteadOfAnsweringFromIt(t *testing.T) {
	r, _ := decisionRig(t)
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".git", "commondir"), []byte("../x"), 0o600))

	_, err := r.vault.DecidedAt(t.Context())

	require.ErrorIs(t, err, vaultfs.ErrTampered)
}
