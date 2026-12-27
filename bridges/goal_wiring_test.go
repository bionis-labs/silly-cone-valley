package bridges_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type goalDesk struct {
	t       *testing.T
	b       *bridges.Bridges
	store   *memory.Store
	goal    domain.Goal
	ids     []domain.TaskID
	root    string
	rootB   domain.GitHash
	project domain.Project
	profile domain.GateProfile
}

func shellIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
	if args[0] == "git" {
		cmd = gittest.Command(t.Context(), args[1:]...)
	}
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func newGoalDesk(t *testing.T) *goalDesk {
	t.Helper()
	bin := bridges.FakeClaude
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home := filepath.Join(base, "home")
	require.NoError(t, os.MkdirAll(home, 0o700))
	source := filepath.Join(base, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shellIn(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shellIn(t, source, "git", "config", "user.name", "Owner")
	shellIn(t, source, "git", "config", "user.email", "owner@example.com")
	require.NoError(t, os.WriteFile(filepath.Join(source, "shared.txt"), []byte("one\n"), 0o644))
	shellIn(t, source, "git", "add", ".")
	shellIn(t, source, "git", "commit", "--quiet", "-m", "base")

	cfg := config.Defaults(filepath.Join(base, "root"), home)

	cfg.Team = config.TeamFull
	cfg.Standup.Off = true
	cfg.Claude = config.Claude{Binary: bin, Env: []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "SCV_FAKE_CLAUDE=reviewapprove"}}
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), cfg, logger, bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, b.Drain(context.Background()))
		require.NoError(t, b.Close())
	})
	added, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Demo", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	projectID, err := domain.ParseProjectID(added.ID)
	require.NoError(t, err)
	project, err := store.GetProject(t.Context(), projectID)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	rootBase, err := b.Git.BaseCommit(t.Context(), project.Home().Repository(), branch)
	require.NoError(t, err)

	d := &goalDesk{t: t, b: b, store: store, rootB: rootBase, project: project, profile: domain.ProfileFor(domain.KindCode, project.Roots(), domain.ReviewChoice{})}
	d.seedGoal()
	d.root, err = b.Git.OpenGoalBranch(t.Context(), d.goal.Branch(), project.Home().Repository(), rootBase)
	require.NoError(t, err)
	return d
}

func (d *goalDesk) seedGoal() {
	d.t.Helper()
	goalID, _ := domain.ParseGoalID(uuid.New().String())
	brief, _ := domain.ParseBrief("Change the shared file twice")
	submitted, events := domain.SubmitGoal(goalID, d.project.ID(), brief, []domain.RootCommit{{Root: d.project.Home().ID(), Commit: d.rootB}}, time.Now())
	require.NoError(d.t, d.store.SaveGoal(d.t.Context(), submitted, events...))
	var items []domain.PlanItemInput
	for i := range 2 {
		id, err := domain.ParseTaskID(uuid.New().String())
		require.NoError(d.t, err)
		d.ids = append(d.ids, id)
		items = append(items, domain.PlanItemInput{
			Key: "t" + string(rune('1'+i)), Role: "builder", Size: "S",
			Contract: domain.ContractInput{Title: "Edit " + string(rune('1'+i)), Objective: "edit shared.txt", Criteria: []string{"edited"}},
			Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
		})
	}
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "two edits", Items: items})
	require.NoError(d.t, err)
	var approved domain.Goal
	approved, err = d.store.UpdateGoal(d.t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		proposed, e1, err := g.Propose(plan, time.Now())
		if err != nil {
			return g, nil, err
		}
		next, e2, err := proposed.Approve(d.ids, time.Now())
		return next, append(e1, e2...), err
	})
	require.NoError(d.t, err)
	d.goal = approved
	for i, id := range d.ids {
		contract, err := domain.ParseContract(items[i].Contract)
		require.NoError(d.t, err)
		created, _, err := domain.CreateGoalTask(id, d.project.ID(), goalID, nil, "", domain.KindCode, domain.SizeS, 0, contract, time.Now())
		require.NoError(d.t, err)
		require.NoError(d.t, d.store.SaveTask(d.t.Context(), created))
	}
}

func (d *goalDesk) submit(id domain.TaskID, content string) {
	d.t.Helper()
	tip, err := d.b.Git.Tip(d.t.Context(), d.root, d.goal.Branch())
	require.NoError(d.t, err)
	clone := struct {
		Root string
		Base domain.GitHash
	}{Root: d.project.Home().Repository().TaskWorktree(id), Base: tip.Commit()}
	require.NoError(d.t, d.b.Git.OpenWorktree(d.t.Context(), gitrepo.WorktreeRequest{Repository: d.project.Home().Repository(), Path: clone.Root, Branch: id.Branch(), Base: tip.Commit()}))
	run := domain.RunID(uuid.New().String())
	_, err = d.store.UpdateTask(d.t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Start("erlich", run, domain.NewPin([]domain.RootCommit{{Root: d.project.Home().ID(), Commit: clone.Base}}), time.Now())
	})
	require.NoError(d.t, err)
	require.NoError(d.t, os.WriteFile(filepath.Join(clone.Root, "shared.txt"), []byte(content+"\n"), 0o644))
	shellIn(d.t, clone.Root, "git", "add", "-A")
	shellIn(d.t, clone.Root, "git", "commit", "--quiet", "-m", content)
	head, err := d.b.Git.Head(d.t.Context(), clone.Root, id.Branch())
	require.NoError(d.t, err)
	_, err = d.store.UpdateTask(d.t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Submit(run, head, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "shared.txt"}}, time.Now())
	})
	require.NoError(d.t, err)
}

func (d *goalDesk) task(id domain.TaskID) domain.Task {
	d.t.Helper()
	got, err := d.store.GetTask(context.Background(), id)
	require.NoError(d.t, err)
	return got
}

func (d *goalDesk) settle() {
	d.b.Verify.Wait()
	d.b.Integrate.Wait()
}

func TestWiring_AVerifiedGoalTaskIsMergedByTheIntegratorWithoutAnyApprovalAndAConflictGoesBackToABuilder(t *testing.T) {
	d := newGoalDesk(t)
	first, second := d.ids[0], d.ids[1]
	d.submit(first, "two")
	d.submit(second, "three")
	d.b.Verify.Queue(first)
	d.settle()

	require.Equal(t, domain.TaskStateDone, d.task(first).State(), "the gates passed, so the integrator merged it with no push approval")
	require.Empty(t, d.task(first).Landings())

	d.b.Schedule.Start()
	d.b.Verify.Queue(second)
	d.settle()

	eventually.Until(t, func() bool {
		got := d.task(second)
		return got.State() == domain.TaskStateActive && got.Attempts() == 2
	}, 30*time.Second, 50*time.Millisecond, "a merge failure goes back to a builder through the scheduler, like a failed gate")
	got := d.task(second)
	require.Contains(t, got.MergeReport(), "shared.txt")
	tip, err := d.b.Git.Tip(t.Context(), d.root, d.goal.Branch())
	require.NoError(t, err)
	require.Equal(t, tip.Commit(), got.Pin().Base(""))
	goal, err := d.store.GetGoal(t.Context(), d.goal.ID())
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, goal.State())
}

func TestWiring_ARecoveredEngineMergesAVerifiedGoalTaskThatNeverGotItsMerge(t *testing.T) {
	d := newGoalDesk(t)
	first := d.ids[0]
	d.submit(first, "two")
	submitted := d.task(first)
	var receipts []domain.Receipt
	for _, g := range d.profile.Gates() {
		receipt, err := domain.NewReceipt(first, g.ID(), submitted.Submitted(), domain.VerdictPass, nil, time.Now(), time.Now())
		require.NoError(t, err)
		require.NoError(t, d.store.SaveReceipt(t.Context(), receipt, receipt.Recorded()))
		receipts = append(receipts, receipt)
	}
	_, err := d.store.UpdateTask(t.Context(), first, func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Settle(d.profile, receipts, time.Now())
	})
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, d.task(first).State())

	require.NoError(t, d.b.Recover(t.Context()))
	d.settle()

	require.Equal(t, domain.TaskStateDone, d.task(first).State())
}

func TestWiring_AGoalTaskSentBackIsLeftToTheSchedulerSoTheWorkServiceNeverRestartsItOnItsOwn(t *testing.T) {
	d := newGoalDesk(t)
	first, second := d.ids[0], d.ids[1]
	d.submit(first, "two")
	d.submit(second, "three")
	d.b.Verify.Queue(first)
	d.settle()
	d.b.Verify.Queue(second)
	d.settle()

	eventually.Never(t, func() bool {
		return d.task(second).State() != domain.TaskStateChangesRequested
	}, 3*time.Second, 100*time.Millisecond, "with no scheduler running nothing sends the conflicted task back to work")
	require.Equal(t, 1, d.task(second).Attempts())
	require.Contains(t, d.task(second).MergeReport(), "shared.txt")
}

func TestWiring_TheSchedulerKnowsTheAttemptLimitOfTheWorkService(t *testing.T) {
	d := newGoalDesk(t)
	spent := d.ids[0]
	for range 3 {
		run := domain.RunID(uuid.New().String())
		_, err := d.store.UpdateTask(t.Context(), spent, func(current domain.Task) (domain.Task, []domain.Event, error) {
			return current.Start("dinesh", run, domain.NewPin([]domain.RootCommit{{Root: d.project.Home().ID(), Commit: d.rootB}}), time.Now())
		})
		require.NoError(t, err)
		_, err = d.store.UpdateTask(t.Context(), spent, func(current domain.Task) (domain.Task, []domain.Event, error) {
			return current.Release(run, domain.ReleaseRunFailed, time.Now())
		})
		require.NoError(t, err)
	}

	waiting := d.b.Schedule.Waiting(t.Context())

	require.Equal(t, "needs you: it has used its 3 attempts", waiting[spent])
	require.NotContains(t, waiting, d.ids[1], "the other task is decided, so it is not waiting")
}

func TestWiring_AConflictIsKnownAtHandInAndTheResolvedWorkMergesWithNoSecondAttempt(t *testing.T) {
	d := newGoalDesk(t)
	first, second := d.ids[0], d.ids[1]
	d.submit(first, "two")
	d.submit(second, "three")
	d.b.Verify.Queue(first)
	d.settle()
	require.Equal(t, domain.TaskStateDone, d.task(first).State())
	tip, err := d.b.Git.Tip(t.Context(), d.root, d.goal.Branch())
	require.NoError(t, err)
	late := d.task(second)

	met, err := d.b.Integrate.Meet(t.Context(), late, late.Delivery().Roots())
	require.NoError(t, err)
	require.Contains(t, met.Report, "- shared.txt")
	require.Contains(t, met.Report, "git merge "+tip.Commit().String())

	tree := d.project.Home().Repository().TaskWorktree(second)
	merge := gittest.Command(t.Context(), "merge", tip.Commit().String())
	merge.Dir = tree
	require.Error(t, merge.Run(), "the merge conflicts, as the report said")
	require.NoError(t, os.WriteFile(filepath.Join(tree, "shared.txt"), []byte("two\nthree\n"), 0o644))
	shellIn(t, tree, "git", "add", "-A")
	shellIn(t, tree, "git", "commit", "--quiet", "-m", "both")
	head, err := d.b.Git.Head(t.Context(), tree, second.Branch())
	require.NoError(t, err)

	met, err = d.b.Integrate.Meet(t.Context(), late, []domain.RootSubject{{Root: d.project.Home().ID(), Subject: head}})
	require.NoError(t, err)
	require.Empty(t, met.Report)
	require.Equal(t, tip.Commit(), met.Pin.Base(""))

	met, err = d.b.Integrate.Meet(t.Context(), late, []domain.RootSubject{{Root: d.project.Home().ID(), Subject: tip}})
	require.Error(t, err, "a commit that is not the branch's head is refused")
	require.Empty(t, met.Delivered)
}
