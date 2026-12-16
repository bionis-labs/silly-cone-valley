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

func settingsFile(t *testing.T) (*prefsfile.Settings, string) {
	path := filepath.Join(t.TempDir(), "app", "settings.json")
	return prefsfile.NewSettings(path, func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC) }, slog.New(slog.DiscardHandler)), path
}

func TestSettings_SavedValuesComeBackInAPrivateFileWithNothingLeftBehind(t *testing.T) {
	s, path := settingsFile(t)
	_, found, err := s.Load(t.Context())
	require.NoError(t, err)
	require.False(t, found, "no file is no override")
	overrides, err := domain.NewLiveOverrides(map[string]string{"max_live": "6", "breakers": "off", "model_deep": "opus[1m]"})
	require.NoError(t, err)

	require.NoError(t, s.Save(t.Context(), overrides))

	got, found, err := s.Load(t.Context())
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, overrides, got)
	text, err := os.ReadFile(path)
	require.NoError(t, err)
	require.JSONEq(t, `{"version":1,"values":{"breakers":"off","max_live":"6","model_deep":"opus[1m]"}}`, string(text))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestSettings_AFileThatCannotBeUsedIsMovedAsideAndTheEnvironmentApplies(t *testing.T) {
	for name, content := range map[string]string{
		"garbage":        "not json",
		"cut short":      `{"version":1,"values":{"max_live":"`,
		"other version":  `{"version":2,"values":{}}`,
		"older shape":    `{"version":1,"max_live":4}`,
		"a key not live": `{"version":1,"values":{"standup_at":"07:00"}}`,
		"a flag model":   `{"version":1,"values":{"model_fast":"--dangerously-skip-permissions"}}`,
		"a bad number":   `{"version":1,"values":{"max_live":"-3"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			s, path := settingsFile(t)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

			_, found, err := s.Load(t.Context())

			require.NoError(t, err)
			require.False(t, found)
			kept, err := os.ReadFile(path + ".bad-20261207T100000Z")
			require.NoError(t, err)
			require.Equal(t, content, string(kept), "the owner's file is kept, not deleted")
		})
	}
}
