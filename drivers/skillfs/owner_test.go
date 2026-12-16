package skillfs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
)

func TestOwnerNames_ListsFolderNamesAndLinksToFoldersOnly(t *testing.T) {
	home := t.TempDir()
	agents := filepath.Join(home, ".agents", "skills")
	skills := filepath.Join(home, ".claude", "skills")
	require.NoError(t, os.MkdirAll(skills, 0o755))
	var want []string
	for i := range 30 {
		name := fmt.Sprintf("skill-%d", i)
		require.NoError(t, os.MkdirAll(filepath.Join(agents, name), 0o755))
		require.NoError(t, os.Symlink(filepath.Join(agents, name), filepath.Join(skills, name)))
		want = append(want, name)
	}
	odd := "we\"ird\\ name $(x)"
	require.NoError(t, os.Mkdir(filepath.Join(skills, odd), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(home, "missing"), filepath.Join(skills, "dangling")))
	require.NoError(t, os.WriteFile(filepath.Join(skills, ".DS_Store"), nil, 0o644))

	got, err := skillfs.NewOwner(skills).Names(t.Context())

	require.NoError(t, err)
	require.ElementsMatch(t, append(want, odd), got)
}

func TestOwnerNames_AMissingFolderIsEmpty(t *testing.T) {
	got, err := skillfs.NewOwner(filepath.Join(t.TempDir(), "none")).Names(t.Context())

	require.NoError(t, err)
	require.Empty(t, got)
}

func TestOwnerNames_AnEmptyFolderIsEmpty(t *testing.T) {
	got, err := skillfs.NewOwner(t.TempDir()).Names(t.Context())

	require.NoError(t, err)
	require.Empty(t, got)
}
