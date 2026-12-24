package prefsfile_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
)

func TestPullWatch_SaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "github-watch.json")
	store := prefsfile.NewPullWatch(path, path+".fixes", time.Now, slog.New(slog.DiscardHandler))
	_, found, err := store.Load(t.Context())
	require.NoError(t, err)
	assert.False(t, found)

	chosen := pullwatch.Settings{Watch: true, PersonasAct: true}
	require.NoError(t, store.Save(t.Context(), chosen))
	loaded, found, err := store.Load(t.Context())
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, chosen, loaded)
}

func TestPullWatch_AFileItCannotUseIsMovedAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "github-watch.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":99}`), 0o600))
	store := prefsfile.NewPullWatch(path, path+".fixes", time.Now, slog.New(slog.DiscardHandler))
	_, found, err := store.Load(t.Context())
	require.NoError(t, err)
	assert.False(t, found)
	assert.NoFileExists(t, path)
}
