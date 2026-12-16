package workspacefs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/workspacefs"
)

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
}

func TestGuidance_RelativeImportsAreFollowedFromTheImportingFileInOrderAndOnce(t *testing.T) {
	dir := realTemp(t)
	writeTree(t, dir, map[string]string{
		"CLAUDE.md":              "Rules.\n@docs/style.md and @docs/style.md again\n@./missing.md\n",
		"docs/style.md":          "Style.\n@../shared/naming\\ rules.md\n",
		"shared/naming rules.md": "Names.\n@../CLAUDE.md\n",
		"CLAUDE.local.md":        "Mine.\n",
	})

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	require.Equal(t, []domain.GuidanceFile{
		{Name: "CLAUDE.md", Text: "Rules.\n@docs/style.md and @docs/style.md again\n@./missing.md\n"},
		{Name: "docs/style.md", Text: "Style.\n@../shared/naming\\ rules.md\n"},
		{Name: "shared/naming rules.md", Text: "Names.\n@../CLAUDE.md\n"},
		{Name: "CLAUDE.local.md", Text: "Mine.\n"},
	}, files)
}

func TestGuidance_AnImportInCodeAnEmailAddressOrAMentionOfAFolderIsNotFollowed(t *testing.T) {
	dir := realTemp(t)
	writeTree(t, dir, map[string]string{
		"CLAUDE.md":    "Write to me@x.md.\nRun `cat @secret.md now` first.\n```\n@secret.md\n```\nAsk @team.\n",
		"secret.md":    "SECRET",
		"x.md":         "SECRET",
		"team/keep.md": "SECRET",
	})

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "CLAUDE.md", files[0].Name)
}

func TestGuidance_AnImportOutsideTheFolderAbsoluteOrFromHomeIsLeftOutAndNamed(t *testing.T) {
	outside := realTemp(t)
	writeTree(t, outside, map[string]string{"secret.md": "launch-token-value"})
	dir := filepath.Join(outside, "repo")
	writeTree(t, dir, map[string]string{"CLAUDE.md": "@../secret.md @" + filepath.Join(outside, "secret.md") + " @~/.claude/CLAUDE.md @link.md\n"})
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(dir, "link.md")))

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	for _, f := range files {
		require.NotContains(t, f.Text, "launch-token-value")
	}
	require.Equal(t, []domain.GuidanceFile{
		{Name: "../secret.md", LeftOut: "it is outside the folder"},
		{Name: filepath.Join(outside, "secret.md"), LeftOut: "the app follows only an import relative to the file"},
		{Name: "~/.claude/CLAUDE.md", LeftOut: "the app follows only an import relative to the file"},
		{Name: "link.md", LeftOut: "it could not be read inside the folder"},
	}, files[1:])
}

func TestGuidance_ImportsAreFollowedThreeDeepAndShareTheOneBudget(t *testing.T) {
	dir := realTemp(t)
	writeTree(t, dir, map[string]string{
		"CLAUDE.md": "@a.md\n",
		"a.md":      "@b.md\n",
		"b.md":      "@c.md\n",
		"c.md":      "@d.md\n",
		"d.md":      "four deep",
	})

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Name)
	}
	require.Equal(t, []string{"CLAUDE.md", "a.md", "b.md", "c.md", "d.md"}, names)
	require.Equal(t, domain.GuidanceFile{Name: "d.md", LeftOut: "it is imported more than 3 deep"}, files[4])

	big := realTemp(t)
	writeTree(t, big, map[string]string{
		"CLAUDE.md":       "@big.md\n",
		"big.md":          strings.Repeat("a", 300<<10),
		"CLAUDE.local.md": "Mine.",
	})
	files, err = workspacefs.New(realTemp(t)).Guidance(t.Context(), big)
	require.NoError(t, err)
	require.Len(t, files, 3)
	require.True(t, files[1].Cut)
	require.Equal(t, 256<<10, len(files[0].Text)+len(files[1].Text))
	require.Equal(t, domain.GuidanceFile{Name: "CLAUDE.local.md", LeftOut: "there was no room left for it, so read the file for it"}, files[2])
}

func TestGuidance_AFloodOfImportsStopsAtOneHundredAndNamesTenThenACount(t *testing.T) {
	dir := realTemp(t)
	var b strings.Builder
	tree := map[string]string{}
	for i := range 120 {
		fmt.Fprintf(&b, "@f%d.md\n", i)
		tree[fmt.Sprintf("f%d.md", i)] = "x"
	}
	tree["CLAUDE.md"] = b.String()
	writeTree(t, dir, tree)

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	require.Len(t, files, 1+100+10+1)
	require.Equal(t, domain.GuidanceFile{Name: "f100.md", LeftOut: "the app follows at most 100 imports"}, files[101])
	require.Equal(t, domain.GuidanceFile{Name: "10 more", LeftOut: "for the same reasons"}, files[111])
}
