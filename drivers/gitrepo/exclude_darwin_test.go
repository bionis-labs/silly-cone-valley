package gitrepo_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestOpenWorktree_AnExcludeFileThatMayOnlyBeAppendedToGetsItsLineAppended(t *testing.T) {
	f := newFixture(t)
	exclude := filepath.Join(f.source, ".git", "info", "exclude")
	require.NoError(t, os.MkdirAll(filepath.Dir(exclude), 0o755))
	require.NoError(t, os.WriteFile(exclude, []byte("*.swp"), 0o644))
	require.NoError(t, unix.Chflags(exclude, unix.UF_APPEND))
	t.Cleanup(func() { _ = unix.Chflags(exclude, 0) })

	f.prepare(t)

	require.Equal(t, "*.swp\n/.scv/\n**/.claude/settings.local.json\n", readFile(t, exclude), "the owner's lines are never rewritten, only added to")
}
