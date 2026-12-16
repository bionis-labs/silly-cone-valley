package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func (a *api) submitBrief(w *taskWorld, brief string) apiGoal {
	a.t.Helper()
	var out struct {
		Result apiGoal `json:"result"`
	}
	require.NoError(a.t, json.Unmarshal(a.ok("goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":%q}`, w.project, brief)), &out))
	return out.Result
}

func (a *api) runGoal(w *taskWorld, brief string) (apiGoalPage, map[string]string) {
	a.t.Helper()
	submitted := a.submitBrief(w, brief)
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	ready := a.awaitGoal(submitted.ID, "ready_to_ship")
	ids := map[string]string{}
	for _, tk := range ready.Goal.Tasks {
		ids[tk.Key] = tk.TaskID
	}
	return ready, ids
}

func engineWorktrees(t *testing.T, repo string) []string {
	t.Helper()
	var found []string
	for line := range strings.SplitSeq(shell(t, repo, "git", "worktree", "list", "--porcelain"), "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok && strings.Contains(path, string(filepath.Separator)+domain.WorkFolder+string(filepath.Separator)) {
			found = append(found, path)
		}
	}
	return found
}

func (w *taskWorld) runsInFolders(t *testing.T, prefix string) []domain.Run {
	t.Helper()
	snap, err := w.store.Runs(t.Context())
	require.NoError(t, err)
	var found []domain.Run
	for _, r := range snap.Runs {
		if strings.HasPrefix(r.Workspace().String(), prefix) {
			found = append(found, r)
		}
	}
	return found
}

func noCloneFolders(t *testing.T, root string) {
	t.Helper()
	for _, old := range []string{filepath.Join(root, "ws", "tasks"), filepath.Join(root, "ws", "goals"), filepath.Join(root, "ws", "reviews"), filepath.Join(root, "checkouts"), filepath.Join(root, "sandbox"), filepath.Join(root, "snapshots.git")} {
		require.NoDirExists(t, old, "the clone and sandbox model left nothing behind")
	}
}

func TestNoChecksWalk_ARepositoryWithNoProjectFileAndNoChecksIsPlannedBuiltReviewedMergedAndShippedAndLeavesTheOwnersCheckoutAlone(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=autoapprove")
	a := serveAPI(t, w)
	require.NoFileExists(t, filepath.Join(w.source, "project.json"), "the repository has no project file and the project was added with no checks")
	ownerTree, ownerHead, ownerIndex := ownerState(t, w.source)
	repository, err := domain.ParseRepository(w.source)
	require.NoError(t, err)

	ready, ids := a.runGoal(w, "[one] Build the solo module")
	goalID := domain.GoalID(ready.Goal.ID)
	solo := domain.TaskID(ids["solo"])
	tl := w.timelineOf(t, ready.Goal.ID, ids)

	builder := tl.started("solo")[0]
	run, err := w.b.Run.Detail(t.Context(), builder.RunID.String(), 0, 1)
	require.NoError(t, err)
	require.Equal(t, repository.TaskWorktree(solo), run.Run.Workspace, "the builder ran in the task's worktree of the owner's repository")
	require.False(t, run.Run.Confined, "as the owner's regular Claude session")
	shared, err := os.ReadFile(filepath.Join(repository.Shared(), "built-solo.txt"))
	require.NoError(t, err, "the run was given $SCV_SHARED and wrote into it")
	require.Equal(t, repository.TaskWorktree(solo)+"\n", string(shared))
	require.Contains(t, shell(t, w.source, "git", "log", "--format=%ae", builder.Bases[0].Commit.String()+"..scv/goal-"+goalID.String()), builder.PersonaID.String()+"@scv.local", "the commit is the persona's, through the run's environment")

	receipts, err := w.store.Receipts(t.Context(), solo)
	require.NoError(t, err)
	verdicts := map[string]string{}
	for _, r := range receipts {
		verdicts[r.Gate().String()] = string(r.Verdict())
	}
	require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass", "review": "pass"}, verdicts, "a code task is judged by the guard, the checklist and the review")
	reviewRuns := w.runsInFolders(t, repository.Look("review-"+solo.String()))
	require.NotEmpty(t, reviewRuns, "the reviewer ran in a detached worktree at the submitted commit")
	for _, r := range reviewRuns {
		require.False(t, r.Confined())
	}

	goalBranch := "scv/goal-" + goalID.String()
	require.Equal(t, "ok", shell(t, w.source, "git", "show", goalBranch+":solo.txt"), "the goal branch in the owner's repository holds the merge")
	require.Contains(t, shell(t, w.source, "git", "log", "--format=%s", goalBranch), "Merge task")
	tree, head, index := ownerState(t, w.source)
	require.Equal(t, ownerTree, tree, "the owner's working tree is what it was")
	require.Equal(t, ownerHead, head, "the owner's branch and HEAD are what they were")
	require.Equal(t, ownerIndex, index, "the owner's index is byte for byte what it was")
	require.Contains(t, shell(t, w.source, "git", "rev-parse", "--git-common-dir"), ".git")
	exclude, err := os.ReadFile(filepath.Join(w.source, ".git", "info", "exclude"))
	require.NoError(t, err)
	require.Contains(t, strings.Split(string(exclude), "\n"), "/.scv/")
	require.Empty(t, shell(t, w.source, "git", "status", "--porcelain", "--untracked-files=all"), "git does not see the work folder")
	noCloneFolders(t, w.cfg.Root)
	require.NotContains(t, engineWorktrees(t, w.source), repository.TaskWorktree(solo), "the merged task's worktree is gone")
	require.Empty(t, shell(t, w.source, "git", "branch", "--list", "scv/"+solo.String()), "and so is its branch")

	a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, goalID))
	shipped := a.awaitGoal(goalID.String(), "shipped")

	require.Len(t, shipped.Goal.Landings, 1, "one push and one pull request for the one root")
	require.Equal(t, shell(t, w.source, "git", "rev-parse", goalBranch), shell(t, w.origin, "git", "rev-parse", "refs/heads/"+goalBranch), "the recorded goal commit is on the remote")
	require.Empty(t, engineWorktrees(t, w.source), "no worktree of the app is left after the push")
	require.Equal(t, []string{goalBranch}, strings.Fields(shell(t, w.source, "git", "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads/scv/")), "only the goal branch stays, it is the pull request")
	tree, head, index = ownerState(t, w.source)
	require.Equal(t, ownerTree, tree)
	require.Equal(t, ownerHead, head)
	require.Equal(t, ownerIndex, index)
}

func TestWorkspacesWalk_ThreeTasksOfOneGoalRunAtOnceEachInItsOwnWorktreeOfTheSameRepository(t *testing.T) {
	t.Parallel()
	barrier := t.TempDir()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=autoapprove", "SCV_FAKE_BARRIER="+barrier+",2")
	a := serveAPI(t, w)
	repository, err := domain.ParseRepository(w.source)
	require.NoError(t, err)

	ready, ids := a.runGoal(w, "Build three modules")
	tl := w.timelineOf(t, ready.Goal.ID, ids)

	var folders []string
	for _, key := range []string{"alpha", "beta", "gamma"} {
		first := tl.started(key)[0]
		run, err := w.b.Run.Detail(t.Context(), first.RunID.String(), 0, 1)
		require.NoError(t, err)
		require.Equal(t, repository.TaskWorktree(domain.TaskID(ids[key])), run.Run.Workspace)
		folders = append(folders, run.Run.Workspace)
	}
	require.Len(t, slices.Compact(slices.Sorted(slices.Values(folders))), 3, "three worktrees")
	var begins, ends []time.Time
	for _, key := range []string{"alpha", "beta", "gamma"} {
		from, to := tl.runSpan(t, tl.started(key)[0].RunID)
		begins, ends = append(begins, from), append(ends, to)
	}
	overlap := false
	for i := range begins {
		for j := range begins {
			overlap = overlap || i != j && begins[i].Before(ends[j]) && begins[j].Before(ends[i])
		}
	}
	require.True(t, overlap, "the barrier held two runs alive at once")
	for _, key := range []string{"alpha", "beta", "gamma"} {
		require.Contains(t, shell(t, w.source, "git", "ls-tree", "--name-only", "scv/goal-"+ready.Goal.ID), key+".txt")
	}
	noCloneFolders(t, w.cfg.Root)
}

func TestWorkspacesWalk_ATaskThatChangesTheLockfileIsMergedFirstAndTheTaskThatDependsOnItStartsFromIt(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=autoapprove")
	a := serveAPI(t, w)

	ready, ids := a.runGoal(w, "[deps] Pin the dependencies and use them")
	tl := w.timelineOf(t, ready.Goal.ID, ids)

	require.Greater(t, tl.startedSeq("user", 1), tl.mergedSeq("lock"), "the dependent task waits for the lockfile change")
	base := tl.started("user")[0].Bases[0].Commit.String()
	require.Contains(t, shell(t, w.source, "git", "ls-tree", "--name-only", base), "deps.lock", "and its worktree starts from a goal tip that holds it")
	goalBranch := "scv/goal-" + ready.Goal.ID
	files := shell(t, w.source, "git", "ls-tree", "--name-only", goalBranch)
	require.Contains(t, files, "deps.lock")
	require.Contains(t, files, "user.txt")
}

func TestWorkspacesWalk_AnEngineThatRestartsMidTaskFinishesTheGoalInTheSameWorktreeAndLeavesNoStrayWorktreeOrBranch(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=autoapprove", "SCV_FAKE_PACE=3s")
	a := serveAPI(t, w)
	repository, err := domain.ParseRepository(w.source)
	require.NoError(t, err)
	submitted := a.submitBrief(w, "[one] Build the solo module")
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	var solo domain.TaskID
	eventually.Until(t, func() bool {
		page := a.goalPage(submitted.ID)
		for _, tk := range page.Goal.Tasks {
			solo = domain.TaskID(tk.TaskID)
		}
		_, err := os.Stat(repository.TaskWorktree(solo))
		return solo != "" && err == nil
	}, time.Minute, 50*time.Millisecond, "the task's worktree is made")

	w.restart(t)
	a = serveAPIAs(t, w, "after-restart")
	a.awaitGoal(submitted.ID, "ready_to_ship")
	a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	a.awaitGoal(submitted.ID, "shipped")

	require.Contains(t, shell(t, w.source, "git", "ls-tree", "--name-only", "scv/goal-"+submitted.ID), "solo.txt")
	require.Empty(t, engineWorktrees(t, w.source), "no worktree is left")
	require.Empty(t, shell(t, w.source, "git", "branch", "--list", "scv/"+solo.String()), "and no task branch")
	noCloneFolders(t, w.cfg.Root)
}

func TestWorkspacesWalk_ABuildersConversationIsTheSameRegularSessionInItsChatAndInItsTaskWorktree(t *testing.T) {
	t.Parallel()
	argsFile := filepath.Join(t.TempDir(), "args.jsonl")
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=floordemo", "SCV_FAKE_ARGS_FILE="+argsFile)
	repository, err := domain.ParseRepository(w.source)
	require.NoError(t, err)

	chat, err := w.b.Thread.Send(t.Context(), "dinesh", "hello Dinesh, remember plum")
	require.NoError(t, err)
	w.awaitTurns(t, chat.RunID, 1)
	session := w.threadOf(t, "dinesh").Conversation
	require.NotEmpty(t, session)
	require.NoError(t, w.b.Run.Stop(t.Context(), chat.RunID))

	started, err := w.b.Work.Start(t.Context(), work.StartInput{TaskID: w.task.ID, PersonaID: "dinesh"})
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		view, err := w.b.Task.Get(t.Context(), w.task.ID)
		return err == nil && view.State == "verified"
	}, time.Minute, 50*time.Millisecond, "the builder hands in and the checks pass")
	taskRun, err := w.b.Run.Detail(t.Context(), started.Run, 0, 1)
	require.NoError(t, err)

	again, err := w.b.Thread.Send(t.Context(), "dinesh", "what was the word?")
	require.NoError(t, err)
	w.awaitTurns(t, again.RunID, 1)

	require.Equal(t, repository.TaskWorktree(domain.TaskID(w.task.ID)), taskRun.Run.Workspace)
	require.False(t, taskRun.Run.Confined)
	require.Equal(t, session, taskRun.Run.Session, "the task run is the builder's own conversation")
	require.Equal(t, session, w.threadOf(t, "dinesh").Conversation, "and the chat after the task goes on with it")
	launches := launchedArgs(t, argsFile)
	require.GreaterOrEqual(t, len(launches), 3)
	require.Contains(t, launches[0], "--session-id")
	resumed := 0
	for _, launch := range launches[1:] {
		for _, flag := range confinedFlags() {
			require.NotContains(t, launch, flag, "every one of them is the owner's regular session")
		}
		if !slices.Contains(launch, "--resume") {
			continue
		}
		resumed++
		require.Contains(t, launch, session)
	}
	require.GreaterOrEqual(t, resumed, 2, "the task run and the chat after it resume the conversation")
}
