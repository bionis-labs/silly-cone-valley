package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/githost"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/drivers/system"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/verify"
)

type approvingReviewer struct{}

func (approvingReviewer) Review(_ context.Context, req review.Request) (domain.Review, error) {
	var categories []domain.CategoryInput
	for _, name := range req.Gate.Categories() {
		categories = append(categories, domain.CategoryInput{Category: name, Result: "pass", Evidence: []domain.CitationInput{{Path: "config.txt", Line: 1, Quote: "limit"}}})
	}
	return domain.ParseVerdict(domain.VerdictInput{Verdict: "approved", Reasoning: "fine", Categories: categories}, req.Gate.Categories())
}

type goalWorld struct {
	t         *testing.T
	git       *gitrepo.Git
	store     *memory.Store
	verify    *verify.Service
	integrate *integrate.Service
	source    string
	origin    string
	project   domain.Project
	goal      domain.Goal
	profile   domain.GateProfile
	rootBase  domain.GitHash
	integRoot string
}

func newGoalWorld(t *testing.T) *goalWorld {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	bin := filepath.Join(base, "bin")
	writeFile(t, bin, "gh", "#!/bin/sh\nexit 1\n")
	require.NoError(t, os.Chmod(filepath.Join(bin, "gh"), 0o755))
	source, origin := filepath.Join(base, "source"), filepath.Join(base, "origin.git")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, base, "git", "init", "--quiet", "--bare", origin)
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	shell(t, source, "git", "remote", "add", "origin", origin)
	writeFile(t, source, "config.txt", "limit=10\n")
	writeFile(t, source, "README.md", "demo\n")
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	git, err := gitrepo.New(filepath.Join(base, "git-scratch"), append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH")))
	require.NoError(t, err)
	host, err := githost.New(filepath.Join(base, "git-scratch"), append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH")))
	require.NoError(t, err)
	store := memory.NewStore()
	gates := gate.New(git, system.New())

	repository, err := domain.ParseRepository(source)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	name, _ := domain.ParseName("Demo")
	projectID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	project, events := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), time.Now())
	require.NoError(t, store.SaveProject(t.Context(), project, events...))
	rootBase, err := git.BaseCommit(t.Context(), repository, branch)
	require.NoError(t, err)
	profile := domain.ProfileFor(domain.KindCode, project.Roots(), domain.ReviewChoice{})

	w := &goalWorld{
		t: t, git: git, store: store, source: source, origin: origin, project: project, profile: profile, rootBase: rootBase,
		verify:    verify.New(store, verify.NewChecker(gates), system.New()).WithReviewer(approvingReviewer{}),
		integrate: integrate.New(store, git, system.New()).WithLander(host),
	}
	t.Cleanup(w.verify.Drain)
	t.Cleanup(w.integrate.Drain)
	w.goal = w.runningGoal(t, "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", w.taskID(1), w.taskID(2))
	w.integRoot, err = git.OpenGoalBranch(t.Context(), w.goal.Branch(), repository, rootBase)
	require.NoError(t, err)
	return w
}

func (w *goalWorld) taskID(n int) domain.TaskID {
	id, err := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a0" + string(rune('0'+n)))
	require.NoError(w.t, err)
	return id
}

func (w *goalWorld) runningGoal(t *testing.T, uid string, ids ...domain.TaskID) domain.Goal {
	t.Helper()
	brief, err := domain.ParseBrief("Raise the limit everywhere")
	require.NoError(t, err)
	id, err := domain.ParseGoalID(uid)
	require.NoError(t, err)
	submitted, events := domain.SubmitGoal(id, w.project.ID(), brief, []domain.RootCommit{{Root: w.project.Home().ID(), Commit: w.rootBase}}, time.Now())
	require.NoError(t, w.store.SaveGoal(t.Context(), submitted, events...))
	var items []domain.PlanItemInput
	for i := range ids {
		items = append(items, domain.PlanItemInput{
			Key: "t" + string(rune('1'+i)), Role: "builder", Size: "S",
			Contract: domain.ContractInput{Title: "Raise the limit " + string(rune('1'+i)), Objective: "edit config.txt", Criteria: []string{"config.txt is edited"}},
			Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
		})
	}
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "two edits", Items: items})
	require.NoError(t, err)
	_, err = w.store.UpdateGoal(t.Context(), id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		proposed, e1, err := g.Propose(plan, time.Now())
		if err != nil {
			return g, nil, err
		}
		approved, e2, err := proposed.Approve(ids, time.Now())
		return approved, append(e1, e2...), err
	})
	require.NoError(t, err)
	for i, taskID := range ids {
		contract, err := domain.ParseContract(items[i].Contract)
		require.NoError(t, err)
		created, _, err := domain.CreateGoalTask(taskID, w.project.ID(), id, nil, "", domain.KindCode, domain.SizeS, 0, contract, time.Now())
		require.NoError(t, err)
		require.NoError(t, w.store.SaveTask(t.Context(), created))
	}
	got, err := w.store.GetGoal(t.Context(), id)
	require.NoError(t, err)
	return got
}

func (w *goalWorld) cloneOf(id domain.TaskID, fresh bool) worktree {
	w.t.Helper()
	current, err := w.store.GetTask(w.t.Context(), id)
	require.NoError(w.t, err)
	clone := worktree{Root: w.project.Home().Repository().TaskWorktree(id), Base: current.Pin().Base("")}
	if fresh {
		tip, err := w.git.Tip(w.t.Context(), w.integRoot, w.goal.Branch())
		require.NoError(w.t, err)
		clone.Base = tip.Commit()
	}
	require.NoError(w.t, w.git.OpenWorktree(w.t.Context(), gitrepo.WorktreeRequest{Repository: w.project.Home().Repository(), Path: clone.Root, Branch: id.Branch(), Base: clone.Base}))
	return clone
}

func (w *goalWorld) start(id domain.TaskID, clone worktree) {
	w.t.Helper()
	_, err := w.store.UpdateTask(w.t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Start("erlich", domain.RunID(uuid.New().String()), domain.NewPin([]domain.RootCommit{{Root: w.project.Home().ID(), Commit: clone.Base}}), time.Now())
	})
	require.NoError(w.t, err)
}

func (w *goalWorld) submitAndVerify(id domain.TaskID, clone worktree) domain.Task {
	w.t.Helper()
	head, err := w.git.Head(w.t.Context(), clone.Root, id.Branch())
	require.NoError(w.t, err)
	current, err := w.store.GetTask(w.t.Context(), id)
	require.NoError(w.t, err)
	_, err = w.store.UpdateTask(w.t.Context(), id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Submit(current.Run(), head, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "config.txt"}}, time.Now())
	})
	require.NoError(w.t, err)
	verified, err := w.verify.Verify(w.t.Context(), id)
	require.NoError(w.t, err)
	require.Equal(w.t, domain.TaskStateVerified, verified.State())
	return verified
}

func (w *goalWorld) edit(clone worktree, line string) {
	w.t.Helper()
	writeFile(w.t, clone.Root, "config.txt", line+"\n")
	shell(w.t, clone.Root, "git", "add", "-A")
	shell(w.t, clone.Root, "git", "commit", "--quiet", "-m", "set "+line)
}

func TestGoalWalk_TwoTasksEditTheSameLineTheSecondIsSentBackFixesItAndTheGoalShipsToTheRemote(t *testing.T) {
	t.Parallel()
	w := newGoalWorld(t)
	first, second := w.taskID(1), w.taskID(2)
	ownerTree, ownerHead, ownerIndex := ownerState(t, w.source)
	cloneA, cloneB := w.cloneOf(first, true), w.cloneOf(second, true)
	w.start(first, cloneA)
	w.start(second, cloneB)
	w.edit(cloneA, "limit=20")
	w.edit(cloneB, "limit=30")
	w.submitAndVerify(first, cloneA)
	w.submitAndVerify(second, cloneB)

	merged, err := w.integrate.Integrate(t.Context(), first)
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, merged.State())
	tipAfterFirst, err := w.git.Tip(t.Context(), w.integRoot, w.goal.Branch())
	require.NoError(t, err)
	require.Equal(t, "limit=20", strings.TrimSpace(shell(t, w.integRoot, "git", "show", tipAfterFirst.Commit().String()+":config.txt")), "the goal branch advanced at once")

	taskBBefore := snapshotOf(t, cloneB.Root)
	sentBack, err := w.integrate.Integrate(t.Context(), second)
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, sentBack.State())
	require.Contains(t, sentBack.MergeReport(), "config.txt")
	require.Contains(t, sentBack.MergeReport(), "git merge "+tipAfterFirst.Commit().String())
	require.NotContains(t, sentBack.MergeReport(), "refs/goal/tip")
	require.Equal(t, tipAfterFirst.Commit(), sentBack.Pin().Base(""))
	tipAfterConflict, err := w.git.Tip(t.Context(), w.integRoot, w.goal.Branch())
	require.NoError(t, err)
	require.Equal(t, tipAfterFirst, tipAfterConflict, "a conflict leaves the goal branch where it was")
	require.Equal(t, taskBBefore, snapshotOf(t, cloneB.Root), "the engine wrote nothing into the task's worktree during the send-back")
	require.Equal(t, domain.GoalStateRunning, w.goalNow(t).State())

	conflict := gitFails(t, cloneB.Root, "merge", "--no-edit", tipAfterFirst.Commit().String())
	require.True(t, conflict, "the builder meets the conflict the engine reported")
	writeFile(t, cloneB.Root, "config.txt", "limit=30\n")
	shell(t, cloneB.Root, "git", "add", "-A")
	shell(t, cloneB.Root, "git", "commit", "--quiet", "-m", "resolve against the goal tip")
	w.start(second, w.cloneOf(second, false))
	w.submitAndVerify(second, cloneB)

	done, err := w.integrate.Integrate(t.Context(), second)
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, done.State())
	require.Equal(t, domain.GoalStateReadyToShip, w.goalNow(t).State())
	tree, head, index := ownerState(t, w.source)
	require.Equal(t, ownerTree, tree, "the owner's working tree is untouched")
	require.Equal(t, ownerHead, head, "the owner's branch and HEAD are untouched")
	require.Equal(t, ownerIndex, index, "the owner's index is untouched")
	require.Empty(t, shell(t, w.origin, "git", "for-each-ref"), "nothing was pushed before the owner asked")

	shipped, err := w.integrate.Ship(t.Context(), w.goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, shipped.Goal.State())
	tip, err := w.git.Tip(t.Context(), w.integRoot, w.goal.Branch())
	require.NoError(t, err)
	require.Equal(t, tip.Commit().String(), shell(t, w.origin, "git", "rev-parse", "refs/heads/"+w.goal.Branch().String()))
	require.Equal(t, "limit=30", strings.TrimSpace(shell(t, w.origin, "git", "show", w.goal.Branch().String()+":config.txt")))
	tree, head, index = ownerState(t, w.source)
	require.Equal(t, ownerTree, tree)
	require.Equal(t, ownerHead, head)
	require.Equal(t, ownerIndex, index, "the push sent a recorded commit and touched nothing of the owner's checkout")
	require.Contains(t, shipped.Note, "pull request")
}

func ownerState(t *testing.T, repo string) (tree map[string]string, head string, index []byte) {
	t.Helper()
	tree = snapshotOf(t, repo)
	for path := range tree {
		if path == ".git" || strings.HasPrefix(path, ".git/") || path == ".scv" || strings.HasPrefix(path, ".scv/") {
			delete(tree, path)
		}
	}
	index, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	require.NoError(t, err)
	return tree, shell(t, repo, "git", "symbolic-ref", "HEAD") + " " + shell(t, repo, "git", "rev-parse", "HEAD"), index
}

func (w *goalWorld) goalNow(t *testing.T) domain.Goal {
	t.Helper()
	got, err := w.store.GetGoal(t.Context(), w.goal.ID())
	require.NoError(t, err)
	return got
}

func mustRepo(t *testing.T, path string) domain.Repository {
	t.Helper()
	repository, err := domain.ParseRepository(path)
	require.NoError(t, err)
	return repository
}

func snapshotOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	seen := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			seen[rel] = "dir"
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			seen[rel] = "link " + target
			return err
		}
		body, err := os.ReadFile(path)
		seen[rel] = string(body)
		return err
	}))
	return seen
}

func gitFails(t *testing.T, dir string, args ...string) bool {
	t.Helper()
	cmd := gittest.Command(t.Context(), args...)
	cmd.Dir = dir
	_, err := cmd.CombinedOutput()
	return err != nil
}
