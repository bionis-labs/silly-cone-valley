package e2e_test

import (
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

type firstRunDesk struct {
	FirstRun struct {
		State string `json:"state"`
	} `json:"first_run"`
	Runtimes struct {
		Claude claudeOnDesk `json:"claude"`
	} `json:"runtimes"`
}

func (e *engine) firstRun() string {
	e.t.Helper()
	var d firstRunDesk
	e.get("/api/v1/snapshot/desk", &d)
	return d.FirstRun.State
}

func (d desk1) engineWith(t *testing.T) *engine {
	t.Helper()
	return startEngineWith(t, d.root, d.home, []string{
		"SCV_CLAUDE_BIN=" + fakeBinary, "PATH=" + d.bin + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
}

type threadGoalItems struct {
	Items []struct {
		Kind string `json:"kind"`
		Goal *struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"goal"`
	} `json:"items"`
}

func TestFirstRunWalk_AFreshEngineIsOpenAndTheFlowEndsItForGoodAcrossARestart(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	d := newDesk1(t)
	e := d.engineWith(t)

	var fresh firstRunDesk
	e.get("/api/v1/snapshot/desk", &fresh)
	require.Equal(t, "open", fresh.FirstRun.State)
	require.False(t, fresh.Runtimes.Claude.Blocked, "the check of the fake CLI passes")
	var board boardJSON
	e.get("/api/v1/snapshot/board", &board)
	require.Empty(t, board.Projects, "a fresh engine has no project")
	var goals struct {
		Goals []struct{ ID string } `json:"goals"`
	}
	e.get("/api/v1/snapshot/goals", &goals)
	require.Empty(t, goals.Goals)

	project := result[struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Roots []struct {
			Branch string `json:"branch"`
		} `json:"roots"`
	}](t, e.ok("project.add", fmt.Sprintf(`{"name":"Demo","repository":%q,"base_branch":"main"}`, d.source)))
	require.Equal(t, "Demo", project.Name)
	require.Len(t, project.Roots, 1)
	require.Equal(t, "main", project.Roots[0].Branch)
	require.Equal(t, "open", e.firstRun(), "adding a project does not end setup, the owner does")

	e.ok("runtime.check", `{}`)
	require.False(t, e.claude().Blocked)

	submitted := result[apiGoal](t, e.ok("goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":"Add a README section that explains how to run the tests."}`, project.ID)))
	var thread threadGoalItems
	e.get("/api/v1/snapshot/thread/erlich", &thread)
	var cards []string
	for _, item := range thread.Items {
		if item.Kind == "goal" && item.Goal != nil {
			cards = append(cards, item.Goal.ID)
		}
	}
	require.Equal(t, []string{submitted.ID}, cards, "the goal is a card in the host's thread")

	closed := result[struct {
		State string `json:"state"`
	}](t, e.ok("firstrun.close", `{"how":"finished"}`))
	require.Equal(t, "finished", closed.State)
	require.Equal(t, "finished", e.firstRun())
	again := result[struct {
		State string `json:"state"`
	}](t, e.ok("firstrun.close", `{"how":"skipped"}`))
	require.Equal(t, "finished", again.State, "the first answer stays")

	require.NoError(t, e.terminate())
	restarted := d.engineWith(t)
	require.Equal(t, "finished", restarted.firstRun(), "the flag is in the engine's database, not in a page")
}

func TestFirstRunWalk_SkippingIsRememberedAcrossARestartAndDoesNotNeedAProject(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	d := newDesk1(t)
	e := d.engineWith(t)
	require.Equal(t, "open", e.firstRun())

	e.ok("firstrun.close", `{"how":"skipped"}`)
	require.Equal(t, "skipped", e.firstRun())
	e.refused("firstrun.close", `{"how":"open"}`, http.StatusBadRequest, "invalid")
	e.refused("firstrun.close", `{}`, http.StatusBadRequest, "invalid")
	require.Equal(t, "skipped", e.firstRun())

	require.NoError(t, e.terminate())
	restarted := d.engineWith(t)
	require.Equal(t, "skipped", restarted.firstRun())
	var board boardJSON
	restarted.get("/api/v1/snapshot/board", &board)
	require.Empty(t, board.Projects, "skipping added nothing")
}

func TestFirstRunWalk_AnOldOrSignedOutClaudeBlocksTheFlowWithTheFactsTheStepShowsAndFixingItOpensTheWay(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	for state, want := range map[string]claudeOnDesk{
		"old":      {State: "too_old", Blocked: true, Found: "2.1.331", Minimum: "2.1.332", Tested: "2.1.335"},
		"unsigned": {State: "not_signed_in", Blocked: true, Found: "2.1.332", Minimum: "2.1.332", Tested: "2.1.335"},
	} {
		t.Run(state, func(t *testing.T) {
			d := newDesk1(t)
			setFakeCheck(t, d.home, state)
			e := d.engineWith(t)

			var desk firstRunDesk
			e.get("/api/v1/snapshot/desk", &desk)
			require.Equal(t, "open", desk.FirstRun.State)
			require.Equal(t, want, desk.Runtimes.Claude)

			project := result[struct {
				ID string `json:"id"`
			}](t, e.ok("project.add", fmt.Sprintf(`{"name":"Demo","repository":%q,"base_branch":"main"}`, d.source)))
			submitted := result[apiGoal](t, e.ok("goal.submit", fmt.Sprintf(`{"project_id":%q,"brief":"Add a README section."}`, project.ID)))
			var waiting struct {
				Goal struct {
					State    string `json:"state"`
					PlanWait string `json:"plan_wait"`
				} `json:"goal"`
			}
			e.await("the goal says it waits for Claude Code", func() bool {
				e.get("/api/v1/snapshot/goal/"+submitted.ID, &waiting)
				return waiting.Goal.PlanWait == "runtime_unusable"
			})
			require.Equal(t, "planning", waiting.Goal.State)

			setFakeCheck(t, d.home, "ok")
			e.ok("runtime.check", `{}`)
			require.False(t, e.claude().Blocked)
			e.await("planning is no longer held back by Claude Code", func() bool {
				e.get("/api/v1/snapshot/goal/"+submitted.ID, &waiting)
				return waiting.Goal.PlanWait != "runtime_unusable"
			})
			require.Equal(t, "open", e.firstRun(), "the check does not end setup either")
		})
	}
}

func TestFirstRunWalk_TheFirstGoalFromTheFlowIsPlannedByTheHostAndItsPlanCardIsInTheHostsThread(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	w, a := newAPIWorld(t, "floordemo")
	var desk firstRunDesk
	a.get("/api/v1/snapshot/desk", &desk)
	require.Equal(t, "open", desk.FirstRun.State)
	require.False(t, desk.Runtimes.Claude.Blocked)

	submitted := a.submit(w)
	proposed := a.awaitGoal(submitted.ID, "proposed")
	var keys []string
	for _, item := range proposed.Goal.Plan.Items {
		keys = append(keys, item.Key)
	}
	require.Equal(t, hostPlanKeys, keys)
	var thread threadGoalItems
	a.get("/api/v1/snapshot/thread/erlich", &thread)
	var cards []string
	for _, item := range thread.Items {
		if item.Kind == "goal" && item.Goal != nil {
			cards = append(cards, item.Goal.ID+" "+item.Goal.State)
		}
	}
	require.Equal(t, []string{submitted.ID + " proposed"}, cards)

	a.ok("firstrun.close", `{"how":"finished"}`)
	a.get("/api/v1/snapshot/desk", &desk)
	require.Equal(t, "finished", desk.FirstRun.State)
}
