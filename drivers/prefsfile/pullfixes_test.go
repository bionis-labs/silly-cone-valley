package prefsfile_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
)

func TestPullFixes_WhatWasSavedIsReadBackAndAMissingOrBrokenFileIsEmpty(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "github-fixes.json")
	store := prefsfile.NewPullWatch(filepath.Join(filepath.Dir(path), "github-watch.json"), path, time.Now, slog.New(slog.DiscardHandler))

	empty, err := store.LoadFixes(t.Context())
	require.NoError(t, err)
	require.Empty(t, empty)
	require.NotNil(t, empty)

	fixes := domain.PullFixes{"https://github.com/o/r/pull/1": {Told: "abc", Tries: 2, Spent: true}}
	require.NoError(t, store.SaveFixes(t.Context(), fixes))
	got, err := store.LoadFixes(t.Context())
	require.NoError(t, err)
	require.Equal(t, fixes, got)

	require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))
	got, err = store.LoadFixes(t.Context())
	require.NoError(t, err)
	require.Empty(t, got)
}
