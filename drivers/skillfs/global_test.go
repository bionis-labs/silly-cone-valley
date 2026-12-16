package skillfs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

func writeSkill(t *testing.T, dir, name string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, name, "refs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: Use "+name+".\n---\nbody"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name, "refs", "a.md"), []byte("a"), 0o644))
}

func fakeHome(t *testing.T) (home, outside string) {
	t.Helper()
	home = t.TempDir()
	outside = t.TempDir()
	claude := filepath.Join(home, ".claude", "skills")
	agents := filepath.Join(home, ".agents", "skills")
	require.NoError(t, os.MkdirAll(claude, 0o755))
	require.NoError(t, os.MkdirAll(agents, 0o755))
	writeSkill(t, agents, "linked")
	require.NoError(t, os.Symlink(filepath.Join("..", "..", ".agents", "skills", "linked"), filepath.Join(claude, "linked")))
	writeSkill(t, claude, "plain")
	require.NoError(t, os.Symlink(filepath.Join("..", "..", ".agents", "skills", "removed"), filepath.Join(claude, "removed")))
	writeSkill(t, outside, "escaping")
	require.NoError(t, os.Symlink(filepath.Join(outside, "escaping"), filepath.Join(claude, "escaping")))
	require.NoError(t, os.WriteFile(filepath.Join(claude, "note.txt"), []byte("not a skill"), 0o644))
	writeSkill(t, claude, ".hidden")
	return home, outside
}

func TestGlobalNames_ListsFoldersLinkedIntoTheSecondFolderAndNamesTheBrokenOnes(t *testing.T) {
	home, _ := fakeHome(t)

	names, err := skillfs.NewGlobal(home).Names(t.Context())

	require.NoError(t, err)
	require.Equal(t, []skills.GlobalName{
		{Name: "escaping", Damaged: "is a link that leaves the skill folders of this computer, so it is not read"},
		{Name: "linked"},
		{Name: "plain"},
		{Name: "removed", Damaged: "is a link to a folder that is gone"},
	}, names)
}

func TestGlobalReadSkill_ReadsASkillLinkedIntoTheSecondFolderThroughItsOwnRoot(t *testing.T) {
	home, _ := fakeHome(t)
	global := skillfs.NewGlobal(home)

	for _, name := range []string{"linked", "plain"} {
		folder, err := global.ReadSkill(t.Context(), name)

		require.NoError(t, err, name)
		pkg, err := domain.ParseSkillIn(name, folder.Files)
		require.NoError(t, err, name)
		require.Equal(t, domain.SkillID(name), pkg.ID())
		require.Len(t, pkg.Files(), 2)
	}
}

func TestGlobalReadSkill_RefusesALinkOutOfBothFoldersADanglingLinkAndANameThatIsNotOne(t *testing.T) {
	home, outside := fakeHome(t)
	global := skillfs.NewGlobal(home)

	for name, want := range map[string]string{
		"escaping":  "leaves the skill folders",
		"removed":   "gone",
		"../plain":  "not the name of a skill folder",
		".hidden":   "not the name of a skill folder",
		"note.txt":  "not a folder",
		"missing":   "gone",
		"":          "not the name of a skill folder",
		"a/../../x": "not the name of a skill folder",
	} {
		_, err := global.ReadSkill(t.Context(), name)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, want, name)
	}
	require.FileExists(t, filepath.Join(outside, "escaping", "SKILL.md"), "nothing was written or removed there")
}

func TestGlobal_NeverWritesInEitherFolder(t *testing.T) {
	home, _ := fakeHome(t)
	before := snapshotOf(t, home)

	global := skillfs.NewGlobal(home)
	_, err := global.Names(t.Context())
	require.NoError(t, err)
	_, err = global.ReadSkill(t.Context(), "linked")
	require.NoError(t, err)

	require.Equal(t, before, snapshotOf(t, home))
}

func snapshotOf(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	require.NoError(t, filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, p+"|"+info.ModTime().String()+"|"+info.Mode().String())
		return nil
	}))
	return out
}

func TestGlobal_ANoHomeOrNoFolderListsNothing(t *testing.T) {
	for _, home := range []string{"", t.TempDir()} {
		names, err := skillfs.NewGlobal(home).Names(t.Context())

		require.NoError(t, err)
		require.Empty(t, names)
	}
	_, err := skillfs.NewGlobal("").ReadSkill(t.Context(), "x")
	require.ErrorIs(t, err, domain.ErrInvalid)
}
