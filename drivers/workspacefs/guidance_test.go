package workspacefs_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/workspacefs"
)

func TestGuidance_ReadsTheCLAUDEmdAndCLAUDElocalmdAtTheRootOfTheFolderInThatOrder(t *testing.T) {
	dir := realTemp(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.local.md"), []byte("Mine."), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("Run the gate."), 0o600))

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	require.Equal(t, []domain.GuidanceFile{{Name: "CLAUDE.md", Text: "Run the gate."}, {Name: "CLAUDE.local.md", Text: "Mine."}}, files)
}

func TestGuidance_AFolderWithNeitherFileOrWithAFolderOfThatNameHasNoGuidance(t *testing.T) {
	dir := realTemp(t)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "CLAUDE.md"), 0o700))

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	require.Empty(t, files)
}

func TestGuidance_AnEndedContextReadsNothing(t *testing.T) {
	dir := realTemp(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("Run the gate."), 0o600))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	files, err := workspacefs.New(realTemp(t)).Guidance(ctx, dir)

	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, files)
}

func TestGuidance_ALinkThatLeavesTheFolderIsNeverFollowed(t *testing.T) {
	outside := realTemp(t)
	secret := filepath.Join(outside, "ui-token")
	require.NoError(t, os.WriteFile(secret, []byte("launch-token-value"), 0o600))
	dir := realTemp(t)
	require.NoError(t, os.Symlink(secret, filepath.Join(dir, "CLAUDE.md")))

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.Error(t, err)
	for _, f := range files {
		require.NotContains(t, f.Text, "launch-token-value")
	}
}

func TestGuidance_TextPastTheCapIsCutOnARuneBoundaryAndMarkedCut(t *testing.T) {
	dir := realTemp(t)
	long := "a" + strings.Repeat("é", 200_000)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte(long), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.local.md"), []byte("xyz"), 0o600))

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	require.Len(t, files, 2)
	require.True(t, files[0].Cut)
	require.True(t, utf8.ValidString(files[0].Text))
	require.Equal(t, 256<<10-1, len(files[0].Text), "the cap falls inside an é, which is dropped whole")
	require.True(t, strings.HasPrefix(long, files[0].Text))
	require.Equal(t, domain.GuidanceFile{Name: "CLAUDE.local.md", Text: "x", Cut: true}, files[1], "both files share one cap")
}

func TestGuidance_WhenCLAUDEmdFillsTheRoomCLAUDElocalmdIsNamedAsLeftOut(t *testing.T) {
	dir := realTemp(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte(strings.Repeat("a", 300<<10)), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "CLAUDE.local.md"), []byte("Mine."), 0o600))

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	require.Len(t, files, 2)
	require.True(t, files[0].Cut)
	require.Equal(t, domain.GuidanceFile{Name: "CLAUDE.local.md", LeftOut: "there was no room left for it, so read the file for it"}, files[1])
}
