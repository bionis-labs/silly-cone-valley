package prefsfile_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
)

func TestAppearance_SaveThenLoad_ReturnsTheSameColours(t *testing.T) {
	store := prefsfile.NewAppearance(filepath.Join(t.TempDir(), "appearance.json"), time.Now, slog.New(slog.DiscardHandler))
	_, found, err := store.Load(t.Context())
	require.NoError(t, err)
	assert.False(t, found)
	colours, err := domain.ParseOwnerColours("#e8590c", "#3be3ff", "daylight")
	require.NoError(t, err)

	require.NoError(t, store.Save(t.Context(), colours))
	loaded, found, err := store.Load(t.Context())

	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, colours, loaded)
}

func TestAppearance_AFileItCannotUse_IsMovedAsideAndNothingIsRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "appearance.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"primary":"red","accent":"#3be3ff","theme":"system"}`), 0o600))
	store := prefsfile.NewAppearance(path, time.Now, slog.New(slog.DiscardHandler))

	_, found, err := store.Load(t.Context())

	require.NoError(t, err)
	assert.False(t, found)
	assert.NoFileExists(t, path)
}
