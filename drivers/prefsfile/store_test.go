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

func store(t *testing.T) (*prefsfile.Store, string) {
	path := filepath.Join(t.TempDir(), "app", "notifications.json")
	return prefsfile.New(path, func() time.Time { return time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC) }, slog.New(slog.DiscardHandler)), path
}

func TestStore_ASavedChoiceComesBackAndTheFileIsPrivate(t *testing.T) {
	s, path := store(t)
	prefs, err := domain.NewNotifyPrefs([]string{"hire"}, "22:00-07:00")
	require.NoError(t, err)

	require.NoError(t, s.Save(t.Context(), prefs))

	got, found, err := s.Load(t.Context())
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, prefs, got)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temporary file is left behind")
}

func TestStore_NoFileMeansNothingWasChosen(t *testing.T) {
	s, _ := store(t)

	_, found, err := s.Load(t.Context())

	require.NoError(t, err)
	require.False(t, found)
}

func TestStore_AFileThatCannotBeUsedIsMovedAsideOnceAndTheDefaultsApply(t *testing.T) {
	for name, content := range map[string]string{
		"garbage":        "not json",
		"other version":  `{"version":2,"disabled":[],"quiet":""}`,
		"unknown kind":   `{"version":1,"disabled":["sound"],"quiet":""}`,
		"bad quiet":      `{"version":1,"disabled":[],"quiet":"25:00-01:00"}`,
		"unknown member": `{"version":1,"disabled":[],"quiet":"","extra":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			s, path := store(t)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

			_, found, err := s.Load(t.Context())

			require.NoError(t, err)
			require.False(t, found)
			kept, err := os.ReadFile(path + ".bad-20261203T100000Z")
			require.NoError(t, err)
			require.Equal(t, content, string(kept), "the owner's file is kept, not deleted")
			_, found, err = s.Load(t.Context())
			require.NoError(t, err)
			require.False(t, found, "the next read finds nothing and warns no more")
			prefs, err := domain.NewNotifyPrefs(nil, "")
			require.NoError(t, err)
			require.NoError(t, s.Save(t.Context(), prefs))
			_, found, err = s.Load(t.Context())
			require.NoError(t, err)
			require.True(t, found)
		})
	}
}

func TestStore_AFileThatIsALinkOrTooLargeIsNotReadAndIsMovedAside(t *testing.T) {
	s, path := store(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	require.NoError(t, os.WriteFile(target, []byte(`{"version":1,"disabled":["hire"],"quiet":""}`), 0o600))
	require.NoError(t, os.Symlink(target, path))

	_, found, err := s.Load(t.Context())
	require.NoError(t, err)
	require.False(t, found)
	_, err = os.Lstat(path + ".bad-20261203T100000Z")
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(path, make([]byte, 20<<10), 0o600))
	_, found, err = s.Load(t.Context())
	require.NoError(t, err)
	require.False(t, found)
	_, err = os.Lstat(path + ".bad-20261203T100000Z-2")
	require.NoError(t, err)
}
