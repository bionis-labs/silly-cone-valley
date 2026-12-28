package e2e_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type folderGoalPage struct {
	Goal struct {
		State     string   `json:"state"`
		Published bool     `json:"published"`
		Folders   []string `json:"folder_roots"`
		Landings  []struct {
			Root string `json:"root"`
		} `json:"landings"`
		Tasks []struct {
			TaskID string `json:"task_id"`
			Key    string `json:"key"`
		} `json:"tasks"`
	} `json:"goal"`
	Ship *struct {
		Folders []string `json:"folder_roots"`
	} `json:"ship"`
}

func ownerFolder(t *testing.T, w *taskWorld, name string) string {
	t.Helper()
	folder := filepath.Join(filepath.Dir(w.source), name)
	writeFile(t, folder, "index.md", "the owner's notes\n")
	return folder
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	return string(data)
}

func stillRunning(pid int) bool {
	state, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && len(state) > 0 && state[0] != 'Z'
}

func changesOf(submitted domain.TaskSubmitted, root domain.RootID) domain.FolderChanges {
	for _, d := range submitted.Delivery {
		if d.Root == root {
			return d.Changes
		}
	}
	return domain.FolderChanges{}
}

func TestFoldersWalk_TwoTasksChangeOneFolderAtOnceItsOwnersProcessSurvivesAndTheGoalEndsWithNothingToPush(t *testing.T) {
	t.Parallel()
	barrier := t.TempDir()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=folders", "SCV_FAKE_BARRIER="+barrier+",3")
	folder := ownerFolder(t, w, "notes")
	link := filepath.Join(filepath.Dir(w.source), "links", "notes")
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o755))
	require.NoError(t, os.Symlink(folder, link))
	owners := exec.Command("sleep", "120")
	owners.Dir = folder
	require.NoError(t, owners.Start())
	t.Cleanup(func() {
		_ = owners.Process.Kill()
		_, _ = owners.Process.Wait()
	})
	project, err := w.b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Notes", Kind: "folder", Repository: link})
	require.NoError(t, err)
	resolved, err := filepath.EvalSymlinks(folder)
	require.NoError(t, err)
	require.Equal(t, resolved, project.Roots[0].Path, "a folder added through a link is kept as the folder it leads to")
	_, err = w.b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Again", Kind: "folder", Repository: link})
	require.ErrorContains(t, err, "already the root notes of the project Notes", "the link is the same folder")
	a := serveAPI(t, w)

	var submitted struct {
		Result apiGoal `json:"result"`
	}
	require.NoError(t, json.Unmarshal(a.ok("goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":%q}`, project.ID, "Write two notes")), &submitted))
	a.awaitGoal(submitted.Result.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.Result.ID))
	eventually.Until(t, func() bool {
		entries, err := os.ReadDir(barrier)
		return err == nil && len(entries) == 2
	}, time.Minute, 50*time.Millisecond, "both tasks started and listed the folder")
	writeFile(t, link, "via-link.md", "the owner's edit through the link\n")
	writeFile(t, barrier, "owner", "")
	a.awaitGoal(submitted.Result.ID, "shipped")

	var page folderGoalPage
	a.get("/api/v1/snapshot/goal/"+submitted.Result.ID, &page)
	ids := map[string]string{}
	for _, tk := range page.Goal.Tasks {
		ids[tk.Key] = tk.TaskID
	}
	tl := w.timelineOf(t, submitted.Result.ID, ids)

	t.Run("both tasks ran in the folder at the same time", func(t *testing.T) {
		require.Less(t, tl.startedSeq("a", 1), tl.submissions("b")[0].seq)
		require.Less(t, tl.startedSeq("b", 1), tl.submissions("a")[0].seq)
		for key, file := range map[string]string{"a": "a.md", "b": "b.md"} {
			changes := changesOf(tl.submissions(key)[0].ev.(domain.TaskSubmitted), "notes")
			require.Contains(t, changes.Added, file, "the difference of the lists names the file the task wrote")
			require.Contains(t, changes.Added, "via-link.md", "a file written through the link is in the folder the engine lists")
			require.NotContains(t, changes.Added, "index.md")
			require.Empty(t, changes.Changed)
			require.Empty(t, changes.Removed)
			require.Equal(t, "notes/"+file+"\n", readFile(t, folder, file))
		}
	})

	t.Run("the goal ends with nothing pushed and names its folder", func(t *testing.T) {
		require.True(t, page.Goal.Published)
		require.Empty(t, page.Goal.Landings)
		require.Equal(t, []string{"notes"}, page.Goal.Folders)
		require.NotZero(t, tl.mergedSeq("a"))
		require.NotZero(t, tl.mergedSeq("b"))
		require.NoDirExists(t, filepath.Join(folder, ".git"), "nothing made the owner's folder a repository")
		require.DirExists(t, filepath.Join(folder, domain.WorkFolder, "shared"))
	})

	t.Run("a process the owner started in the folder outlives every run", func(t *testing.T) {
		require.True(t, stillRunning(owners.Process.Pid))
	})
}

func TestFoldersWalk_AMixedGoalShipsOnlyItsRepositoryAndLeavesTheFolderChangedInPlace(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=folders")
	folder := ownerFolder(t, w, "notes")
	_, err := w.b.Task.AddRoot(t.Context(), task.AddRootInput{ProjectID: w.project, Kind: "folder", Repository: folder})
	require.NoError(t, err)
	a := serveAPI(t, w)

	submitted := a.submitBrief(w, "Add the api and its note")
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	a.awaitGoal(submitted.ID, "ready_to_ship")
	var ready folderGoalPage
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &ready)
	require.Equal(t, []string{"notes"}, ready.Goal.Folders)
	require.NotNil(t, ready.Ship)
	require.Equal(t, []string{"notes"}, ready.Ship.Folders)
	inPlace := map[string]bool{}
	for _, tk := range ready.Goal.Tasks {
		var review struct {
			Files []struct {
				Path    string `json:"path"`
				InPlace bool   `json:"in_place"`
			} `json:"files"`
		}
		a.get("/api/v1/snapshot/task/"+tk.TaskID+"/review", &review)
		for _, f := range review.Files {
			inPlace[filepath.Base(f.Path)] = f.InPlace
		}
	}
	require.Equal(t, map[string]bool{"api.txt": false, "api.md": true}, inPlace, "a folder's file is marked in place, with no line counts")

	a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	a.awaitGoal(submitted.ID, "shipped")

	goalBranch := submitted.Branch
	var shipped folderGoalPage
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &shipped)
	require.Len(t, shipped.Goal.Landings, 1, "only the repository is pushed")
	require.Equal(t, "source", shipped.Goal.Landings[0].Root)
	require.Equal(t, shell(t, w.source, "git", "rev-parse", goalBranch), shell(t, w.origin, "git", "rev-parse", "refs/heads/"+goalBranch))
	require.Equal(t, "source/api.txt", shell(t, w.source, "git", "show", goalBranch+":api.txt"))
	require.Equal(t, "notes/api.md\n", readFile(t, folder, "api.md"), "the folder keeps the change in place")
	_, err = os.Stat(filepath.Join(w.source, "api.md"))
	require.ErrorIs(t, err, os.ErrNotExist)
}
