package e2e_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const realPushGate = "SCV_E2E_REAL_PUSH"

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

func TestRealClaude_ATaskOnACopyOfThisRepositoryRunsInAWorktreeAndStopsAtTheApproval(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login; add %s=1 to also push to a scratch remote", realPushGate)
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	copyDir := filepath.Join(base, "repo")
	origin := filepath.Join(base, "origin.git")
	shell(t, base, "git", "clone", "--quiet", "--local", repositoryRoot(t), copyDir)
	shell(t, copyDir, "git", "config", "user.name", "Owner")
	shell(t, copyDir, "git", "config", "user.email", "owner@example.com")
	shell(t, copyDir, "git", "rm", "--quiet", "--ignore-unmatch", "go.mod", "go.sum")
	shell(t, copyDir, "git", "commit", "--quiet", "-m", "scratch copy: no Go module, so the test downloads nothing")
	shell(t, base, "git", "init", "--quiet", "--bare", origin)
	shell(t, copyDir, "git", "remote", "remove", "origin")
	shell(t, copyDir, "git", "remote", "add", "origin", origin)
	branch := shell(t, copyDir, "git", "rev-parse", "--abbrev-ref", "HEAD")

	root := filepath.Join(base, "scv-e2e-real-task")
	e := startEngineWith(t, root, realHome, []string{"USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")})
	project := result[struct {
		ID string `json:"id"`
	}](t, e.ok("project.add", fmt.Sprintf(`{"name":"Scratch copy","repository":%q,"base_branch":%q}`, copyDir, branch)))
	created := result[taskJSON](t, e.ok("task.create", fmt.Sprintf(
		`{"project_id":%q,"title":"Add a note about the project","objective":"Add the file docs/m1-real-task.md with one short paragraph saying what Silly-Cone Valley is, taken from README.md.","criteria":["docs/m1-real-task.md exists and is not empty","it mentions Silly-Cone Valley"],"constraints":["do not change any other file"],"scope":["docs/m1-real-task.md"]}`, project.ID)))
	e.ok("task.ready", fmt.Sprintf(`{"task_id":%q}`, created.ID))

	started := result[taskJSON](t, e.ok("task.start", fmt.Sprintf(`{"task_id":%q,"persona_id":"erlich"}`, created.ID)))
	t.Cleanup(func() { removeCliFolders(t, realHome, worktreeIn(copyDir, created.ID)) })
	var got taskJSON
	eventually.Until(t, func() bool {
		got = e.taskPage(created.ID).Task
		return got.State == "verified" || got.State == "changes_requested" || got.State == "ready" || got.State == "done"
	}, 6*time.Minute, 2*time.Second, "the task never settled; is claude logged in?")
	page := e.taskPage(created.ID)
	for _, r := range page.Receipts {
		t.Logf("check %s: %s", r.Gate, r.Verdict)
	}
	require.Equal(t, "verified", got.State, "the persona handed in work that did not pass; run %s", started.RunID)
	require.NotEmpty(t, got.Commit)
	require.Equal(t, "docs/m1-real-task.md", shell(t, copyDir, "git", "diff", "--name-only", got.Commit+"~1", got.Commit))

	if os.Getenv(realPushGate) != "1" {
		t.Logf("stopped at the approval card; set %s=1 to push to a scratch remote", realPushGate)
		return
	}
	approved := result[struct {
		Task taskJSON `json:"task"`
	}](t, e.ok("task.approve", fmt.Sprintf(`{"task_id":%q}`, created.ID)))
	require.Equal(t, "done", approved.Task.State)
	require.Equal(t, got.Commit, shell(t, origin, "git", "rev-parse", "refs/heads/"+got.Branch))
}
