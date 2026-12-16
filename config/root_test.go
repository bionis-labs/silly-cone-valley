package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func loadRoot(root string) (config.Config, error) {
	return config.Load(env(map[string]string{"SCV_ROOT": root}))
}

func linkedFolder(t *testing.T) (real, link string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	real = filepath.Join(base, "real")
	require.NoError(t, os.Mkdir(real, 0o700))
	link = filepath.Join(base, "link")
	require.NoError(t, os.Symlink(real, link))
	return real, link
}

func TestLoad_TheRootIsTheFolderItNamesWithEverySymbolicLinkResolved(t *testing.T) {
	real, link := linkedFolder(t)

	cfg, err := loadRoot(filepath.Join(link, "data"))

	require.NoError(t, err)
	require.Equal(t, filepath.Join(real, "data"), cfg.Root, "a folder that does not exist yet keeps its last part and resolves the part that does")
}

func TestLoad_AnExistingRootThroughALinkResolves(t *testing.T) {
	real, link := linkedFolder(t)

	cfg, err := loadRoot(link)

	require.NoError(t, err)
	require.Equal(t, real, cfg.Root)
}

func TestLoad_AMissingRootWithNoLinkIsLeftAlone(t *testing.T) {
	cfg, err := loadRoot("/data/scv")

	require.NoError(t, err)
	require.Equal(t, "/data/scv", cfg.Root)
}
