package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type desk1 struct {
	source string
	origin string
	home   string
	root   string
	bin    string
}

func newDesk1(t *testing.T) desk1 {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root, home := newRoot(t)
	base := filepath.Dir(home)
	d := desk1{source: filepath.Join(base, "source"), origin: filepath.Join(base, "origin.git"), home: home, root: root, bin: filepath.Join(base, "bin")}
	require.NoError(t, os.MkdirAll(d.source, 0o755))
	require.NoError(t, os.MkdirAll(d.bin, 0o755))
	writeFile(t, d.bin, "gh", "#!/bin/sh\nexit 1\n")
	require.NoError(t, os.Chmod(filepath.Join(d.bin, "gh"), 0o755))
	shell(t, base, "git", "init", "--quiet", "--bare", d.origin)
	shell(t, d.source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, d.source, "git", "config", "user.name", "Owner")
	shell(t, d.source, "git", "config", "user.email", "owner@example.com")
	shell(t, d.source, "git", "remote", "add", "origin", d.origin)
	writeFile(t, d.source, "README.md", "demo\n")
	shell(t, d.source, "git", "add", ".")
	shell(t, d.source, "git", "commit", "--quiet", "-m", "base")
	return d
}

func (d desk1) engine(t *testing.T) *engine {
	t.Helper()
	return startEngineWith(t, d.root, d.home, []string{
		"SCV_CLAUDE_BIN=" + fakeBinary, "PATH=" + d.bin + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
}

type taskJSON struct {
	ID      string `json:"id"`
	State   string `json:"state"`
	RunID   string `json:"run_id"`
	Branch  string `json:"branch"`
	Commit  string `json:"commit"`
	Persona string `json:"persona_id"`
}

type boardJSON struct {
	Projects []struct {
		ID string `json:"id"`
	} `json:"projects"`
	Tasks []taskJSON `json:"tasks"`
}

type taskPageJSON struct {
	Task     taskJSON `json:"task"`
	Receipts []struct {
		Gate    string `json:"gate"`
		Verdict string `json:"verdict"`
	} `json:"receipts"`
	Events []struct {
		Type string `json:"type"`
	} `json:"events"`
}

func result[T any](t *testing.T, body []byte) T {
	t.Helper()
	var out struct {
		Result T `json:"result"`
	}
	require.NoError(t, json.Unmarshal(body, &out))
	return out.Result
}

func (e *engine) taskPage(id string) taskPageJSON {
	e.t.Helper()
	var page taskPageJSON
	e.get("/api/v1/snapshot/task/"+id, &page)
	return page
}

func (e *engine) awaitTask(id, state string) taskJSON {
	e.t.Helper()
	var got taskJSON
	e.await("the task reaches "+state, func() bool {
		got = e.taskPage(id).Task
		return got.State == state
	})
	return got
}

func (d desk1) addTask(t *testing.T, e *engine) string {
	t.Helper()
	project := result[struct {
		ID string `json:"id"`
	}](t, e.ok("project.add", fmt.Sprintf(`{"name":"Demo","repository":%q,"base_branch":"main"}`, d.source)))
	created := result[taskJSON](t, e.ok("task.create", fmt.Sprintf(`{"project_id":%q,"title":"Write the result","objective":"result.txt exists","criteria":["result.txt exists"],"constraints":[],"scope":["*.txt"]}`, project.ID)))
	e.ok("task.ready", fmt.Sprintf(`{"task_id":%q}`, created.ID))
	return created.ID
}

func (d desk1) startAndCommit(t *testing.T, e *engine, taskID string) taskJSON {
	t.Helper()
	started := result[taskJSON](t, e.ok("task.start", fmt.Sprintf(`{"task_id":%q,"persona_id":"erlich"}`, taskID)))
	require.Equal(t, "active", started.State)
	e.await("the run goes live", func() bool { return e.runOf(started.RunID).State == "live" })
	clone := worktreeIn(d.source, taskID)
	writeFile(t, clone, "result.txt", "done\n")
	shell(t, clone, "git", "add", "-A")
	shell(t, clone, "git", "commit", "--quiet", "-m", "write the result")
	return started
}

func TestM1Walk_FromAProjectToABranchOnOriginOverTheApiOfTheBuiltEngine(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	d := newDesk1(t)
	e := d.engine(t)
	taskID := d.addTask(t, e)
	started := d.startAndCommit(t, e, taskID)

	e.ok("run.send", fmt.Sprintf(`{"run_id":%q,"text":%q}`, started.RunID, submitMet))
	verified := e.awaitTask(taskID, "verified")

	page := e.taskPage(taskID)
	require.NotEmpty(t, page.Receipts)
	for _, r := range page.Receipts {
		require.Equal(t, "pass", r.Verdict, r.Gate)
	}
	var review struct {
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	e.get("/api/v1/snapshot/task/"+taskID+"/review", &review)
	require.Len(t, review.Files, 1)
	require.Equal(t, "result.txt", review.Files[0].Path)
	approved := result[struct {
		Task taskJSON `json:"task"`
	}](t, e.ok("task.approve", fmt.Sprintf(`{"task_id":%q}`, taskID)))
	require.Equal(t, "done", approved.Task.State)
	require.Equal(t, verified.Commit, shell(t, d.origin, "git", "rev-parse", "refs/heads/"+verified.Branch))
	var types []string
	for _, ev := range e.taskPage(taskID).Events {
		types = append(types, ev.Type)
	}
	require.Contains(t, types, "task.verified")
	require.Contains(t, types, "task.landed")
	status, body := e.command("task.approve", fmt.Sprintf(`{"task_id":%q}`, taskID))
	require.Equal(t, http.StatusConflict, status, string(body))
}

func TestM1Walk_AUsageLimitPausesTheLaneAndTheOwnerCanStartAgainFromTheApi(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	d := newDesk1(t)
	e := d.engine(t)
	id := e.startRun("erlich", "hello")
	e.await("the run goes live", func() bool { return e.runOf(id).State == "live" })
	e.turnsReach(id, 1)

	e.say(id, "fake:usagelimitonce")

	e.await("the lane pauses", func() bool { return e.desk().LanePaused })
	var usage struct {
		Chip   bool `json:"chip"`
		Limits int  `json:"limits"`
		Lane   struct {
			Reason string `json:"reason"`
		} `json:"lane"`
	}
	e.get("/api/v1/snapshot/usage", &usage)
	require.True(t, usage.Chip)
	require.Equal(t, 1, usage.Limits)
	require.Equal(t, "usage_limit", usage.Lane.Reason)
	e.queuedFor("jared")

	e.ok("lane.resume", `{}`)

	require.False(t, e.desk().LanePaused)
	e.startRun("richard", "hi")
}

func TestM1Walk_AKilledEngineLosesNothingAndTheTaskResumesAndIsVerified(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	d := newDesk1(t)
	e := d.engine(t)
	taskID := d.addTask(t, e)
	started := d.startAndCommit(t, e, taskID)
	e.crash()

	e = d.engine(t)

	require.Equal(t, "active", e.taskPage(taskID).Task.State, "a task whose run can be resumed is kept")
	require.Equal(t, "interrupted", e.runOf(started.RunID).State)
	e.ok("task.resume", fmt.Sprintf(`{"task_id":%q}`, taskID))
	e.await("the resumed run goes live", func() bool { return e.runOf(started.RunID).State == "live" })
	e.ok("run.send", fmt.Sprintf(`{"run_id":%q,"text":%q}`, started.RunID, submitMet))
	e.awaitTask(taskID, "verified")
	e.ok("task.cancel", fmt.Sprintf(`{"task_id":%q}`, taskID))
	require.Equal(t, "cancelled", e.taskPage(taskID).Task.State)
}
