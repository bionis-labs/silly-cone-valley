package offerfs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/offerfs"
)

func TestCopies_PlaceReadOnlyFilesReplaceThemAndSweepThemWithoutTouchingTheRest(t *testing.T) {
	runs := t.TempDir()
	dir := filepath.Join(runs, "run-1")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".claude", "skills", "a"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".claude", "skills", "a", "SKILL.md"), []byte("skill"), 0o444))
	copies := offerfs.New("knowledge")

	require.NoError(t, copies.Place(t.Context(), dir, map[string][]byte{"global/a.md": []byte("a"), "roots/api/b.md": []byte("b")}))
	info, err := os.Stat(filepath.Join(dir, "knowledge", "roots", "api", "b.md"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o444), info.Mode().Perm())

	require.NoError(t, copies.Put(t.Context(), dir, "roots/api/b.md", []byte("b2")))
	data, err := os.ReadFile(filepath.Join(dir, "knowledge", "roots", "api", "b.md"))
	require.NoError(t, err)
	require.Equal(t, "b2", string(data))

	require.NoError(t, copies.Drop(t.Context(), dir, "global/a.md"))
	require.NoFileExists(t, filepath.Join(dir, "knowledge", "global", "a.md"))
	require.NoError(t, copies.Drop(t.Context(), dir, "global/gone.md"))

	require.NoError(t, copies.Place(t.Context(), dir, map[string][]byte{"project/c.md": []byte("c")}))
	require.NoFileExists(t, filepath.Join(dir, "knowledge", "roots", "api", "b.md"), "a new offer replaces the old copies")
	require.FileExists(t, filepath.Join(dir, "knowledge", "project", "c.md"))

	require.Error(t, copies.Put(t.Context(), dir, "../escape.md", []byte("x")))
	require.NoFileExists(t, filepath.Join(runs, "escape.md"))

	require.NoError(t, copies.DiscardAll(t.Context(), runs))
	require.NoDirExists(t, filepath.Join(dir, "knowledge"))
	require.FileExists(t, filepath.Join(dir, ".claude", "skills", "a", "SKILL.md"), "the skill copies are not the knowledge copies' to remove")
	require.NoError(t, copies.Discard(t.Context(), filepath.Join(runs, "missing")))

	require.NoError(t, os.RemoveAll(filepath.Join(dir, ".claude")))
	require.NoError(t, copies.Place(t.Context(), dir, map[string][]byte{"project/c.md": []byte("c")}))
	require.NoError(t, copies.Discard(t.Context(), dir))
	require.NoDirExists(t, dir, "a run's folder that holds nothing else goes with its copies")
}
