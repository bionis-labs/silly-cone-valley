package e2e_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/handoff"
)

const (
	hostBrief = "Build alpha, beta and gamma, wire alpha and beta together, and document it."
	planTool  = "mcp__scv__plan_propose"
)

var hostPlanKeys = []string{"alpha", "beta", "gamma", "delta", "docs"}

var hostPlanTitles = map[string]string{
	"alpha": "Build the alpha module", "beta": "Build the beta module", "gamma": "Build the gamma module",
	"delta": "Wire alpha and beta together", "docs": "Document the modules",
}

var hostPlanDeps = map[string][]string{"alpha": nil, "beta": nil, "gamma": nil, "delta": {"alpha", "beta"}, "docs": {"delta"}}

var hostPlanSizes = map[string]string{"alpha": "S", "beta": "M", "gamma": "S", "delta": "M", "docs": "S"}

func newHostWorld(t *testing.T, scenario string) *taskWorld {
	t.Helper()
	return newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE="+scenario)
}

func (w *taskWorld) submitGoal(t *testing.T) goal.GoalView {
	t.Helper()
	view, err := w.b.Goal.Submit(t.Context(), w.project, hostBrief)
	require.NoError(t, err)
	return view
}

func (w *taskWorld) goalView(t *testing.T, id string) goal.GoalView {
	t.Helper()
	view, err := w.b.Goal.Get(t.Context(), id)
	require.NoError(t, err)
	return view
}

func (w *taskWorld) awaitGoal(t *testing.T, id, state string) goal.GoalView {
	t.Helper()
	eventually.Until(t, func() bool { return w.goalView(t, id).State == state }, time.Minute, 50*time.Millisecond, "the goal should be %s, it is %s", state, w.goalView(t, id).State)
	return w.goalView(t, id)
}

func (w *taskWorld) awaitPlanFailure(t *testing.T, id string) goal.GoalView {
	t.Helper()
	eventually.Until(t, func() bool { return w.goalView(t, id).Problem != "" }, time.Minute, 50*time.Millisecond, "the goal should record why planning failed")
	return w.goalView(t, id)
}

type hostRecord struct {
	id        string
	workspace string
	tools     []string
	requested []string
	messages  []string
	owner     []string
	state     string
}

func (w *taskWorld) hostRecords(t *testing.T) []hostRecord {
	t.Helper()
	return w.hostRecordsOf(t, "erlich")
}

func (w *taskWorld) hostRecordsOf(t *testing.T, host string) []hostRecord {
	t.Helper()
	desk, err := everyRun(t, w.b.Run)
	require.NoError(t, err)
	var out []hostRecord
	for _, r := range desk.Runs {
		if r.PersonaID != host {
			continue
		}
		detail, err := w.b.Run.Detail(t.Context(), r.ID, 0, 1000)
		require.NoError(t, err)
		rec := hostRecord{id: r.ID, workspace: r.Workspace, state: detail.Run.State}
		for _, e := range detail.Events {
			switch ev := e.Event.(type) {
			case domain.RunInitValidated:
				rec.tools = ev.Tools
			case domain.ToolRequested:
				rec.requested = append(rec.requested, ev.Tool)
			case domain.RunMessage:
				if ev.Role == domain.RoleOwner {
					rec.owner = append(rec.owner, ev.Text)
				} else {
					rec.messages = append(rec.messages, ev.Text)
				}
			}
		}
		out = append(out, rec)
	}
	return out
}

func (w *taskWorld) onlyHostRun(t *testing.T) hostRecord {
	t.Helper()
	eventually.Until(t, func() bool {
		records := w.hostRecords(t)
		return len(records) == 1 && records[0].state == "ended"
	}, time.Minute, 50*time.Millisecond, "the host's run ends")
	return w.hostRecords(t)[0]
}

type frozenTree struct{ entries map[string]string }

func freezeOwnerFiles(t *testing.T, root string) frozenTree {
	t.Helper()
	entries := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() && (rel == ".scv" || rel == ".git") {
			return fs.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			entries[rel] = "link " + target
		case d.IsDir():
			entries[rel] = "dir " + info.Mode().String()
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			entries[rel] = "file " + info.Mode().String() + " " + hex.EncodeToString(sum[:])
		}
		return nil
	}))
	return frozenTree{entries: entries}
}

func (w *taskWorld) floorOf(view goal.GoalView) *floor {
	f := &floor{taskWorld: w, goal: domain.GoalID(view.ID), tasks: map[string]domain.TaskID{}}
	for _, p := range view.Tasks {
		f.tasks[p.Key] = domain.TaskID(p.Task)
	}
	return f
}

func TestHostWalk_AGoalIsPlannedByTheHostApprovedAndRunsThroughItsFiveTasksToReadyToShipWithTheHostDoingNothingButPlanning(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	ownerBefore := freezeOwnerFiles(t, w.source)
	refsBefore := shell(t, w.source, "git", "for-each-ref")
	originBefore := shell(t, w.origin, "git", "for-each-ref")

	submitted := w.submitGoal(t)
	require.Equal(t, "planning", submitted.State)
	proposed := w.awaitGoal(t, submitted.ID, "proposed")
	host := w.onlyHostRun(t)

	require.Len(t, proposed.Plan.Items, 5)
	var keys []string
	for _, item := range proposed.Plan.Items {
		keys = append(keys, item.Key)
		require.Equal(t, hostPlanTitles[item.Key], item.Title)
		require.Equal(t, hostPlanSizes[item.Key], item.Size)
		require.Equal(t, "builder", item.Role)
		require.Len(t, item.Criteria, 1)
		wantDeps := hostPlanDeps[item.Key]
		require.ElementsMatch(t, wantDeps, item.DependsOnKeys, item.Key)
		for i, key := range item.DependsOnKeys {
			require.Equal(t, hostPlanTitles[key], item.DependsOn[slices.Index(item.DependsOnKeys, key)], "dependency %d", i)
		}
	}
	require.Equal(t, hostPlanKeys, keys)
	require.Empty(t, proposed.Tasks, "the host created no task")

	require.Contains(t, host.tools, planTool, "the gateway gives the host plan_propose")
	require.Equal(t, []string{planTool}, host.requested, "the only tool call the host made")
	require.Equal(t, filepath.Join(w.source, ".scv", "worktrees", "host-"+host.id), host.workspace, "the host planned in a detached worktree of the repository")
	eventually.Until(t, func() bool {
		_, err := os.Stat(host.workspace)
		return errors.Is(err, fs.ErrNotExist)
	}, 10*time.Second, 20*time.Millisecond, "and the copy went when the plan was in")
	require.Equal(t, ownerBefore, freezeOwnerFiles(t, w.source), "the owner's files are byte for byte what they were")
	require.Equal(t, refsBefore, shell(t, w.source, "git", "for-each-ref"), "the host opened no goal branch")
	require.Equal(t, originBefore, shell(t, w.origin, "git", "for-each-ref"))
	require.Equal(t, "ready", w.state(t).State, "the standalone task is untouched")
	require.Zero(t, len(w.attemptsOfAllTasks(t)), "no task was started by the host")

	approved, err := w.b.Goal.Approve(t.Context(), proposed.ID)
	require.NoError(t, err)
	require.Equal(t, "running", approved.State)
	require.Len(t, approved.Tasks, 5)
	f := w.floorOf(approved)

	alpha, beta, gamma := f.awaitLive(t, "alpha"), f.awaitLive(t, "beta"), f.awaitLive(t, "gamma")
	require.Len(t, map[string]bool{alpha.Persona: true, beta.Persona: true, gamma.Persona: true}, 3, "three different builders at the same time")
	for _, persona := range []string{alpha.Persona, beta.Persona, gamma.Persona} {
		require.Contains(t, []string{"dinesh", "bighead", "carla", "gabe", "gwart"}, persona)
	}
	require.Equal(t, "ready", f.get(t, "delta").State)
	require.Equal(t, "ready", f.get(t, "docs").State)

	f.deliver(t, "alpha", "alpha.txt")
	f.deliver(t, "beta", "beta.txt")
	f.deliver(t, "gamma", "gamma.txt")
	f.awaitState(t, "alpha", "done")
	f.awaitState(t, "beta", "done")
	f.awaitState(t, "gamma", "done")
	f.deliver(t, "delta", "delta.txt")
	f.awaitState(t, "delta", "done")
	f.deliver(t, "docs", "docs.txt")
	f.awaitState(t, "docs", "done")
	ready := w.awaitGoal(t, submitted.ID, "ready_to_ship")

	for _, p := range ready.Tasks {
		require.Equal(t, "done", p.State, p.Key)
	}
	moments := f.history(t)
	for _, key := range hostPlanKeys {
		require.Equal(t, 1, count(moments, "task.started", key), "%s was started exactly once", key)
	}
	require.Equal(t, originBefore, shell(t, w.origin, "git", "for-each-ref"), "nothing was pushed")
	goalRef := "refs/heads/scv/goal-" + submitted.ID
	awaitRefs(t, w.source, refsBefore+"\n"+shell(t, w.source, "git", "rev-parse", goalRef)+" commit\t"+goalRef, "the owner's refs are untouched until the push, the goal branch is the one ref added and every task branch goes once merged")
	planning := func() []hostRecord { return w.hostRecordsStarting(t, goal.PromptMarker) }
	require.Len(t, planning(), 1, "one host run plans the whole goal")
	eventually.Until(t, func() bool { return len(w.hostRecordsStarting(t, handoff.PromptMarker)) == 1 }, 20*time.Second, 50*time.Millisecond, "the host is asked once to tell the owner what the finished goal delivered")
}

func (w *taskWorld) hostRecordsStarting(t *testing.T, marker string) []hostRecord {
	t.Helper()
	var out []hostRecord
	for _, rec := range w.hostRecords(t) {
		if len(rec.owner) > 0 && strings.HasPrefix(rec.owner[0], marker) {
			out = append(out, rec)
		}
	}
	return out
}

func (w *taskWorld) attemptsOfAllTasks(t *testing.T) []string {
	t.Helper()
	board, err := w.store.Board(t.Context())
	require.NoError(t, err)
	var started []string
	for _, tk := range board.Tasks {
		if tk.Attempts() > 0 {
			started = append(started, tk.ID().String())
		}
	}
	return started
}

func TestHostWalk_ARejectedPlanIsFixedInTheSameRunAndOnlyTheValidOneIsProposed(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostbadthenok")

	submitted := w.submitGoal(t)
	proposed := w.awaitGoal(t, submitted.ID, "proposed")
	host := w.onlyHostRun(t)

	require.Len(t, proposed.Plan.Items, 5)
	require.Equal(t, []string{planTool, planTool}, host.requested)
	require.True(t, slices.ContainsFunc(host.messages, func(m string) bool {
		return strings.Contains(m, "plan_propose rejected") && strings.Contains(m, "dependency cycle") && strings.Contains(m, "2 tries left")
	}), "%v", host.messages)
	require.True(t, slices.ContainsFunc(host.messages, func(m string) bool { return strings.Contains(m, "plan_propose accepted") }))
}

func TestHostWalk_ThreeRejectedPlansEndTheRunAndTheGoalSaysWhy(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostbad")

	submitted := w.submitGoal(t)
	failed := w.awaitPlanFailure(t, submitted.ID)
	host := w.onlyHostRun(t)

	require.Equal(t, "planning", failed.State)
	require.True(t, strings.HasPrefix(failed.Problem, "the host could not produce a valid plan: the plan has 1 problems"), failed.Problem)
	require.Contains(t, failed.Problem, "criteria")
	require.Equal(t, []string{planTool, planTool, planTool}, host.requested, "the engine stopped the run after the third rejected try")
	require.Empty(t, failed.Plan.Items)
	require.Empty(t, w.attemptsOfAllTasks(t))
}

func TestHostWalk_AHostThatEndsItsTurnWithoutAPlanLeavesAPlainReasonOnTheGoal(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostsilent")

	submitted := w.submitGoal(t)
	failed := w.awaitPlanFailure(t, submitted.ID)
	host := w.onlyHostRun(t)

	require.Equal(t, "the host ended its turn without proposing a plan", failed.Problem)
	require.Empty(t, host.requested)
	require.Equal(t, "planning", failed.State)
}

func TestHostWalk_AHostProcessThatDiesLeavesAPlainReasonOnTheGoalAtOnceNotATimeout(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostcrash")

	submitted := w.submitGoal(t)

	eventually.Until(t, func() bool { return w.goalView(t, submitted.ID).Problem != "" }, 30*time.Second, 50*time.Millisecond, "a dead host is reported in seconds")
	failed := w.goalView(t, submitted.ID)
	require.Equal(t, "the host process stopped before it proposed a plan", failed.Problem)
	require.Equal(t, "planning", failed.State)
}

func TestHostWalk_TheHostRunIsTheHostsRegularSessionInAutoModeWithNoPermissionBypass(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostargs")

	submitted := w.submitGoal(t)
	w.awaitPlanFailure(t, submitted.ID)
	host := w.onlyHostRun(t)

	var args []string
	require.NotEmpty(t, host.messages)
	require.NoError(t, json.Unmarshal([]byte(host.messages[0]), &args))
	for _, flag := range confinedFlags() {
		require.NotContains(t, args, flag, "planning is a regular session with the owner's tools")
	}
	mode := slices.Index(args, "--permission-mode")
	require.GreaterOrEqual(t, mode, 0)
	require.Equal(t, "auto", args[mode+1], "Erlich does not use the owner's setup, so he plans in auto mode")
	require.Contains(t, args, "--append-system-prompt-file")
	for _, arg := range args {
		require.NotContains(t, strings.ToLower(arg), "dangerously", "no permission bypass flag")
		require.NotContains(t, strings.ToLower(arg), "bypass")
		require.NotContains(t, strings.ToLower(arg), "skip-permissions")
	}
	require.Contains(t, host.tools, planTool, "the gateway gives the host plan_propose")
	require.NotContains(t, host.tools, "mcp__scv__work_submit")
}

func TestHostWalk_AHostRunHasNoTaskTokenAndNoReviewTokenSoEveryWorkAndReviewToolIsUnknownToIt(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostabuse")

	submitted := w.submitGoal(t)
	failed := w.awaitPlanFailure(t, submitted.ID)
	host := w.onlyHostRun(t)

	require.Equal(t, "the host ended its turn without proposing a plan", failed.Problem)
	for _, tool := range []string{"work_submit", "work_block", "work_note", "review_context", "review_diff", "review_verdict"} {
		i := slices.IndexFunc(host.messages, func(m string) bool { return strings.HasPrefix(m, tool+" answered:") })
		require.GreaterOrEqual(t, i, 0, tool)
		require.Contains(t, host.messages[i], "unknown tool", tool)
	}
	require.Empty(t, w.attemptsOfAllTasks(t))
}

func TestHostWalk_SendingThePlanBackPlansAgainInANewRunThatCarriesThePreviousPlanAndTheNote(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	submitted := w.submitGoal(t)
	w.awaitGoal(t, submitted.ID, "proposed")
	w.onlyHostRun(t)

	sent, err := w.b.Goal.SendBack(t.Context(), submitted.ID, "drop the docs task and fold it into delta")
	require.NoError(t, err)

	require.Equal(t, "planning", sent.State)
	w.awaitGoal(t, submitted.ID, "proposed")
	eventually.Until(t, func() bool {
		records := w.hostRecords(t)
		return len(records) == 2 && records[0].state == "ended" && records[1].state == "ended"
	}, time.Minute, 50*time.Millisecond)
	records := w.hostRecords(t)
	second := slices.IndexFunc(records, func(r hostRecord) bool {
		return slices.ContainsFunc(r.owner, func(m string) bool { return strings.Contains(m, "drop the docs task and fold it into delta") })
	})
	require.GreaterOrEqual(t, second, 0, "one of the two runs was given the note")
	prompt := strings.Join(records[second].owner, "\n")
	require.Contains(t, prompt, "Document the modules", "the previous plan is in the prompt")
	require.Contains(t, prompt, "[scv-host]")
	for _, r := range records {
		require.Equal(t, []string{planTool}, r.requested)
		require.Contains(t, r.tools, planTool)
	}
}

func TestHostWalk_CancellingAGoalStopsItsTasksAndTheirRunsAndLeavesNothingActive(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	submitted := w.submitGoal(t)
	proposed := w.awaitGoal(t, submitted.ID, "proposed")
	approved, err := w.b.Goal.Approve(t.Context(), proposed.ID)
	require.NoError(t, err)
	f := w.floorOf(approved)
	alpha := f.awaitLive(t, "alpha")

	cancelled, err := w.b.Goal.Cancel(t.Context(), submitted.ID)

	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelled.State)
	for _, p := range cancelled.Tasks {
		require.Equal(t, "cancelled", p.State, p.Key)
	}
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), alpha.Run, 0, 1)
		return err == nil && detail.Run.State == "ended"
	}, time.Minute, 50*time.Millisecond, "the run of the active task was stopped")
	eventually.Never(t, func() bool { return f.get(t, "beta").State != "cancelled" || f.get(t, "alpha").State != "cancelled" }, 2*time.Second, 100*time.Millisecond, "the scheduler starts nothing of a cancelled goal")
	require.Equal(t, "cancelled", w.goalView(t, submitted.ID).State, "the integrator does not mark a cancelled goal ready")
}

func TestHostWalk_AnEngineThatRestartsPlansAGoalThatWasLeftPlanning(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	projectID, err := domain.ParseProjectID(w.project)
	require.NoError(t, err)
	project, err := w.store.GetProject(t.Context(), projectID)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	rootBase, err := w.b.Git.BaseCommit(t.Context(), project.Home().Repository(), branch)
	require.NoError(t, err)
	id := domain.GoalID(newUUID(t))
	brief, _ := domain.ParseBrief(hostBrief)
	left, events := domain.SubmitGoal(id, projectID, brief, []domain.RootCommit{{Root: project.Home().ID(), Commit: rootBase}}, time.Now())
	require.NoError(t, w.store.SaveGoal(t.Context(), left, events...))
	require.Equal(t, "planning", w.goalView(t, id.String()).State)

	w.restart(t)

	proposed := w.awaitGoal(t, id.String(), "proposed")
	require.Len(t, proposed.Plan.Items, 5)
	w.onlyHostRun(t)
}

func TestHostWalk_AHostRunACrashLeftBehindIsEndedAtTheNextStartSoNothingOffersToResumeItAndItsCopyIsGone(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostsleep")
	submitted := w.submitGoal(t)
	var old hostRecord
	eventually.Until(t, func() bool {
		records := w.hostRecords(t)
		if len(records) == 1 && records[0].state == "live" {
			old = records[0]
			return true
		}
		return false
	}, time.Minute, 50*time.Millisecond, "the host's run goes live")
	require.Contains(t, old.tools, planTool)

	w.restart(t)
	var fresh hostRecord
	eventually.Until(t, func() bool {
		for _, r := range w.hostRecords(t) {
			if r.id != old.id && r.state == "live" {
				fresh = r
				return true
			}
		}
		return false
	}, time.Minute, 50*time.Millisecond, "the restarted engine plans the goal again in a new run")
	require.NoError(t, w.b.Run.Stop(t.Context(), fresh.id))
	w.awaitPlanFailure(t, submitted.ID)
	left, err := w.store.GetRun(t.Context(), domain.RunID(old.id))
	require.NoError(t, err)
	crashed := left.Snapshot()
	crashed.State, crashed.EndedAs = domain.RunStateLive, ""
	forged, err := domain.RestoreRun(crashed)
	require.NoError(t, err)
	require.NoError(t, w.store.SaveRun(t.Context(), forged))

	w.restart(t)

	left, err = w.store.GetRun(t.Context(), domain.RunID(old.id))
	require.NoError(t, err)
	require.Equal(t, domain.RunStateEnded, left.State(), "the engine that starts after a crash ends the planning run the crash left, so no Resume is offered for it")
	_, err = w.b.Run.Resume(t.Context(), old.id)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.NoDirExists(t, old.workspace, "the copy it planned in is gone")
	for _, r := range w.hostRecords(t) {
		if r.id == old.id {
			require.Empty(t, r.requested)
		}
	}
}
