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
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const knowledgeRealCheck = "#!/bin/sh\nfor arg in \"$@\"; do\n  if [ \"$arg\" = \"--with-fixtures\" ]; then\n    echo \"check passed\"\n    exit 0\n  fi\ndone\necho \"fixtures missing\" >&2\nexit 1\n"

func TestRealClaude_ABuilderStartsWithAnEntryTheTeamKeptAndUsesTheFlagOnlyTheEntryNames(t *testing.T) {
	requireRealCLI(t, "to run a real builder with a seeded knowledge entry, with your login")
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
	writeFile(t, source, "README.md", "# Notes\n\nRun ./check.sh before you hand in any change.\n")
	writeFile(t, source, "check.sh", knowledgeRealCheck)
	require.NoError(t, os.Chmod(filepath.Join(source, "check.sh"), 0o755))
	writeFile(t, source, "notes.txt", "first\n")
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, "scv-e2e-real-knowledge")
	repository, err := domain.ParseRepository(source)
	require.NoError(t, err)
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	cfg.Claude.Login = env
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Notes", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	_, err = b.Knowledge.Save(t.Context(), knowledge.Writer{Author: domain.RecordAuthorOwner}, knowledge.SaveInput{
		Level: "project", Project: project.ID, Title: "check.sh needs --with-fixtures", When: "Running the project's check",
		Text: "Run ./check.sh --with-fixtures. Without the flag it fails with \"fixtures missing\"; that is not a bug in your change.",
	})
	require.NoError(t, err)
	created, err := b.Task.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: domain.ContractInput{
		Title: "Add a line to the notes", Objective: "Add the line \"second\" at the end of notes.txt. Run the project's check before you hand in, then commit and submit.",
		Criteria: []string{"notes.txt ends with the line second", "the project's check passes"}, Scope: []string{"*.txt"},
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

	var commands string
	entries, err := b.Task.History(t.Context(), ready.ID, 0, 1000)
	require.NoError(t, err)
	for _, e := range entries {
		if started, ok := e.Event.(domain.TaskStarted); ok {
			commands += strings.Join(toolInputsOf(t, b, started.RunID.String()), "\n")
		}
	}
	t.Logf("state %s; tool inputs:\n%s", view.State, commands)
	require.Contains(t, commands, "check.sh --with-fixtures", "the builder used the flag that only the entry names")
	require.Equal(t, "verified", view.State)
}
