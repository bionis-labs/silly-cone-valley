package e2e_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const apiToken = "e2e-api-token"

type api struct{ *client }

func serveAPI(t *testing.T, w *taskWorld) *api { return serveAPIAs(t, w, "goal-api") }

func serveAPIAs(t *testing.T, w *taskWorld, keyPrefix string) *api {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	b := w.b
	go func() {
		done <- httpapi.Serve(ctx, ln, b.HTTPOptions(fstest.MapFS{"index.html": {Data: []byte("ui")}}, apiToken, slog.New(slog.DiscardHandler)))
	}()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})
	return &api{newClient(t, "http://"+ln.Addr().String(), keyPrefix, apiToken, 2*time.Minute)}
}

type apiGoal struct {
	ID       string `json:"id"`
	Branch   string `json:"branch"`
	State    string `json:"state"`
	Problem  string `json:"problem"`
	Note     string `json:"note"`
	Total    int    `json:"total"`
	Merged   int    `json:"merged"`
	Landings []struct {
		Compare string `json:"compare"`
	} `json:"landings"`
	Plan struct {
		Items []struct {
			Key       string   `json:"key"`
			Title     string   `json:"title"`
			DependsOn []string `json:"depends_on_keys"`
		} `json:"items"`
	} `json:"plan"`
	Tasks []struct {
		TaskID  string `json:"task_id"`
		Key     string `json:"key"`
		State   string `json:"state"`
		Persona string `json:"persona_id"`
	} `json:"tasks"`
}

type apiGoalPage struct {
	Goal  apiGoal `json:"goal"`
	Tasks []struct {
		Key     string `json:"key"`
		State   string `json:"state"`
		Waiting string `json:"waiting"`
		Merge   string `json:"merge"`
		Review  *struct {
			Verdict string `json:"verdict"`
		} `json:"review"`
	} `json:"tasks"`
	Ship *struct {
		Tasks []struct {
			Title string `json:"title"`
			Own   []struct {
				Gate string `json:"gate"`
			} `json:"own"`
		} `json:"tasks"`
		Diff *struct {
			Total int `json:"total"`
			Files []struct {
				Path string `json:"path"`
			} `json:"files"`
		} `json:"diff"`
	} `json:"ship"`
}

func (a *api) goalPage(id string) apiGoalPage {
	a.t.Helper()
	var page apiGoalPage
	a.get("/api/v1/snapshot/goal/"+id, &page)
	return page
}

func (a *api) awaitGoal(id, state string) apiGoalPage {
	a.t.Helper()
	var page apiGoalPage
	eventually.Until(a.t, func() bool {
		page = a.goalPage(id)
		return page.Goal.State == state
	}, 4*time.Minute, 100*time.Millisecond, "the goal should be %s", state)
	return page
}

func (a *api) awaitTaskState(goalID, key, state string) {
	a.t.Helper()
	var last string
	eventually.Until(a.t, func() bool {
		for _, tk := range a.goalPage(goalID).Tasks {
			if tk.Key == key {
				last = tk.State
			}
		}
		return last == state
	}, 4*time.Minute, 100*time.Millisecond, "task %s should be %s, it is %s", key, state, last)
}

func (a *api) submit(w *taskWorld) apiGoal {
	a.t.Helper()
	var out struct {
		Result apiGoal `json:"result"`
	}
	require.NoError(a.t, json.Unmarshal(a.ok("goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":%q}`, w.project, hostBrief)), &out))
	return out.Result
}

func newAPIWorld(t *testing.T, scenario string) (*taskWorld, *api) {
	t.Helper()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE="+scenario)
	return w, serveAPI(t, w)
}

func TestGoalAPI_AGoalIsSubmittedPlannedApprovedBuiltReviewedMergedAndShippedThroughTheHTTPAPIAlone(t *testing.T) {
	t.Parallel()
	w, a := newAPIWorld(t, "floordemo")
	shell(t, w.source, "git", "config", "remote.origin.url", "https://github.com/acme/demo.git")
	shell(t, w.source, "git", "config", "url."+w.origin+".pushInsteadOf", "https://github.com/acme/demo.git")

	submitted := a.submit(w)
	require.Equal(t, "planning", submitted.State)
	proposed := a.awaitGoal(submitted.ID, "proposed")
	require.Equal(t, hostPlanKeys, func() []string {
		var keys []string
		for _, item := range proposed.Goal.Plan.Items {
			keys = append(keys, item.Key)
		}
		return keys
	}())
	require.Empty(t, proposed.Goal.Tasks)
	a.refused("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID), http.StatusConflict, "conflict")

	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	running := a.awaitGoal(submitted.ID, "running")
	require.Equal(t, 5, running.Goal.Total)
	eventually.Until(t, func() bool {
		var waiting string
		for _, tk := range a.goalPage(submitted.ID).Tasks {
			if tk.Key == "docs" {
				waiting = tk.Waiting
			}
		}
		return strings.HasPrefix(waiting, "waiting for")
	}, time.Minute, 50*time.Millisecond, "the page says what the last task waits for")

	ready := a.awaitGoal(submitted.ID, "ready_to_ship")

	require.Equal(t, 5, ready.Goal.Merged)
	require.NotNil(t, ready.Ship)
	require.Len(t, ready.Ship.Tasks, 5)
	for _, tk := range ready.Ship.Tasks {
		require.NotEmpty(t, tk.Own, tk.Title)
	}
	require.NotNil(t, ready.Ship.Diff)
	var paths []string
	for _, f := range ready.Ship.Diff.Files {
		paths = append(paths, f.Path)
	}
	for _, want := range []string{"alpha.txt", "beta.txt", "gamma.txt", "delta.txt", "docs.txt", "shared.txt"} {
		require.Contains(t, paths, want)
	}
	betaPage := a.taskPage(ready.Goal.Tasks[1].TaskID)
	var changes, approvals int
	for _, r := range betaPage.Receipts {
		if r.Review != nil && r.Review.Verdict == "changes_requested" {
			changes++
			require.NotEmpty(t, r.Review.Findings)
			require.Equal(t, "beta.txt", r.Review.Findings[0].Path)
		}
		if r.Review != nil && r.Review.Verdict == "approved" {
			approvals++
		}
	}
	require.Equal(t, []int{1, 1}, []int{changes, approvals}, "the seeded bug was caught once and the fix approved")
	var merges []string
	for _, e := range a.allTaskEvents(ready.Goal) {
		if e == "task.merge_failed" {
			merges = append(merges, e)
		}
	}
	require.NotEmpty(t, merges, "two tasks wrote shared.txt, and the second to merge was sent back with a report")
	require.Equal(t, "ready", a.taskPage(w.task.ID).Task.State, "the standalone task is untouched")

	var shipped struct {
		Result struct {
			Goal apiGoal `json:"goal"`
			Note string  `json:"note"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID)), &shipped))
	require.Equal(t, "shipped", shipped.Result.Goal.State)
	require.Len(t, shipped.Result.Goal.Landings, 1)
	require.Equal(t, "https://github.com/acme/demo/compare/main..."+submitted.Branch, shipped.Result.Goal.Landings[0].Compare)
	require.Contains(t, shell(t, w.origin, "git", "for-each-ref", "--format=%(refname)"), "refs/heads/"+submitted.Branch)
	wantDone := []need{{Key: "done:" + submitted.ID, Kind: "done", Detail: "Build alpha, beta and gamma, wire alpha and beta together, and document… was pushed.", Href: "#/goals/" + submitted.ID}}
	require.Equal(t, wantDone, a.doneNeeds(), "the first push is one goal update")
	a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	require.Equal(t, "shipped", a.goalPage(submitted.ID).Goal.State)
	require.Equal(t, wantDone, a.doneNeeds(), "the second ship delivers again and still leaves one goal update")
}

func (a *api) doneNeeds() []need {
	a.t.Helper()
	var list struct {
		Needs []need `json:"needs"`
	}
	a.get("/api/v1/snapshot/needs", &list)
	var done []need
	for _, n := range list.Needs {
		if n.Kind == "done" {
			done = append(done, n)
		}
	}
	return done
}

type apiTaskPage struct {
	Task struct {
		State     string `json:"state"`
		Attention string `json:"attention"`
		Stalled   string `json:"stalled"`
		Merge     string `json:"merge"`
	} `json:"task"`
	Receipts []struct {
		Gate    string `json:"gate"`
		Verdict string `json:"verdict"`
		Review  *struct {
			Verdict  string `json:"verdict"`
			Findings []struct {
				Path string `json:"path"`
			} `json:"findings"`
		} `json:"review"`
	} `json:"receipts"`
	Events []struct {
		Type string `json:"type"`
	} `json:"events"`
}

func (a *api) taskPage(id string) apiTaskPage {
	a.t.Helper()
	var page apiTaskPage
	a.get("/api/v1/snapshot/task/"+id+"?limit=1000", &page)
	return page
}

func (a *api) allTaskEvents(g apiGoal) []string {
	a.t.Helper()
	var types []string
	for _, tk := range g.Tasks {
		for _, e := range a.taskPage(tk.TaskID).Events {
			types = append(types, e.Type)
		}
	}
	return types
}

func TestGoalAPI_SendingThePlanBackPlansAgainAndAFailedPlanIsReplannedFromTheFailure(t *testing.T) {
	t.Parallel()
	w, a := newAPIWorld(t, "hostplan")
	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")

	a.ok("goal.send_back", fmt.Sprintf(`{"goal_id":%q,"note":"fold docs into delta"}`, submitted.ID))
	require.Equal(t, "planning", a.goalPage(submitted.ID).Goal.State)
	again := a.awaitGoal(submitted.ID, "proposed")
	require.Len(t, again.Goal.Plan.Items, 5)
	eventually.Until(t, func() bool {
		records := w.hostRecords(t)
		return len(records) == 2 && records[0].state == "ended" && records[1].state == "ended"
	}, time.Minute, 50*time.Millisecond, "the host planned twice")
	a.refused("goal.send_back", fmt.Sprintf(`{"goal_id":%q,"note":""}`, submitted.ID), http.StatusBadRequest, "invalid")
}

func TestGoalAPI_AHostThatCannotPlanLeavesTheProblemOnTheGoalAndReplanRunsItAgain(t *testing.T) {
	t.Parallel()
	w, a := newAPIWorld(t, "hostbad")
	submitted := a.submit(w)
	eventually.Until(t, func() bool { return a.goalPage(submitted.ID).Goal.Problem != "" }, time.Minute, 50*time.Millisecond)
	failed := a.goalPage(submitted.ID)
	require.Equal(t, "planning", failed.Goal.State)
	require.Contains(t, failed.Goal.Problem, "could not produce a valid plan")
	eventually.Until(t, func() bool {
		records := w.hostRecords(t)
		return len(records) == 1 && records[0].state == "ended"
	}, time.Minute, 50*time.Millisecond)

	a.ok("goal.replan", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))

	eventually.Until(t, func() bool {
		records := w.hostRecords(t)
		return len(records) == 2 && records[1].state == "ended"
	}, time.Minute, 50*time.Millisecond, "the host ran a second time")
	a.refused("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID), http.StatusConflict, "conflict")
}

func TestGoalAPI_CancellingARunningGoalStopsItsRunsAndCancelsItsTasks(t *testing.T) {
	w, a := newAPIWorld(t, "hostplan")
	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	f := w.floorOf(mustGoalView(t, w, submitted.ID))
	alpha := f.awaitLive(t, "alpha")

	a.ok("goal.cancel", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))

	page := a.goalPage(submitted.ID)
	require.Equal(t, "cancelled", page.Goal.State)
	for _, tk := range page.Tasks {
		require.Equal(t, "cancelled", tk.State, tk.Key)
	}
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), alpha.Run, 0, 1)
		return err == nil && detail.Run.State == "ended"
	}, time.Minute, 50*time.Millisecond, "the run of the active task was stopped")
	eventually.Until(t, func() bool {
		desk, err := everyRun(t, w.b.Run)
		if err != nil {
			return false
		}
		for _, r := range desk.Runs {
			if r.State != "ended" {
				return false
			}
		}
		return true
	}, time.Minute, 50*time.Millisecond, "no run is left alive for a cancelled goal, including the ones that were still waiting for their start slot")
	a.refused("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID), http.StatusConflict, "conflict")
}

func TestGoalAPI_StoppingAGoalTaskLeavesItDeferredAndTheOwnerCanBringItBack(t *testing.T) {
	t.Parallel()
	w, a := newAPIWorld(t, "hostplan")
	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	f := w.floorOf(mustGoalView(t, w, submitted.ID))
	alpha := f.awaitLive(t, "alpha")
	f.awaitLive(t, "beta")

	a.ok("task.stop", fmt.Sprintf(`{"task_id":%q}`, alpha.ID))

	a.awaitTaskState(submitted.ID, "alpha", "deferred")
	eventually.Never(t, func() bool {
		for _, tk := range a.goalPage(submitted.ID).Tasks {
			if tk.Key == "alpha" && tk.State != "deferred" {
				return true
			}
		}
		return false
	}, 3*time.Second, 100*time.Millisecond, "the scheduler does not start a stopped goal task again")
	require.Equal(t, "active", f.get(t, "beta").State, "the other tasks go on")

	a.ok("task.undefer", fmt.Sprintf(`{"task_id":%q}`, alpha.ID))

	a.awaitTaskState(submitted.ID, "alpha", "active")
}

func TestGoalAPI_ACheckThatCannotFinishShowsAsStalledAndRecheckRunsItAgainAtOnce(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=reviewsilent")
	a := serveAPI(t, w)
	w.submitWork(t)
	eventually.Until(t, func() bool {
		view, err := w.b.Task.Get(t.Context(), w.task.ID)
		return err == nil && view.State == "verifying" && w.stalled(t)
	}, time.Minute, 50*time.Millisecond)
	page := a.taskPage(w.task.ID)
	require.Equal(t, "stalled", page.Task.Attention)
	require.Equal(t, "review", page.Task.Stalled, "the gate that could not finish")
	runsBefore := len(w.reviewerRuns(t))

	a.ok("task.recheck", fmt.Sprintf(`{"task_id":%q}`, w.task.ID))

	eventually.Until(t, func() bool { return len(w.reviewerRuns(t)) > runsBefore }, time.Minute, 50*time.Millisecond, "a new review started without waiting for the retry timer")
	a.refused("task.recheck", fmt.Sprintf(`{"task_id":%q}`, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"), http.StatusNotFound, "not_found")
	require.True(t, slices.Contains([]string{"verifying"}, a.taskPage(w.task.ID).Task.State))
}

func mustGoalView(t *testing.T, w *taskWorld, id string) goal.GoalView {
	t.Helper()
	return w.goalView(t, id)
}
