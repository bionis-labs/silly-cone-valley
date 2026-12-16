//go:build unix

package skillfs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestReadFolder_AFileWithMoreThanOneNameOnDiskIsRefused(t *testing.T) {
	lib, _ := newLibrary(t, shippedOf(nil))
	outside := filepath.Join(t.TempDir(), "secret.md")
	require.NoError(t, os.WriteFile(outside, []byte("top secret"), 0o600))
	dir := skillFolder(t, map[string]string{"SKILL.md": md("my-skill", "mine", "body")})
	require.NoError(t, os.Link(outside, filepath.Join(dir, "linked.md")))

	_, err := lib.ReadFolder(t.Context(), dir)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "hard link")
}
