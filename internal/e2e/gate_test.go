package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/drivers/system"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

type worktree struct {
	Root string
	Base domain.GitHash
}

func prepareWorktree(t *testing.T, git *gitrepo.Git, repository domain.Repository, branch domain.Branch, id domain.TaskID) (worktree, error) {
	t.Helper()
	base, err := git.BaseCommit(t.Context(), repository, branch)
	if err != nil {
		return worktree{}, err
	}
	return openWorktree(t, git, repository, id, base), nil
}

func openWorktree(t *testing.T, git *gitrepo.Git, repository domain.Repository, id domain.TaskID, base domain.GitHash) worktree {
	t.Helper()
	clone := worktree{Root: repository.TaskWorktree(id), Base: base}
	require.NoError(t, git.OpenWorktree(t.Context(), gitrepo.WorktreeRequest{Repository: repository, Path: clone.Root, Branch: id.Branch(), Base: base}))
	return clone
}

type gateWorld struct {
	git     *gitrepo.Git
	svc     *gate.Service
	source  domain.Repository
	clone   worktree
	profile domain.GateProfile
	task    domain.Task
}

func shell(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
	if args[0] == "git" {
		cmd = gittest.Command(t.Context(), args[1:]...)
	}
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

func newGateWorld(t *testing.T) *gateWorld {
	t.Helper()
	for _, binary := range []string{"git"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not installed", binary)
		}
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home := filepath.Join(base, "home")
	require.NoError(t, os.MkdirAll(home, 0o700))
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
	sourceDir := filepath.Join(base, "source")
	require.NoError(t, os.MkdirAll(sourceDir, 0o755))
	shell(t, sourceDir, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, sourceDir, "git", "config", "user.name", "Owner")
	shell(t, sourceDir, "git", "config", "user.email", "owner@example.com")
	writeFile(t, sourceDir, "go.mod", "module demo\n\ngo 1.21\n")
	writeFile(t, sourceDir, "limit.go", "package demo\n\nfunc Limit() int { return 100 }\n")
	writeFile(t, sourceDir, "limit_test.go", "package demo\n\nimport \"testing\"\n\nfunc TestLimit(t *testing.T) {\n\tif Limit() != 100 {\n\t\tt.Fatal(\"wrong limit\")\n\t}\n}\n")
	shell(t, sourceDir, "git", "add", ".")
	shell(t, sourceDir, "git", "commit", "--quiet", "-m", "base")

	git, err := gitrepo.New(filepath.Join(base, "git-scratch"), env)
	require.NoError(t, err)
	repository, err := domain.ParseRepository(sourceDir)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	baseCommit, err := git.BaseCommit(t.Context(), repository, branch)
	require.NoError(t, err)
	profile := domain.ProfileFor(domain.KindCode, []domain.Root{domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)}, domain.ReviewChoice{})
	taskID, err := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	clone := worktree{Root: repository.TaskWorktree(taskID), Base: baseCommit}
	require.NoError(t, git.OpenWorktree(t.Context(), gitrepo.WorktreeRequest{Repository: repository, Path: clone.Root, Branch: taskID.Branch(), Base: baseCommit}))
	return &gateWorld{
		git: git, svc: gate.New(git, system.New()), source: repository, clone: clone, profile: profile,
		task: startedTask(t, taskID, domain.RootIDOf(repository), baseCommit, profile),
	}
}

func startedTask(t *testing.T, id domain.TaskID, root domain.RootID, base domain.GitHash, profile domain.GateProfile) domain.Task {
	t.Helper()
	project, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Raise the limit", Objective: "Limit is 200", Criteria: []string{"Limit returns 200"}, Scope: []string{"*.go"}})
	require.NoError(t, err)
	created, _ := domain.CreateTask(id, project, contract, at())
	ready, _, err := created.MakeReady(at())
	require.NoError(t, err)
	started, _, err := ready.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: root, Commit: base}}), at())
	require.NoError(t, err)
	return started
}

func (w *gateWorld) submit(t *testing.T, met bool) (domain.Task, domain.Subject) {
	t.Helper()
	shell(t, w.clone.Root, "git", "add", "-A")
	shell(t, w.clone.Root, "git", "commit", "--quiet", "-m", "work")
	subject, err := w.git.Head(t.Context(), w.clone.Root, w.task.Branch())
	require.NoError(t, err)
	submitted, _, err := w.task.Submit("11111111-1111-4111-8111-111111111111", subject, []domain.ChecklistEntry{{Criterion: "a1", Met: met, Evidence: "TestLimit"}}, at())
	require.NoError(t, err)
	return submitted, subject
}

func (w *gateWorld) run(t *testing.T, submitted domain.Task, subject domain.Subject) []domain.Receipt {
	t.Helper()
	receipts, err := w.svc.Run(t.Context(), gate.Job{Task: submitted, Root: w.source.String(), Profile: w.profile, Subject: subject})
	require.NoError(t, err)
	return receipts
}

func verdicts(receipts []domain.Receipt) []string {
	var out []string
	for _, r := range receipts {
		out = append(out, r.Gate().String()+":"+string(r.Verdict()))
	}
	return out
}

func TestGates_ACorrectChangePassesTheGuardAndTheChecklistAndWaitsForTheReview(t *testing.T) {
	t.Parallel()
	w := newGateWorld(t)
	writeFile(t, w.clone.Root, "limit.go", "package demo\n\nfunc Limit() int { return 200 }\n")
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:pass"}, verdicts(receipts))
	judgement := w.profile.Judge(submitted.Delivery(), receipts)
	require.Equal(t, domain.JudgementPending, judgement.Outcome)
	require.Equal(t, "review", judgement.Gate.String())
}

func TestGates_AnUnmetCriterionFailsTheChecklistAndTheTaskIsSentBack(t *testing.T) {
	t.Parallel()
	w := newGateWorld(t)
	writeFile(t, w.clone.Root, "limit.go", "package demo\n\nfunc Limit() int { return 7 }\n")
	submitted, subject := w.submit(t, false)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:fail"}, verdicts(receipts))
	require.Contains(t, receipts[1].Evidence()[0].Summary, "not met")
	settled, events, err := submitted.Settle(w.profile, receipts, at())
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, settled.State())
	require.IsType(t, domain.TaskChangesRequested{}, events[0])
}

func TestGates_DeletingTheTestsIsANoteForTheReviewerAndNotAFailedGuard(t *testing.T) {
	t.Parallel()
	w := newGateWorld(t)
	require.NoError(t, os.Remove(filepath.Join(w.clone.Root, "limit_test.go")))
	submitted, subject := w.submit(t, true)

	receipts := w.run(t, submitted, subject)

	require.Equal(t, []string{"guard:pass", "checklist:pass"}, verdicts(receipts))
	require.Contains(t, receipts[0].Evidence()[0].Notes, "This task deleted 1 protected file: \"limit_test.go\".")
}

func at() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) }
