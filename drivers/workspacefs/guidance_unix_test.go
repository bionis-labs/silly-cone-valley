//go:build unix

package workspacefs_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/workspacefs"
)

func TestGuidance_APipeNamedCLAUDEmdIsSkippedAtOnceAndNeverWaitedOn(t *testing.T) {
	dir := realTemp(t)
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "CLAUDE.md"), 0o600))
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "CLAUDE.local.md"), 0o600))
	type answer struct {
		files []domain.GuidanceFile
		err   error
	}
	done := make(chan answer, 1)

	go func() {
		files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)
		done <- answer{files, err}
	}()

	select {
	case got := <-done:
		require.NoError(t, got.err)
		require.Empty(t, got.files)
	case <-time.After(5 * time.Second):
		t.Fatal("reading the guidance waited on a pipe")
	}
}

func TestGuidance_ALinkToARegularFileInsideTheFolderIsRead(t *testing.T) {
	dir := realTemp(t)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "docs"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "docs", "agents.md"), []byte("Shared rules."), 0o600))
	require.NoError(t, os.Symlink(filepath.Join("docs", "agents.md"), filepath.Join(dir, "CLAUDE.md")))

	files, err := workspacefs.New(realTemp(t)).Guidance(t.Context(), dir)

	require.NoError(t, err)
	require.Equal(t, []domain.GuidanceFile{{Name: "CLAUDE.md", Text: "Shared rules."}}, files)
}
