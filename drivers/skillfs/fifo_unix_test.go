//go:build unix

package skillfs_test

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestReadFolder_ANamedPipeIsRefusedWithoutBeingOpened(t *testing.T) {
	lib, _ := newLibrary(t, shippedOf(nil))
	dir := skillFolder(t, map[string]string{"SKILL.md": md("my-skill", "mine", "body")})
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe.md"), 0o644))

	_, err := lib.ReadFolder(t.Context(), dir)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "not a plain file")
}
