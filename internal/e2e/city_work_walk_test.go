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

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type citySite struct {
	Path    string `json:"path"`
	Change  string `json:"change"`
	Phase   string `json:"phase"`
	Size    int    `json:"size"`
	Task    string `json:"task"`
	Goal    string `json:"goal"`
	Persona string `json:"persona"`
}

type cityRootWork struct {
	ID        string     `json:"id"`
	Commit    string     `json:"commit"`
	Truncated bool       `json:"truncated"`
	Sites     []citySite `json:"sites"`
}

type siteWorld struct {
	*taskWorld
	a     *api
	gates string
}

func newSiteWorld(t *testing.T) *siteWorld {
	t.Helper()
	gates := t.TempDir()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=site", "SCV_FAKE_BARRIER="+gates)
	for _, name := range []string{"keep.txt", "gone.txt"} {
		writeFile(t, w.source, name, "before\n")
	}
	shell(t, w.source, "git", "add", ".")
	shell(t, w.source, "git", "commit", "--quiet", "-m", "site")
	shell(t, w.source, "git", "push", "--quiet", "origin", "main")
	return &siteWorld{taskWorld: w, a: serveAPI(t, w), gates: gates}
}

func (w *siteWorld) reached(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		eventually.Until(t, func() bool {
			_, err := os.Stat(filepath.Join(w.gates, "at-"+name))
			return err == nil
		}, 2*time.Minute, 50*time.Millisecond, "the stand-in reaches %s", name)
	}
}

func (w *siteWorld) let(t *testing.T, name string) {
	t.Helper()
	writeFile(t, w.gates, "go-"+name, "")
}

func (w *siteWorld) cityWork(project string) []cityRootWork {
	w.a.t.Helper()
	var answer struct {
		Project string         `json:"project"`
		Roots   []cityRootWork `json:"roots"`
	}
	w.a.get("/api/v1/snapshot/city-work?project="+project, &answer)
	require.Equal(w.a.t, project, answer.Project)
	return answer.Roots
}

func (w *siteWorld) reviewers() map[string]string {
	w.a.t.Helper()
	var desk struct {
		Runs []struct {
			Persona string `json:"persona_id"`
			Reviews string `json:"reviews"`
		} `json:"runs"`
	}
	w.a.get("/api/v1/snapshot/desk", &desk)
	got := map[string]string{}
	for _, r := range desk.Runs {
		if r.Reviews != "" {
			got[r.Reviews] = r.Persona
		}
	}
	return got
}

func what(sites []citySite) []string {
	got := []string{}
	for _, s := range sites {
		got = append(got, fmt.Sprintf("%s %s %s %d", s.Path, s.Change, s.Phase, s.Size))
	}
	return got
}

func siteLines(phase, suffix string) []string {
	return []string{
		fmt.Sprintf("gone%s.txt deleted %s 0", suffix, phase),
		fmt.Sprintf("keep%s.txt changed %s 20", suffix, phase),
		fmt.Sprintf("new%s.txt added %s 16", suffix, phase),
	}
}

func (w *siteWorld) submitGoal(t *testing.T, project, brief string) string {
	t.Helper()
	var submitted struct {
		Result apiGoal `json:"result"`
	}
	require.NoError(t, json.Unmarshal(w.a.ok("goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":%q}`, project, brief)), &submitted))
	w.a.awaitGoal(submitted.Result.ID, "proposed")
	w.a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.Result.ID))
	return submitted.Result.ID
}

func (w *siteWorld) builtAndChecked(t *testing.T, goal string) {
	t.Helper()
	w.reached(t, "build")
	building := w.cityWork(w.project)[0]
	require.Equal(t, siteLines("building", ""), what(building.Sites))
	for _, s := range building.Sites {
		require.Equal(t, goal, s.Goal)
		require.NotEmpty(t, s.Task)
		require.NotEmpty(t, s.Persona)
	}
	require.Empty(t, w.reviewers())
	w.let(t, "build")
	w.reached(t, "review")
	require.Equal(t, map[string]string{building.Sites[0].Task: "gilfoyle"}, w.reviewers())
	require.Equal(t, siteLines("checking", ""), what(w.cityWork(w.project)[0].Sites))
	w.let(t, "review")
	w.a.awaitGoal(goal, "ready_to_ship")
	require.Equal(t, siteLines("done", ""), what(w.cityWork(w.project)[0].Sites))
}

func (w *siteWorld) merger(t *testing.T) string {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "merger")
	shell(t, w.source, "git", "clone", "--quiet", "--branch", "main", w.origin, clone)
	shell(t, clone, "git", "config", "user.name", "Owner")
	shell(t, clone, "git", "config", "user.email", "owner@example.com")
	return clone
}

func (w *siteWorld) pulled(t *testing.T) {
	t.Helper()
	before := w.cityWork(w.project)[0]
	require.Equal(t, shell(t, w.source, "git", "rev-parse", "HEAD"), before.Commit)
	require.NotEmpty(t, before.Sites, "a merge on the remote alone changes nothing in the checkout")

	shell(t, w.source, "git", "pull", "--quiet", "--ff-only", "origin", "main")

	after := w.cityWork(w.project)[0]
	require.Empty(t, after.Sites)
	require.Equal(t, shell(t, w.source, "git", "rev-parse", "HEAD"), after.Commit)
	require.NotEqual(t, before.Commit, after.Commit)
}

func TestCityWorkWalk_AGoalIsASiteUntilTheCheckoutPullsItsMerge(t *testing.T) {
	t.Parallel()
	w := newSiteWorld(t)
	goal := w.submitGoal(t, w.project, "Change the site")
	branch := w.a.goalPage(goal).Goal.Branch

	w.builtAndChecked(t, goal)
	w.a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, goal))
	w.a.awaitGoal(goal, "shipped")
	require.Equal(t, siteLines("done", ""), what(w.cityWork(w.project)[0].Sites), "a push is not in the checkout yet")

	clone := w.merger(t)
	shell(t, clone, "git", "merge", "--quiet", "--no-ff", "-m", "merge", "origin/"+branch)
	shell(t, clone, "git", "push", "--quiet", "origin", "main")
	w.pulled(t)
}

func TestCityWorkWalk_ASquashMergeWithTheBranchDeletedKeepsTheFlagUntilThePull(t *testing.T) {
	t.Parallel()
	w := newSiteWorld(t)
	goal := w.submitGoal(t, w.project, "Change the site")
	branch := w.a.goalPage(goal).Goal.Branch

	w.builtAndChecked(t, goal)
	w.a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, goal))
	w.a.awaitGoal(goal, "shipped")

	clone := w.merger(t)
	shell(t, clone, "git", "merge", "--quiet", "--squash", "origin/"+branch)
	shell(t, clone, "git", "commit", "--quiet", "-m", "squashed")
	shell(t, clone, "git", "push", "--quiet", "origin", "main", ":"+branch)
	for left := range strings.FieldsSeq(shell(t, w.source, "git", "for-each-ref", "--format=%(refname)", "refs/heads/scv/")) {
		shell(t, w.source, "git", "update-ref", "-d", left)
	}
	w.restart(t)
	w.a = serveAPIAs(t, w.taskWorld, "restarted")
	require.Equal(t, siteLines("done", ""), what(w.cityWork(w.project)[0].Sites), "a fresh engine reads the finished files from the commit, not the branch")
	w.pulled(t)
}

func TestCityWorkWalk_ATaskApprovedByItselfIsFlaggedUntilTheCheckoutHasIt(t *testing.T) {
	t.Parallel()
	w := newSiteWorld(t)
	w.a.ok("task.start", fmt.Sprintf(`{"task_id":%q,"persona_id":"erlich"}`, w.task.ID))

	w.reached(t, "build")
	building := w.cityWork(w.project)[0]
	require.Equal(t, siteLines("building", ""), what(building.Sites))
	require.Equal(t, []string{w.task.ID, "", "erlich"}, []string{building.Sites[0].Task, building.Sites[0].Goal, building.Sites[0].Persona})
	w.let(t, "build")
	w.let(t, "review")
	w.await(t, "verified")
	require.Equal(t, siteLines("done", ""), what(w.cityWork(w.project)[0].Sites))

	w.a.ok("task.approve", fmt.Sprintf(`{"task_id":%q,"stage":"pushed"}`, w.task.ID))
	w.await(t, "done")
	require.Equal(t, siteLines("done", ""), what(w.cityWork(w.project)[0].Sites))

	clone := w.merger(t)
	shell(t, clone, "git", "merge", "--quiet", "--no-ff", "-m", "merge", "origin/scv/"+w.task.ID)
	shell(t, clone, "git", "push", "--quiet", "origin", "main")
	w.pulled(t)
}

func TestCityWorkWalk_ACancelledGoalTakesItsSitesAndFlagsWithIt(t *testing.T) {
	t.Parallel()
	w := newSiteWorld(t)
	for _, name := range []string{"keep-a.txt", "gone-a.txt", "keep-b.txt", "gone-b.txt"} {
		writeFile(t, w.source, name, "before\n")
	}
	shell(t, w.source, "git", "add", ".")
	shell(t, w.source, "git", "commit", "--quiet", "-m", "two sites")
	goal := w.submitGoal(t, w.project, "Change the repository in two sites")

	w.reached(t, "build-a", "build-b")
	w.let(t, "build-a")
	w.let(t, "review")
	oneDone := []string{
		"gone-a.txt deleted done 0", "gone-b.txt deleted building 0",
		"keep-a.txt changed done 20", "keep-b.txt changed building 20",
		"new-a.txt added done 16", "new-b.txt added building 16",
	}
	var sites []citySite
	eventually.Until(t, func() bool {
		sites = w.cityWork(w.project)[0].Sites
		return slices.Equal(oneDone, what(sites))
	}, 2*time.Minute, 100*time.Millisecond, "one task is done while the other builds")

	w.a.ok("goal.cancel", fmt.Sprintf(`{"goal_id":%q}`, goal))
	w.a.awaitGoal(goal, "cancelled")

	require.Empty(t, w.cityWork(w.project)[0].Sites)
}

func (w *siteWorld) folderProject(t *testing.T, files ...string) (string, string) {
	t.Helper()
	folder := ownerFolder(t, w.taskWorld, "notes")
	for _, name := range files {
		writeFile(t, folder, name, "before\n")
	}
	project, err := w.b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Notes", Kind: "folder", Repository: folder})
	require.NoError(t, err)
	return project.ID, folder
}

func TestCityWorkWalk_AFolderIsBuiltInPlaceAndFlagsNothing(t *testing.T) {
	t.Parallel()
	t.Run("one task", func(t *testing.T) {
		t.Parallel()
		w := newSiteWorld(t)
		project, _ := w.folderProject(t, "keep.txt", "gone.txt")
		goal := w.submitGoal(t, project, "Change the site")

		w.reached(t, "build")
		root := w.cityWork(project)[0]
		require.Equal(t, siteLines("building", ""), what(root.Sites))
		require.Empty(t, root.Commit)
		require.NotEmpty(t, root.Sites[0].Task)
		require.NotEmpty(t, root.Sites[0].Persona)
		w.let(t, "build")
		w.reached(t, "review")
		require.Equal(t, siteLines("checking", ""), what(w.cityWork(project)[0].Sites))
		require.Equal(t, map[string]string{root.Sites[0].Task: "gilfoyle"}, w.reviewers(), "the page names the reviewer of a folder's task too")
		w.let(t, "review")
		w.a.awaitGoal(goal, "shipped")

		require.Empty(t, w.reviewers())
		require.Empty(t, w.cityWork(project)[0].Sites)
	})
	t.Run("two tasks", func(t *testing.T) {
		t.Parallel()
		w := newSiteWorld(t)
		project, _ := w.folderProject(t, "keep-a.txt", "gone-a.txt", "keep-b.txt", "gone-b.txt")
		goal := w.submitGoal(t, project, "Change the folder in two sites")

		w.reached(t, "build-a", "build-b")
		sites := w.cityWork(project)[0].Sites
		require.Equal(t, []string{
			"gone-a.txt deleted building 0", "gone-b.txt deleted building 0",
			"keep-a.txt changed building 20", "keep-b.txt changed building 20",
			"new-a.txt added building 16", "new-b.txt added building 16",
		}, what(sites))
		for _, s := range sites {
			require.Equal(t, []string{"", "", ""}, []string{s.Task, s.Goal, s.Persona}, "nobody can tell whose change it is")
		}
		w.let(t, "build-a")
		w.let(t, "build-b")
		w.let(t, "review")
		w.a.awaitGoal(goal, "shipped")

		require.Empty(t, w.cityWork(project)[0].Sites)
		require.NoFileExists(t, filepath.Join(w.gates, "at-build"), "only the two tasks built")
	})
}
