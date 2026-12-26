package e2e_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func secondRepository(t *testing.T, w *taskWorld, name string) (repo, origin string) {
	t.Helper()
	return repositoryIn(t, w, filepath.Dir(w.source), name)
}

func repositoryIn(t *testing.T, w *taskWorld, parent, name string) (repo, origin string) {
	t.Helper()
	base := filepath.Dir(w.source)
	repo, origin = filepath.Join(parent, name), filepath.Join(base, name+".git")
	shell(t, base, "git", "init", "--quiet", "--bare", origin)
	shell(t, base, "git", "init", "--quiet", "--initial-branch=main", repo)
	shell(t, repo, "git", "config", "user.name", "Owner")
	shell(t, repo, "git", "config", "user.email", "owner@example.com")
	shell(t, repo, "git", "remote", "add", "origin", origin)
	writeFile(t, repo, "README.md", name+"\n")
	shell(t, repo, "git", "add", ".")
	shell(t, repo, "git", "commit", "--quiet", "-m", "base")
	return repo, origin
}

func deliveredOn(submitted domain.TaskSubmitted, root domain.RootID) string {
	for _, d := range submitted.Delivery {
		if d.Root == root {
			return d.Subject.Commit().String()
		}
	}
	return ""
}

func isAncestor(t *testing.T, repo, commit, of string) bool {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "merge-base", "--is-ancestor", commit, of)
	cmd.Dir = repo
	return cmd.Run() == nil
}

func TestRootsGoalWalk_AGoalOverTwoRepositoriesMergesEveryRootOfATaskOrNoneAndPushesEachRoot(t *testing.T) {
	t.Parallel()
	walkAGoalOverTwoRepositories(t, false, func(w *taskWorld) (string, string) { return secondRepository(t, w, "web") })
}

func TestRootsGoalWalk_ARepositoryAddedToAnOpenGoalAndRemovedWhileATaskWorksInItStillShips(t *testing.T) {
	t.Parallel()
	walkAGoalOverTwoRepositories(t, true, func(w *taskWorld) (string, string) { return secondRepository(t, w, "web") })
}

func TestRootsGoalWalk_ARepositoryIgnoredInsideTheHomeRepositoryIsARootLikeAnyOther(t *testing.T) {
	t.Parallel()
	walkAGoalOverTwoRepositories(t, false, func(w *taskWorld) (string, string) {
		writeFile(t, w.source, ".gitignore", "/web/\n")
		shell(t, w.source, "git", "add", ".gitignore")
		shell(t, w.source, "git", "commit", "--quiet", "-m", "ignore the web repository")
		return repositoryIn(t, w, w.source, "web")
	})
}

func walkAGoalOverTwoRepositories(t *testing.T, whileOpen bool, second func(w *taskWorld) (repo, origin string)) {
	t.Helper()
	barrier := t.TempDir()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=roots", "SCV_FAKE_BARRIER="+barrier+",2")
	web, webOrigin := second(w)
	addWeb := func() {
		_, err := w.b.Task.AddRoot(t.Context(), task.AddRootInput{ProjectID: w.project, Repository: web, Branch: "main"})
		require.NoError(t, err)
	}
	if !whileOpen {
		addWeb()
	}
	a := serveAPI(t, w)
	sourceBase := shell(t, w.source, "git", "rev-parse", "main")

	submitted := a.submitBrief(w, "Add the api and its page")
	a.awaitGoal(submitted.ID, "proposed")
	if whileOpen {
		addWeb()
	}
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	goalBranch := submitted.Branch

	eventually.Until(t, func() bool {
		_, err := os.Stat(filepath.Join(barrier, "resolve"))
		return err == nil
	}, 4*time.Minute, 100*time.Millisecond, "the task over both roots is sent back by a conflict in one of them")
	ids := map[string]string{}
	for _, tk := range a.goalPage(submitted.ID).Goal.Tasks {
		ids[tk.Key] = tk.TaskID
	}
	tl := w.timelineOf(t, submitted.ID, ids)

	t.Run("a conflict in one root moves neither goal branch", func(t *testing.T) {
		failures := tl.mergeFailures()
		require.Len(t, failures, 1)
		failed := failures[0].ev.(domain.TaskMergeFailed)
		require.Equal(t, "both", tl.keys[failed.TaskID])
		require.Equal(t, domain.RootID("web"), failed.Root)
		require.Equal(t, []string{"shared.txt"}, failed.Conflicts)
		require.Contains(t, failed.Report, "of the root web")
		require.Zero(t, tl.mergedSeq("both"))
		first := tl.submissions("both")[0].ev.(domain.TaskSubmitted)
		sourceCommit := deliveredOn(first, "source")
		require.NotEmpty(t, sourceCommit, "the task changed the root source")
		require.NotEmpty(t, deliveredOn(first, "web"))
		require.Equal(t, sourceBase, shell(t, w.source, "git", "rev-parse", goalBranch), "the root that merged cleanly kept its goal branch at its old commit")
		require.False(t, isAncestor(t, w.source, sourceCommit, goalBranch))
		require.Equal(t, "web/shared.txt from "+ids["page"], shell(t, web, "git", "show", goalBranch+":shared.txt"), "the conflicting root's goal branch holds only the task merged first")
	})

	t.Run("a task that changes only the second root delivers that root alone", func(t *testing.T) {
		page := tl.submissions("page")[0].ev.(domain.TaskSubmitted)
		require.Empty(t, deliveredOn(page, "source"), "the root it did not change is named with no commit")
		require.NotEmpty(t, deliveredOn(page, "web"))
		started := tl.started("page")[0]
		require.Equal(t, []domain.RootID{"source", "web"}, []domain.RootID{started.Bases[0].Root, started.Bases[1].Root}, "the task started on every root of its project")
	})

	if whileOpen {
		removed, err := w.b.Task.RemoveRoot(t.Context(), task.RootInput{ProjectID: w.project, Root: "web"})
		require.NoError(t, err)
		require.Equal(t, []string{"source"}, rootsOfView(removed))
	}
	writeFile(t, barrier, "go", "")
	ready := a.awaitGoal(submitted.ID, "ready_to_ship")
	require.Equal(t, 2, ready.Goal.Merged)
	require.Equal(t, "both sides kept", shell(t, web, "git", "show", goalBranch+":shared.txt"))
	require.Equal(t, "source/both.txt from "+ids["both"], shell(t, w.source, "git", "show", goalBranch+":both.txt"), "the clean root merged once the other root did")
	receipts, err := w.store.Receipts(t.Context(), domain.TaskID(ids["both"]))
	require.NoError(t, err)
	guarded := 0
	for _, r := range receipts {
		for _, e := range r.Evidence() {
			if e.Kind == domain.EvidenceDiff {
				guarded++
				require.Empty(t, e.Notes, "every change of the root %s is inside the task's scope for that root", r.Root())
			}
		}
	}
	require.NotZero(t, guarded)

	a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	a.awaitGoal(submitted.ID, "shipped")
	for repo, origin := range map[string]string{w.source: w.origin, web: webOrigin} {
		require.Equal(t, shell(t, repo, "git", "rev-parse", goalBranch), shell(t, origin, "git", "rev-parse", "refs/heads/"+goalBranch), "each root's goal branch is on its own remote")
	}
	var shipped struct {
		Goal struct {
			Landings []struct {
				Root   string `json:"root"`
				Branch string `json:"branch"`
			} `json:"landings"`
		} `json:"goal"`
	}
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &shipped)
	require.Len(t, shipped.Goal.Landings, 2)
	require.Equal(t, "source", shipped.Goal.Landings[0].Root)
	require.Equal(t, "web", shipped.Goal.Landings[1].Root)
	require.Equal(t, goalBranch, shipped.Goal.Landings[1].Branch)
	for _, repo := range []string{w.source, web} {
		require.Empty(t, shell(t, repo, "git", "status", "--porcelain"), "the owner's own checkout of %s is as it was", repo)
	}
}
