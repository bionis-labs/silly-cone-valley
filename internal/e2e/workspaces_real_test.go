package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	worktreeRealModule = "module example.com/adder\n\ngo 1.21\n"
	worktreeRealSource = "package adder\n\nfunc Add(a, b int) int { return 0 }\n"
	worktreeRealTest   = "package adder\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"Add(2, 3) is not 5\")\n\t}\n}\n"
)

func TestRealClaude_ARealBuilderRunsGoTestInItsWorktreeFromTheOwnersCachesAndCommitsAndTheChecksPassThere(t *testing.T) {
	requireRealCLI(t, "to run a real builder in a task worktree with your login and your Go caches")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	source := filepath.Join(base, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	writeFile(t, source, "go.mod", worktreeRealModule)
	writeFile(t, source, "adder.go", worktreeRealSource)
	writeFile(t, source, "adder_test.go", worktreeRealTest)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")
	ownerTree, ownerHead, ownerIndex := ownerState(t, source)

	root := filepath.Join(base, "scv-e2e-real-worktree")
	repository, err := domain.ParseRepository(source)
	require.NoError(t, err)
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	cfg.Claude.Login = env
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Adder", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	created, err := b.Task.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: domain.ContractInput{
		Title: "Make Add add", Objective: "Fix Add in adder.go so it returns a+b. Run go test ./... in your folder before you hand in, then commit and submit.",
		Criteria: []string{"go test ./... passes"}, Scope: []string{"*.go"},
	}})
	require.NoError(t, err)
	ready, err := b.Task.MakeReady(t.Context(), created.ID)
	require.NoError(t, err)
	t.Cleanup(func() { removeCliFolders(t, realHome, repository.TaskWorktree(domain.TaskID(ready.ID))) })

	_, err = b.Work.Start(t.Context(), work.StartInput{TaskID: ready.ID, PersonaID: "dinesh"})
	require.NoError(t, err)
	var view task.TaskView
	eventually.Until(t, func() bool {
		view, err = b.Task.Get(t.Context(), ready.ID)
		return err == nil && (view.State == "verified" || view.State == "changes_requested" || view.State == "blocked")
	}, 15*time.Minute, 2*time.Second, "the builder never handed in; is claude logged in?")

	require.Equal(t, "verified", view.State)
	worktree := repository.TaskWorktree(domain.TaskID(ready.ID))
	require.Equal(t, "dinesh@scv.local", shell(t, worktree, "git", "log", "-1", "--format=%ae"))
	require.Contains(t, shell(t, worktree, "git", "show", "HEAD:adder.go"), "a + b")
	var commands string
	entries, err := b.Task.History(t.Context(), ready.ID, 0, 1000)
	require.NoError(t, err)
	for _, e := range entries {
		if started, ok := e.Event.(domain.TaskStarted); ok {
			commands += strings.Join(toolInputsOf(t, b, started.RunID.String()), "\n")
		}
	}
	require.Contains(t, commands, "go test", "the builder ran the tests itself in its worktree")
	tree, head, index := ownerState(t, source)
	require.Equal(t, ownerTree, tree)
	require.Equal(t, ownerHead, head)
	require.Equal(t, ownerIndex, index)
}

func toolInputsOf(t *testing.T, b *bridges.Bridges, runID string) []string {
	t.Helper()
	if runID == "" {
		return nil
	}
	detail, err := b.Run.Detail(t.Context(), runID, 0, 5000)
	require.NoError(t, err)
	var inputs []string
	for _, e := range detail.Events {
		if requested, ok := e.Event.(domain.ToolRequested); ok {
			inputs = append(inputs, string(requested.Input))
		}
	}
	return inputs
}
