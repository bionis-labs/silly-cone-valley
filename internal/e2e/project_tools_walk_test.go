package e2e_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func startRepositoryAsTheSkillSays(t *testing.T, path string) {
	t.Helper()
	text, err := fs.ReadFile(skillfs.Shipped(), "set-up-a-project/SKILL.md")
	require.NoError(t, err)
	_, script, found := strings.Cut(string(text), "```sh\n")
	require.True(t, found)
	script, _, _ = strings.Cut(script, "```")
	run := exec.CommandContext(t.Context(), "sh", "-e", "-c", strings.ReplaceAll(script, "/path/to/my-project", path))
	run.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}
	out, err := run.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestProjectWalk_TheHostAddsARepositoryInsideAParentFolderProjectAndBothWorkAtOnce(t *testing.T) {
	t.Parallel()
	barrier := t.TempDir()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=folders", "SCV_FAKE_BARRIER="+barrier+",3")
	a := serveAPI(t, w)
	development := ownerFolder(t, w, "development")
	shop := filepath.Join(development, "my shop")
	startRepositoryAsTheSkillSays(t, shop)
	said := func(run, part string) {
		eventually.Until(t, func() bool {
			texts, _ := w.runTexts(t, run)
			return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, part) })
		}, time.Minute, 20*time.Millisecond, "the host says %q", part)
		eventually.Until(t, func() bool {
			live, held, err := w.b.Run.LiveOf(t.Context(), "erlich")
			require.NoError(t, err)
			return !held || !live.TurnRunning
		}, time.Minute, 20*time.Millisecond, "the host is free")
	}
	ask := func(path, name, part string) {
		sent, err := w.b.Thread.Send(t.Context(), "erlich", fmt.Sprintf(`fake:project {"path":%q,"name":%q}`, path, name))
		require.NoError(t, err)
		said(sent.RunID, part)
	}
	projects := func() map[string]task.ProjectView {
		board, err := w.b.Task.Board(t.Context())
		require.NoError(t, err)
		found := map[string]task.ProjectView{}
		for _, p := range board.Projects {
			found[p.Name] = p
		}
		return found
	}

	ask(development, "Development", development+", a plain folder")
	ask(shop, "My shop", shop+", a repository, branch main")
	ask(shop, "Again", "already a root of a project")
	require.Len(t, projects(), 3, "the world's own project and the two the host added")

	run, delivered, err := w.b.Thread.Offer(t.Context(), "erlich", fmt.Sprintf(`fake:project {"path":%q}`, filepath.Dir(development)))
	require.NoError(t, err)
	require.True(t, delivered)
	said(run.String(), "did not start with the owner's own message")
	require.Len(t, projects(), 3)

	created, err := w.b.Task.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: projects()["My shop"].ID, Contract: domain.ContractInput{
		Title: "Add the price list", Objective: "Write root files [my-shop/prices.txt], together with the other task.", Criteria: []string{"prices.txt exists"},
	}})
	require.NoError(t, err)
	_, err = w.b.Task.MakeReady(t.Context(), created.ID)
	require.NoError(t, err)
	var submitted struct {
		Result apiGoal `json:"result"`
	}
	require.NoError(t, json.Unmarshal(a.ok("goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":"Write two notes"}`, projects()["Development"].ID)), &submitted))
	a.awaitGoal(submitted.Result.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.Result.ID))
	eventually.Until(t, func() bool {
		entries, err := os.ReadDir(barrier)
		return err == nil && len(entries) == 2
	}, time.Minute, 20*time.Millisecond, "both notes are being written in the parent folder")

	_, err = w.b.Work.Start(t.Context(), work.StartInput{TaskID: created.ID, PersonaID: "carla"})
	require.NoError(t, err, "a task in the repository starts while the folder around it is in use")
	a.awaitGoal(submitted.Result.ID, "shipped")
	eventually.Until(t, func() bool {
		detail, err := w.b.Task.Get(t.Context(), created.ID)
		require.NoError(t, err)
		return detail.State == "verified"
	}, time.Minute, 20*time.Millisecond, "the repository's task is done too")
	require.NoFileExists(t, filepath.Join(shop, "prices.txt"), "the repository's work waits on its own branch")
	require.Equal(t, "notes/a.md\n", readFile(t, development, "a.md"))
}
