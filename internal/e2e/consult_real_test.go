package e2e_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const boundaryAsk = "Is a caller that sends exactly max requests still allowed?"

func TestRealClaude_AQAConsultReadsTheWorkForItsOneQuestionAndSendsBackTheBoundaryBug(t *testing.T) {
	requireRealCLI(t, "to run a qa consult against the real claude CLI and your login")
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
	writeFile(t, source, "README.md", "a tiny rate limit helper\n")
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, "scv-e2e-real-consult")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), testLogger(), bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Limit", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	created, err := b.Task.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: domain.ContractInput{
		Title: "Add Allowed", Objective: "Add limit.Allowed(requests, max int) bool and a test.",
		Criteria: []string{"Allowed returns true when requests is at most max", "Allowed returns false when requests is more than max"},
	}})
	require.NoError(t, err)
	ready, err := b.Task.MakeReady(t.Context(), created.ID)
	require.NoError(t, err)
	id := domain.TaskID(ready.ID)
	repository, err := domain.ParseRepository(source)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	clone, err := prepareWorktree(t, b.Git, repository, branch, id)
	require.NoError(t, err)
	writeFile(t, clone.Root, "limit.go", buggyLimit)
	writeFile(t, clone.Root, "limit_test.go", thinLimitTest)
	shell(t, clone.Root, "git", "add", "-A")
	shell(t, clone.Root, "git", "commit", "--quiet", "-m", "add Allowed")
	head, err := b.Git.Head(t.Context(), clone.Root, id.Branch())
	require.NoError(t, err)

	runID := domain.RunID("11111111-1111-4111-8111-111111111111")
	_, err = store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		started, events, err := current.Start("dinesh", runID, domain.NewPin([]domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: clone.Base}}), time.Now())
		if err != nil {
			return current, nil, err
		}
		submitted, more, err := started.Submit(runID, head, []domain.ChecklistEntry{
			{Criterion: "a1", Met: true, Evidence: "limit.go Allowed and TestAllowed"}, {Criterion: "a2", Met: true, Evidence: "limit.go Allowed"},
		}, time.Now())
		if err != nil {
			return current, nil, err
		}
		consulted, asked, err := submitted.AskForConsult(domain.ConsultInput{Role: "qa", Ask: boundaryAsk}, time.Now())
		return consulted, slices.Concat(events, more, asked), err
	})
	require.NoError(t, err)
	submitted, err := store.GetTask(t.Context(), id)
	require.NoError(t, err)
	gates := domain.ProfileFor(submitted.Kind(), []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, submitted.Review()).Gates()
	consult := gates[len(gates)-1]
	require.Equal(t, "consult-qa", consult.ID().String())

	got, err := b.Review.Review(t.Context(), review.Request{Task: submitted, Gate: consult, Subject: submitted.Submitted(), Repository: repository})
	desk, deskErr := everyRun(t, b.Run)
	require.NoError(t, deskErr)
	for _, r := range desk.Runs {
		t.Cleanup(func() { removeCliFolders(t, realHome, r.Workspace) })
		require.Equal(t, domain.PersonaID("jianyang"), domain.PersonaID(r.PersonaID), "the qa on the floor takes the consult, not the reviewer")
		detail, detailErr := b.Run.Detail(t.Context(), r.ID, 0, 1000)
		require.NoError(t, detailErr)
		for _, e := range detail.Events {
			if m, ok := e.Event.(domain.RunMessage); ok && m.Role == domain.RoleAssistant {
				t.Logf("qa said: %s", strings.TrimSpace(m.Text))
			}
		}
	}

	require.NoError(t, err, "the consult gave no verdict; is claude logged in?")
	t.Logf("verdict: %s, %d findings, %d dropped", got.Verdict(), len(got.Findings()), got.Dropped())
	for _, f := range got.Findings() {
		t.Logf("finding [%s] %s %s:%d %s", f.Severity, f.Category, f.Path, f.Line, f.Text)
	}
	require.Equal(t, domain.ReviewChangesRequested, got.Verdict(), "the qa consult approved a boundary bug")
	for _, f := range got.Findings() {
		require.Equal(t, "question", f.Category, "a consult has its one question as its only category")
	}
}
