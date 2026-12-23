//go:build !windows

package cliupdater

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func script(t *testing.T, body string) (binary, dir string) {
	t.Helper()
	dir = t.TempDir()
	binary = filepath.Join(dir, "cli")
	require.NoError(t, os.WriteFile(binary, []byte("#!/bin/sh\n"+body+"\n"), 0o700))
	return binary, dir
}

func written(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.TrimSpace(string(text))
}

func TestUpdate_RunsTheCLIsOwnUpdateCommandInTheOwnersEnvironment(t *testing.T) {
	binary, dir := script(t, `echo "$# $1 $OWNERS $(pwd -P)" > said`)
	real, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)

	require.NoError(t, New([]string{"PATH=/usr/bin:/bin", "OWNERS=yes"}, dir).Update(t.Context(), binary))

	require.Equal(t, "1 update yes "+real, written(t, filepath.Join(dir, "said")))
}

func TestUpdate_AFailureIsTheEndOfWhatTheCLISaidOnOneLine(t *testing.T) {
	binary, dir := script(t, "echo Checking for updates\nprintf '  \\033[31mNo network\\033[0m\\n' >&2\nexit 1")
	require.EqualError(t, New(nil, dir).Update(t.Context(), binary), "Checking for updates No network")

	silent, dir := script(t, "exit 3")
	require.EqualError(t, New(nil, dir).Update(t.Context(), silent), "exit status 3")

	long, dir := script(t, "i=0; while [ $i -lt 400 ]; do echo line$i; i=$((i+1)); done; echo the reason; exit 1")
	err := New(nil, dir).Update(t.Context(), long)
	require.ErrorContains(t, err, "the reason")
	require.LessOrEqual(t, len(err.Error()), tailBytes+len("…"))

	require.ErrorContains(t, New(nil, dir).Update(t.Context(), filepath.Join(dir, "gone")), "The update could not start")
}

func TestUpdate_StopsAnUpdateAndItsChildrenPastTheLimit(t *testing.T) {
	binary, dir := script(t, "(sleep 2; touch late) & wait")
	u := New([]string{"PATH=/usr/bin:/bin"}, dir)
	u.limit = 200 * time.Millisecond

	require.EqualError(t, u.Update(t.Context(), binary), "The update did not finish in 0 minutes.")

	eventually.Never(t, func() bool {
		_, err := os.Stat(filepath.Join(dir, "late"))
		return err == nil
	}, 3*time.Second, 100*time.Millisecond, "the child was stopped too")
}

func TestUpdate_AnEngineThatEndsLeavesTheUpdateToFinish(t *testing.T) {
	binary, dir := script(t, "touch begun; sleep 1; echo still talking; touch finished")
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() { result <- New([]string{"PATH=/usr/bin:/bin"}, dir).Update(ctx, binary) }()
	exists := func(name string) func() bool {
		return func() bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
	}
	eventually.Until(t, exists("begun"), time.Minute, 5*time.Millisecond)
	cancel()
	require.ErrorIs(t, <-result, context.Canceled)
	require.False(t, exists("finished")())
	eventually.Until(t, exists("finished"), time.Minute, 20*time.Millisecond)
}
