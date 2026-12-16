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

func TestWeather_SaveLoadClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weather.json")
	store := prefsfile.NewWeather(path, time.Now, slog.New(slog.DiscardHandler))
	_, found, err := store.Load(t.Context())
	require.NoError(t, err)
	assert.False(t, found)
	query, err := domain.ParseWeatherQuery("Santiago, Chile")
	require.NoError(t, err)

	require.NoError(t, store.Save(t.Context(), query))
	loaded, found, err := store.Load(t.Context())
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, query, loaded)

	require.NoError(t, store.Clear(t.Context()))
	require.NoError(t, store.Clear(t.Context()))
	_, found, err = store.Load(t.Context())
	require.NoError(t, err)
	assert.False(t, found)
}

func TestWeather_AFileItCannotUseIsMovedAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weather.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"place":""}`), 0o600))
	store := prefsfile.NewWeather(path, time.Now, slog.New(slog.DiscardHandler))
	_, found, err := store.Load(t.Context())
	require.NoError(t, err)
	assert.False(t, found)
	assert.NoFileExists(t, path)
}
