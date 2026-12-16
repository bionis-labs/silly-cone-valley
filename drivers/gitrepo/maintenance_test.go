package gitrepo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func recordGitInvocations(t *testing.T) string {
	t.Helper()
	realGit, err := exec.LookPath("git")
	require.NoError(t, err)
	bin := t.TempDir()
	record := filepath.Join(t.TempDir(), "invocations")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"" + record + "\"\nexec \"" + realGit + "\" \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return record
}

func TestRunner_EveryGitCommandOfTheEngineSwitchesOffAutomaticMaintenance(t *testing.T) {
	record := recordGitInvocations(t)
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	f.merge(t, root, a, taskAUID)

	raw, err := os.ReadFile(record)
	require.NoError(t, err)
	var engine []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		if strings.Contains(line, "core.hooksPath=") {
			engine = append(engine, line)
		}
	}
	require.Greater(t, len(engine), 10, "the worktree, the goal branch and the merge all ran through the guarded runner")
	for _, line := range engine {
		require.Contains(t, line, "-c gc.auto=0", line)
		require.Contains(t, line, "-c maintenance.auto=false", line)
		require.Contains(t, line, "-c core.fsmonitor=false", line)
	}
}
