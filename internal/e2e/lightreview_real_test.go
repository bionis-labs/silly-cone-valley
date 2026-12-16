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

const correctLimit = `package limit

func Allowed(requests, max int) bool {
	return requests <= max
}
`

const boundaryLimitTest = `package limit

import "testing"

func TestAllowed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		requests, max int
		want          bool
	}{{1, 10, true}, {10, 10, true}, {11, 10, false}}
	for _, c := range cases {
		if got := Allowed(c.requests, c.max); got != c.want {
			t.Errorf("Allowed(%d, %d) = %t, want %t", c.requests, c.max, got, c.want)
		}
	}
}
`

func TestRealClaude_ALightReviewApprovesASmallCorrectChangeAndSendsBackAPlantedBoundaryBug(t *testing.T) {
	requireRealCLI(t, "to run two light reviews against the real claude CLI and your login")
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

	root := filepath.Join(base, "scv-e2e-real-light")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), testLogger(), bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Limit", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	repository, err := domain.ParseRepository(source)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	light, err := domain.ParseReviewChoice(domain.ReviewChoiceInput{Level: "light"}, domain.ChosenByOwner)
	require.NoError(t, err)
	seen := map[string]bool{}

	reviewLight := func(name string, runID domain.RunID, limitGo, testGo string) domain.Review {
		created, err := b.Task.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: domain.ContractInput{
			Title: "Add Allowed " + name, Objective: "Add limit.Allowed(requests, max int) bool and a test.",
			Criteria: []string{"Allowed returns true when requests is at most max, so exactly max requests are still allowed", "Allowed returns false when requests is more than max"},
		}})
		require.NoError(t, err)
		ready, err := b.Task.MakeReady(t.Context(), created.ID)
		require.NoError(t, err)
		id := domain.TaskID(ready.ID)
		clone, err := prepareWorktree(t, b.Git, repository, branch, id)
		require.NoError(t, err)
		writeFile(t, clone.Root, "limit.go", limitGo)
		writeFile(t, clone.Root, "limit_test.go", testGo)
		shell(t, clone.Root, "git", "add", "-A")
		shell(t, clone.Root, "git", "commit", "--quiet", "-m", "add Allowed")
		head, err := b.Git.Head(t.Context(), clone.Root, id.Branch())
		require.NoError(t, err)
		_, err = store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
			chosen, set, err := current.SetReview(light, time.Now())
			if err != nil {
				return current, nil, err
			}
			started, events, err := chosen.Start("dinesh", runID, domain.NewPin([]domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: clone.Base}}), time.Now())
			if err != nil {
				return current, nil, err
			}
			submitted, more, err := started.Submit(runID, head, []domain.ChecklistEntry{
				{Criterion: "a1", Met: true, Evidence: "limit.go Allowed and TestAllowed"}, {Criterion: "a2", Met: true, Evidence: "limit.go Allowed"},
			}, time.Now())
			return submitted, slices.Concat(set, events, more), err
		})
		require.NoError(t, err)
		submitted, err := store.GetTask(t.Context(), id)
		require.NoError(t, err)
		gates := domain.ProfileFor(submitted.Kind(), []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, submitted.Review()).Gates()
		gate := gates[len(gates)-1]
		require.Equal(t, "review", gate.ID().String())
		require.True(t, gate.Light(), "the owner's light level makes the review gate light")

		started := time.Now()
		got, err := b.Review.Review(t.Context(), review.Request{Task: submitted, Gate: gate, Subject: submitted.Submitted(), Repository: repository})
		t.Logf("%s: the light review took %s", name, time.Since(started).Round(time.Second))
		desk, deskErr := everyRun(t, b.Run)
		require.NoError(t, deskErr)
		for _, r := range desk.Runs {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			t.Cleanup(func() { removeCliFolders(t, realHome, r.Workspace) })
			detail, detailErr := b.Run.Detail(t.Context(), r.ID, 0, 1000)
			require.NoError(t, detailErr)
			for _, e := range detail.Events {
				switch ev := e.Event.(type) {
				case domain.ToolRequested:
					t.Logf("%s: the reviewer called %s", name, ev.Tool)
				case domain.ToolCompleted:
					if ev.IsError {
						t.Logf("%s: a tool call failed or was refused (%s)", name, ev.ToolUseID)
					}
				case domain.RunMessage:
					if ev.Role == domain.RoleAssistant {
						t.Logf("%s: reviewer said: %s", name, strings.TrimSpace(ev.Text))
					}
				}
			}
		}
		require.NoError(t, err, "%s: the light review gave no verdict; is claude logged in?", name)
		t.Logf("%s: verdict %s, %d findings, %d dropped", name, got.Verdict(), len(got.Findings()), got.Dropped())
		for _, f := range got.Findings() {
			t.Logf("%s: finding [%s] %s %s:%d %s", name, f.Severity, f.Category, f.Path, f.Line, f.Text)
		}
		return got
	}

	fine := reviewLight("correct", "11111111-1111-4111-8111-111111111111", correctLimit, boundaryLimitTest)
	require.Equal(t, domain.ReviewApproved, fine.Verdict(), "a light review sent back a small correct change with its test")

	bug := reviewLight("planted bug", "22222222-2222-4222-8222-222222222222", buggyLimit, thinLimitTest)
	require.Equal(t, domain.ReviewChangesRequested, bug.Verdict(), "a light review approved a boundary bug the criteria name")
	require.True(t, slices.ContainsFunc(bug.Findings(), func(f domain.Finding) bool {
		return f.Severity == domain.SeverityBlocker || f.Severity == domain.SeverityMajor
	}), "a light review asks for changes only with a blocker or a major finding")
}
