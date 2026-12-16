package main

import (
	"errors"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGitProblem_NamesWhatTheOwnerCanDoAboutEachFailure(t *testing.T) {
	require.NoError(t, gitProblem("git version 2.50.0", nil))
	require.ErrorContains(t, gitProblem("", exec.ErrNotFound), "Install Git")
	shim := gitProblem("xcode-select: note: No developer tools were found, requesting install.", errors.New("exit status 1"))
	require.ErrorContains(t, shim, "command line developer tools")
	require.ErrorContains(t, gitProblem("boom\n", errors.New("exit status 1")), "git does not run on this Mac: boom")
}
