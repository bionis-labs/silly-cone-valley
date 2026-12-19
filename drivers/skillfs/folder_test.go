package skillfs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func skillFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(text), 0o644))
	}
	return dir
}

func TestReadFolder_ReadsEveryPlainFileAndListsWhatItSkipped(t *testing.T) {
	lib, _ := newLibrary(t, shippedOf(nil))
	dir := skillFolder(t, map[string]string{
		"SKILL.md":         md("my-skill", "mine", "body"),
		"ref/notes.md":     "notes",
		"scripts/go.sh":    "echo hi",
		".git/objects/big": strings.Repeat("x", 1<<20),
		".DS_Store":        "junk",
	})

	got, err := lib.ReadFolder(t.Context(), dir)
	require.NoError(t, err)

	var names []string
	for _, f := range got.Files {
		names = append(names, f.Path)
	}
	require.ElementsMatch(t, []string{"SKILL.md", "ref/notes.md", "scripts/go.sh"}, names)
	require.ElementsMatch(t, []string{".git", ".DS_Store"}, got.Skipped)
	_, err = domain.ParseSkillIn("", got.Files)
	require.NoError(t, err)
}

func TestReadFolder_RefusesWhatIsNotAPlainFolderOfPlainFiles(t *testing.T) {
	lib, _ := newLibrary(t, shippedOf(nil))
	outside := skillFolder(t, map[string]string{"secret.md": "top secret"})
	base := map[string]string{"SKILL.md": md("my-skill", "mine", "body")}

	linkedFile := skillFolder(t, base)
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(linkedFile, "link.md")))
	linkedFolder := skillFolder(t, base)
	require.NoError(t, os.Symlink(outside, filepath.Join(linkedFolder, "ref")))
	linkInside := skillFolder(t, map[string]string{"SKILL.md": md("my-skill", "mine", "body"), "real.md": "x"})
	require.NoError(t, os.Symlink("real.md", filepath.Join(linkInside, "alias.md")))
	rootLink := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(skillFolder(t, base), rootLink))
	manyFiles := map[string]string{"SKILL.md": md("my-skill", "mine", "body")}
	for i := range domain.MaxSkillFiles {
		manyFiles[fmt.Sprintf("r/f%d.md", i)] = "x"
	}
	manyBytes := map[string]string{"SKILL.md": md("my-skill", "mine", "body")}
	for i := range domain.MaxSkillBytes/domain.MaxSkillFileBytes + 1 {
		manyBytes[fmt.Sprintf("r/f%d.md", i)] = strings.Repeat("a", domain.MaxSkillFileBytes)
	}
	tree := t.TempDir()
	for i := range 4*domain.MaxSkillFiles + 5 {
		require.NoError(t, os.Mkdir(filepath.Join(tree, fmt.Sprintf("d%d", i)), 0o755))
	}
	file := filepath.Join(t.TempDir(), "SKILL.md")
	require.NoError(t, os.WriteFile(file, []byte(md("my-skill", "mine", "body")), 0o644))

	cases := map[string]struct {
		path    string
		problem string
		is      error
	}{
		"a link to a file outside":   {linkedFile, "is a link", domain.ErrInvalid},
		"a link to a folder outside": {linkedFolder, "is a link", domain.ErrInvalid},
		"a link inside the folder":   {linkInside, "is a link", domain.ErrInvalid},
		"the folder itself a link":   {rootLink, "is a link", domain.ErrInvalid},
		"more than the file cap":     {skillFolder(t, manyFiles), "more than 2000 files", domain.ErrTooLarge},
		"more than the byte cap":     {skillFolder(t, manyBytes), "a skill is at most 131072 KB in all", nil},
		"a tree of folders":          {tree, "more than 8000 entries", domain.ErrTooLarge},
		"a file, not a folder":       {file, "not a folder", domain.ErrInvalid},
		"a folder that is not there": {filepath.Join(t.TempDir(), "nope"), "cannot be opened", domain.ErrInvalid},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := lib.ReadFolder(t.Context(), tc.path)
			if tc.is == nil {
				require.NoError(t, err)
				_, perr := domain.ParseSkillIn("", got.Files)
				require.ErrorContains(t, perr, tc.problem)
				return
			}
			require.ErrorIs(t, err, tc.is)
			require.ErrorContains(t, err, tc.problem)
		})
	}
}

func TestReadFolder_LargeImagesInAnAssetsFolderAreReadWholeAndKeptUnshownByTheParser(t *testing.T) {
	lib, _ := newLibrary(t, shippedOf(nil))
	files := map[string]string{"SKILL.md": md("my-skill", "mine", "body")}
	for i := range 4 {
		files[fmt.Sprintf("assets/shot%d.png", i)] = "\x89PNG\r\n\x1a\n" + strings.Repeat("\xff", 300<<10)
	}

	got, err := lib.ReadFolder(t.Context(), skillFolder(t, files))
	require.NoError(t, err)
	pkg, err := domain.ParseSkillIn("", got.Files)

	require.NoError(t, err)
	require.Empty(t, pkg.Skipped())
	require.Len(t, pkg.Files(), 5)
	require.Len(t, pkg.Contents()[1].Data, 8+300<<10)
}

func TestReadFolder_ADeeplyNestedFileReachesTheParserWhichLeavesItOut(t *testing.T) {
	lib, _ := newLibrary(t, shippedOf(nil))
	dir := skillFolder(t, map[string]string{"SKILL.md": md("my-skill", "mine", "body"), "a/b/c/d/e/f/g/h/i.md": "x", "a/b/c/d/e.md": "kept"})

	got, err := lib.ReadFolder(t.Context(), dir)
	require.NoError(t, err)
	pkg, err := domain.ParseSkillIn("", got.Files)
	require.NoError(t, err)
	require.Equal(t, []domain.SkillSkip{{Path: "a/b/c/d/e/f/g/h/i.md", Reason: pkg.Skipped()[0].Reason}}, pkg.Skipped())
	require.Contains(t, pkg.Skipped()[0].Reason, "folders deep")
	require.Len(t, pkg.Files(), 2)
}
