//go:build unix

package sshfile_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshfile"
)

func TestAppend_RefusesAFifo(t *testing.T) {
	home := t.TempDir()
	seed(t, home, "")
	require.NoError(t, os.Remove(keysPath(home)))
	require.NoError(t, syscall.Mkfifo(filepath.Join(home, ".ssh", "authorized_keys"), 0o600))

	_, err := sshfile.New(home).Append(t.Context(), line, blob)

	require.ErrorIs(t, err, domain.ErrConflict)
	requireLinked(t, err, keysPath(home))
}
