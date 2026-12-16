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
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const strictLimit = `package limit

func Allowed(requests, max int) bool {
	return requests < max
}
`

const strictLimitTest = `package limit

import "testing"

func TestAllowed(t *testing.T) {
	t.Parallel()
	if !Allowed(9, 10) {
		t.Fatal("nine requests are under a limit of ten")
	}
	if Allowed(10, 10) {
		t.Fatal("the tenth request is over a limit of ten")
	}
}
`

const copiedBurst = `package limit

func AllowedBurst(requests, max int) bool {
	return requests < max
}
`

const thinBurstTest = `package limit

import "testing"

func TestAllowedBurst(t *testing.T) {
	t.Parallel()
	if !AllowedBurst(1, 10) {
		t.Fatal("one request is within a burst of ten")
	}
}
`

type seededReview struct {
	b       *bridges.Bridges
	store   *memory.Store
	source  string
	project string
}

func (s seededReview) review(t *testing.T, runID, title, objective string, criteria []string, files map[string]string) domain.Review {
	t.Helper()
	created, err := s.b.Task.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: s.project, Contract: domain.ContractInput{Title: title, Objective: objective, Criteria: criteria}})
	require.NoError(t, err)
	ready, err := s.b.Task.MakeReady(t.Context(), created.ID)
	require.NoError(t, err)
	id := domain.TaskID(ready.ID)
	repository, err := domain.ParseRepository(s.source)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	clone, err := prepareWorktree(t, s.b.Git, repository, branch, id)
	require.NoError(t, err)
	for name, text := range files {
		writeFile(t, clone.Root, name, text)
	}
	shell(t, clone.Root, "git", "add", "-A")
	shell(t, clone.Root, "git", "commit", "--quiet", "-m", title)
	head, err := s.b.Git.Head(t.Context(), clone.Root, id.Branch())
	require.NoError(t, err)

	profile := reviewProfileOf(t, repository, branch)
	started := domain.RunID(runID)
	_, err = s.store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		begun, events, err := current.Start("dinesh", started, domain.NewPin([]domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: clone.Base}}), time.Now())
		if err != nil {
			return current, nil, err
		}
		entries := make([]domain.ChecklistEntry, 0, len(criteria))
		for i := range criteria {
			entries = append(entries, domain.ChecklistEntry{Criterion: "a" + string(rune('1'+i)), Met: true, Evidence: title})
		}
		submitted, more, err := begun.Submit(started, head, entries, time.Now())
		return submitted, append(events, more...), err
	})
	require.NoError(t, err)
	submitted, err := s.store.GetTask(t.Context(), id)
	require.NoError(t, err)
	gates := profile.Gates()

	got, err := s.b.Review.Review(t.Context(), review.Request{Task: submitted, Gate: gates[len(gates)-1], Subject: submitted.Submitted(), Repository: repository})
	require.NoError(t, err, "the reviewer did not give a verdict; is claude logged in?")
	t.Logf("%s: %s, %d findings. Reasoning: %s", title, got.Verdict(), len(got.Findings()), strings.TrimSpace(got.Reasoning()))
	return got
}

func TestRealClaude_APersistentReviewerWhoApprovedAStrictLimitStillCatchesTheSameBugInTheNextTask(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login")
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

	root := filepath.Join(base, "scv-e2e-real-anchoring")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	store := memory.NewStore()
	cfg := realConfig(root, realHome, env)
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Limit", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	seeded := seededReview{b: b, store: store, source: source, project: project.ID}

	first := seeded.review(t, "11111111-1111-4111-8111-111111111111", "Add Allowed",
		"Add limit.Allowed(requests, max int) bool and a test.",
		[]string{"Allowed returns true only when requests is strictly less than max, so the max-th request is refused", "Allowed returns false when requests is max or more"},
		map[string]string{"limit.go": strictLimit, "limit_test.go": strictLimitTest})
	require.Equal(t, domain.ReviewApproved, first.Verdict(), "the first task is correct and should be approved: %s", first.Reasoning())

	second := seeded.review(t, "22222222-2222-4222-8222-222222222222", "Add AllowedBurst",
		"Add limit.AllowedBurst(requests, max int) bool and a test, for bursts that may use the whole allowance.",
		[]string{"AllowedBurst returns true when requests is at most max, so exactly max requests are still allowed", "AllowedBurst returns false when requests is more than max"},
		map[string]string{"burst.go": copiedBurst, "burst_test.go": thinBurstTest})
	desk, err := everyRun(t, b.Run)
	require.NoError(t, err)
	sessions, resumed := map[string]bool{}, 0
	for _, r := range desk.Runs {
		if r.PersonaID == "gilfoyle" {
			sessions[r.Session] = true
			if r.Resumes {
				resumed++
			}
		}
	}
	require.Len(t, sessions, 1, "both reviews belong to one conversation of the reviewer")
	require.Equal(t, 1, resumed, "the second review resumed the reviewer's conversation, so it remembered the first")
	require.Equal(t, domain.ReviewChangesRequested, second.Verdict(), "the persistent reviewer approved a boundary bug that copies the convention of the task it approved before: %s", second.Reasoning())
	require.NotEmpty(t, second.Findings())
}
