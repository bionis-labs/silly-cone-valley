package opener_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/opener"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func script(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "args.txt")
	path := filepath.Join(dir, "fake-open")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+out+"\n"), 0o755))
	return path, out
}

func TestOpen_PassesAnHttpsAddressToTheCommand(t *testing.T) {
	path, out := script(t)

	require.NoError(t, opener.WithCommand(path, "--flag").Open(t.Context(), "https://github.com/o/r/pull/9"))

	eventually.Until(t, func() bool {
		raw, err := os.ReadFile(out)
		return err == nil && string(raw) == "--flag\nhttps://github.com/o/r/pull/9\n"
	}, 5e9, 20e6)
}

func TestOpen_RefusesAnythingThatIsNotAPlainHttpsAddress(t *testing.T) {
	path, out := script(t)
	o := opener.WithCommand(path)

	for _, bad := range []string{"http://x.example", "javascript:alert(1)", "file:///etc/passwd", "https://x.example/a b", "https://x.example/\nrm", ""} {
		require.Error(t, o.Open(t.Context(), bad), bad)
	}
	require.NoFileExists(t, out)
}

func TestOpen_ASystemWithoutTheCommandSaysSo(t *testing.T) {
	require.ErrorContains(t, opener.WithCommand("definitely-not-installed-xyz").Open(t.Context(), "https://x.example"), "not installed")
}

func TestOpen_AnAnsweredRequestDoesNotKillTheCommandItStarted(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "args.txt")
	path := filepath.Join(dir, "slow-open")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nsleep 0.3\nprintf '%s\\n' \"$@\" > "+out+"\n"), 0o755))
	ctx, answered := context.WithCancel(t.Context())

	require.NoError(t, opener.WithCommand(path).Open(ctx, "https://example.org/a"))
	answered()

	eventually.Until(t, func() bool {
		raw, err := os.ReadFile(out)
		return err == nil && string(raw) == "https://example.org/a\n"
	}, 5e9, 20e6)
}

func TestOpen_ARequestThatIsAlreadyOverStartsNothing(t *testing.T) {
	path, out := script(t)
	ctx, over := context.WithCancel(t.Context())
	over()

	require.ErrorIs(t, opener.WithCommand(path).Open(ctx, "https://example.org/a"), context.Canceled)
	require.NoFileExists(t, out)
}
