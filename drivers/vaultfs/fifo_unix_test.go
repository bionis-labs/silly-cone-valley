//go:build unix

package vaultfs_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
)

func TestGit_AHeadFileThatIsNotARegularFileIsNeverReadAndIsReportedAsTampering(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	head := filepath.Join(r.dir, ".git", "HEAD")
	require.NoError(t, os.Remove(head))
	require.NoError(t, syscall.Mkfifo(head, 0o600))
	opened := make(chan *vaultfs.Vault, 1)

	go func() {
		vault, err := vaultfs.Open(r.dir, gitFor(t))
		if err != nil {
			opened <- nil
			return
		}
		opened <- vault
	}()

	select {
	case vault := <-opened:
		require.NotNil(t, vault)
		t.Cleanup(func() { require.NoError(t, vault.Close()) })
		require.Contains(t, vault.State().Detail, "HEAD")
	case <-time.After(5 * time.Second):
		t.Fatal("opening the vault blocked on a HEAD that is a pipe")
	}
}
