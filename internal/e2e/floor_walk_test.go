package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
)

const recordingGH = `#!/bin/sh
case "$1 $2" in
"pr list") exit 0 ;;
"pr create") cat > "$(dirname "$0")/pr-body.md"; echo "https://github.com/acme/demo/pull/7" ;;
*) exit 1 ;;
esac
`

type step struct {
	seq uint64
	ev  domain.Event
}

type timeline struct {
	steps []step
	keys  map[domain.TaskID]string
	goal  domain.GoalID
}

func (w *taskWorld) timelineOf(t *testing.T, goalID string, tasks map[string]string) timeline {
	t.Helper()
	tl := timeline{keys: map[domain.TaskID]string{}, goal: domain.GoalID(goalID)}
	for key, id := range tasks {
		tl.keys[domain.TaskID(id)] = key
	}
	entries, err := w.store.After(t.Context(), 0, 1000000)
	require.NoError(t, err)
	for _, e := range entries {
		tl.steps = append(tl.steps, step{seq: e.Seq, ev: e.Event})
	}
	return tl
}

func (tl timeline) givenBack() map[domain.RunID]bool {
	out := map[domain.RunID]bool{}
	for _, s := range tl.steps {
		if ev, ok := s.ev.(domain.TaskReleased); ok && ev.Reason == domain.ReleaseRunNotStarted {
			out[ev.RunID] = true
		}
	}
	return out
}

func (tl timeline) startSteps(key string) []step {
	given := tl.givenBack()
	var out []step
	for _, s := range tl.steps {
		if ev, ok := s.ev.(domain.TaskStarted); ok && tl.keys[ev.TaskID] == key && !given[ev.RunID] {
			out = append(out, s)
		}
	}
	return out
}

func (tl timeline) started(key string) []domain.TaskStarted {
	var out []domain.TaskStarted
	for _, s := range tl.startSteps(key) {
		out = append(out, s.ev.(domain.TaskStarted))
	}
	return out
}

func (tl timeline) startedSeq(key string, attempt int) uint64 {
	for _, s := range tl.startSteps(key) {
		if s.ev.(domain.TaskStarted).Attempt == attempt {
			return s.seq
		}
	}
	return 0
}

func (tl timeline) mergedSeq(key string) uint64 {
	for _, s := range tl.steps {
		if ev, ok := s.ev.(domain.TaskMerged); ok && tl.keys[ev.TaskID] == key {
			return s.seq
		}
	}
	return 0
}

func (tl timeline) merged(key string) domain.TaskMerged {
	for _, s := range tl.steps {
		if ev, ok := s.ev.(domain.TaskMerged); ok && tl.keys[ev.TaskID] == key {
			return ev
		}
	}
	return domain.TaskMerged{}
}

func (tl timeline) submissions(key string) []step {
	var out []step
	for _, s := range tl.steps {
		if ev, ok := s.ev.(domain.TaskSubmitted); ok && tl.keys[ev.TaskID] == key {
			out = append(out, s)
		}
	}
	return out
}

func (tl timeline) mergeFailures() []step {
	var out []step
	for _, s := range tl.steps {
		if _, ok := s.ev.(domain.TaskMergeFailed); ok {
			out = append(out, s)
		}
	}
	return out
}

func (tl timeline) runSpan(t *testing.T, runID domain.RunID) (time.Time, time.Time) {
	t.Helper()
	var from, to time.Time
	for _, s := range tl.steps {
		switch ev := s.ev.(type) {
		case domain.RunStarted:
			if ev.RunID == runID {
				from = ev.At
			}
		case domain.RunEnded:
			if ev.RunID == runID {
				to = ev.At
			}
		}
	}
	require.False(t, from.IsZero() || to.IsZero(), "the run %s started and ended", runID)
	return from, to
}

func (tl timeline) goalEvent(name string) (uint64, int) {
	var seq uint64
	var n int
	for _, s := range tl.steps {
		if id, ok := domain.GoalOf(s.ev); ok && id == tl.goal && s.ev.EventName() == name {
			seq = s.seq
			n++
		}
	}
	return seq, n
}

var fortyHex = regexp.MustCompile(`\b[0-9a-f]{40}\b`)

func TestFloorWalk_TheM2DemoGoalRunsFromOneSentenceToOneBranchOnTheRemoteWithEveryReceiptInThePullRequest(t *testing.T) {
	t.Parallel()
	ghDir := t.TempDir()
	writeFile(t, ghDir, "gh", recordingGH)
	require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh"), 0o755))

	barrier := t.TempDir()
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=floordemo", "SCV_FAKE_BARRIER="+barrier+",3", "SCV_FAKE_HANDINS="+t.TempDir()+",3", "PATH="+ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	a := serveAPI(t, w)
	shell(t, w.source, "git", "config", "remote.origin.url", "https://github.com/acme/demo.git")
	shell(t, w.source, "git", "config", "url."+w.origin+".pushInsteadOf", "https://github.com/acme/demo.git")
	ownerTree, ownerHead, ownerIndex := ownerState(t, w.source)
	ownerRefs := shell(t, w.source, "git", "for-each-ref")
	require.Empty(t, shell(t, w.origin, "git", "for-each-ref"))

	submitted := a.submit(w)
	proposed := a.awaitGoal(submitted.ID, "proposed")
	require.Equal(t, hostPlanKeys, planKeys(proposed.Goal), "step 2: the host proposed the five tasks")
	require.Empty(t, proposed.Goal.Tasks, "the host created no task")
	board, err := w.store.Board(t.Context())
	require.NoError(t, err)
	for _, tk := range board.Tasks {
		require.NotEqual(t, domain.GoalID(submitted.ID), tk.GoalID(), "no task of this goal is on the board before the approval: %s", tk.Contract().Title())
	}
	runs, err := w.store.Runs(t.Context())
	require.NoError(t, err)
	require.Len(t, runs.Runs, 1, "the host's run is the only run before the approval")
	hostRuns := w.hostRecords(t)
	require.Len(t, hostRuns, 1)
	require.Equal(t, []string{planTool}, hostRuns[0].requested, "the host's only tool call was plan_propose")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))

	ready := a.awaitGoal(submitted.ID, "ready_to_ship")
	require.Equal(t, 5, ready.Goal.Merged)
	goalRef := "refs/heads/" + submitted.Branch
	goalTip := shell(t, w.source, "git", "rev-parse", goalRef)
	awaitRefs(t, w.source, ownerRefs+"\n"+goalTip+" commit\t"+goalRef, "step 7: the owner's refs are untouched before the ship, the goal branch is the one ref added and every task branch goes once merged")
	tree, head, index := ownerState(t, w.source)
	require.Equal(t, ownerTree, tree, "the owner's working tree is byte for byte what it was")
	require.Equal(t, ownerHead, head)
	require.Equal(t, ownerIndex, index)
	require.Empty(t, shell(t, w.origin, "git", "for-each-ref"), "nothing is on the remote before the ship")

	ids := map[string]string{}
	for _, tk := range ready.Goal.Tasks {
		ids[tk.Key] = tk.TaskID
	}
	tl := w.timelineOf(t, submitted.ID, ids)
	integration := repositoryOfGoal(t, w.store, domain.GoalID(submitted.ID))

	t.Run("step 4: three independent tasks overlap on three builders", func(t *testing.T) {
		var personas []domain.PersonaID
		var begins, ends []time.Time
		for _, key := range []string{"alpha", "beta", "gamma"} {
			first := tl.started(key)[0]
			personas = append(personas, first.PersonaID)
			from, to := tl.runSpan(t, first.RunID)
			begins, ends = append(begins, from), append(ends, to)
		}
		require.Len(t, slices.Compact(slices.Sorted(slices.Values(personas))), 3, "three different builders")
		latestStart := slices.MaxFunc(begins, time.Time.Compare)
		earliestEnd := slices.MinFunc(ends, time.Time.Compare)
		require.Less(t, latestStart.UnixNano(), earliestEnd.UnixNano(), "the three runs were alive at the same moment")
	})

	t.Run("step 4: the dependent task starts after both of its dependencies are merged, from a tip that holds their files", func(t *testing.T) {
		deltaStart := tl.startedSeq("delta", 1)
		require.Greater(t, deltaStart, tl.mergedSeq("alpha"))
		require.Greater(t, deltaStart, tl.mergedSeq("beta"))
		base := tl.started("delta")[0].Bases[0].Commit.String()
		files := shell(t, integration, "git", "ls-tree", "-r", "--name-only", base)
		require.Contains(t, files, "alpha.txt")
		require.Contains(t, files, "beta.txt")
		for _, key := range []string{"alpha", "beta"} {
			shell(t, integration, "git", "merge-base", "--is-ancestor", tl.merged(key).Commit, base)
		}
		require.Greater(t, tl.startedSeq("docs", 1), tl.mergedSeq("delta"), "the docs task waits for delta")
		require.Contains(t, shell(t, integration, "git", "ls-tree", "-r", "--name-only", tl.started("docs")[0].Bases[0].Commit.String()), "delta.txt")
	})

	t.Run("step 5: the seeded bug is caught, and the finding reaches the builder's next prompt", func(t *testing.T) {
		starts := tl.started("beta")
		require.Len(t, starts, 2, "beta was built twice")
		require.Equal(t, starts[0].PersonaID, starts[1].PersonaID, "the same builder fixes it")
		first, _ := w.runTexts(t, starts[0].RunID.String())
		second, _ := w.runTexts(t, starts[1].RunID.String())
		require.False(t, hasText(first, "the comparison is off by one"))
		require.True(t, hasText(second, "the comparison is off by one"), "the finding is in the second prompt")
		require.True(t, hasText(second, "beta.txt:1"), "with its place")
		var verdicts []string
		for _, r := range a.taskPage(ids["beta"]).Receipts {
			if r.Review != nil {
				verdicts = append(verdicts, r.Review.Verdict)
			}
		}
		require.ElementsMatch(t, []string{"changes_requested", "approved"}, verdicts)
		require.Greater(t, tl.mergedSeq("beta"), tl.submissions("beta")[1].seq, "beta merged only after the fix was submitted")
	})

	t.Run("step 6: the seeded conflict is sent back with the report, the builder merges the tip and resubmits", func(t *testing.T) {
		failures := tl.mergeFailures()
		require.Len(t, failures, 1, "exactly one of the two tasks that wrote shared.txt conflicted")
		failed := failures[0].ev.(domain.TaskMergeFailed)
		key := tl.keys[failed.TaskID]
		require.Contains(t, []string{"alpha", "gamma"}, key)
		require.Contains(t, failed.Report, "shared.txt")
		require.Contains(t, failed.Report, "git merge "+failed.Base)
		require.Regexp(t, fortyHex, failed.Base)
		starts := tl.started(key)
		require.Len(t, starts, 2)
		second, _ := w.runTexts(t, starts[1].RunID.String())
		require.True(t, hasText(second, "git merge "+failed.Base), "the second prompt carries the report with the tip's hash")
		subs := tl.submissions(key)
		require.Len(t, subs, 2)
		resubmitted := subs[1].ev.(domain.TaskSubmitted).Commit
		shell(t, integration, "git", "merge-base", "--is-ancestor", failed.Base, resubmitted)
		require.Greater(t, tl.mergedSeq(key), subs[1].seq)
		require.Equal(t, "both sides kept", shell(t, integration, "git", "show", "refs/heads/"+submitted.Branch+":shared.txt"))
	})

	t.Run("step 7: the goal is ready only after the last task merged, and it asks once", func(t *testing.T) {
		readySeq, n := tl.goalEvent("goal.ready")
		require.Equal(t, 1, n)
		for _, key := range hostPlanKeys {
			require.Less(t, tl.mergedSeq(key), readySeq, "%s merged before the goal was ready", key)
		}
		for key, builds := range map[string]int{"alpha": 1, "gamma": 1, "delta": 1, "docs": 1} {
			if tl.keys[tl.mergeFailures()[0].ev.(domain.TaskMergeFailed).TaskID] == key {
				builds++
			}
			require.Len(t, tl.started(key), builds, "%s was built %d times", key, builds)
		}
	})

	var shipped struct {
		Result struct {
			Goal struct {
				State    string `json:"state"`
				Landings []struct {
					PullRequest string `json:"pull_request"`
				} `json:"landings"`
			} `json:"goal"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID)), &shipped))
	require.Equal(t, "shipped", shipped.Result.Goal.State)
	require.Len(t, shipped.Result.Goal.Landings, 1)
	require.Equal(t, "https://github.com/acme/demo/pull/7", shipped.Result.Goal.Landings[0].PullRequest)

	branch := "refs/heads/" + submitted.Branch
	pushed := strings.Fields(shell(t, w.origin, "git", "for-each-ref", "--format=%(refname) %(objectname)"))
	require.Equal(t, []string{branch, shell(t, integration, "git", "rev-parse", branch)}, pushed, "one branch was pushed, at the goal tip, and nothing else")
	require.Equal(t, ownerRefs+"\n"+goalTip+" commit\t"+goalRef+"\n"+goalTip+" commit\trefs/remotes/origin/"+submitted.Branch, shell(t, w.source, "git", "for-each-ref"), "the ship added only the remote-tracking ref that git push updates")
	require.Equal(t, goalTip, pushed[1], "the pushed commit is the goal tip the owner saw")

	body, err := os.ReadFile(filepath.Join(ghDir, "pr-body.md"))
	require.NoError(t, err)
	checkPullRequestBody(t, w, string(body), submitted.ID, ids)
}

func planKeys(g apiGoal) []string {
	var keys []string
	for _, item := range g.Plan.Items {
		keys = append(keys, item.Key)
	}
	return keys
}

func checkPullRequestBody(t *testing.T, w *taskWorld, body, goalID string, ids map[string]string) {
	t.Helper()
	goalValue, err := w.store.GetGoal(t.Context(), domain.GoalID(goalID))
	require.NoError(t, err)
	require.Contains(t, body, "Merged into "+goalValue.Branch().String())
	sections := strings.Split(body, "\nTask ")[1:]
	require.Len(t, sections, 5, "one section per task")
	for key, id := range ids {
		taskID, err := domain.ParseTaskID(id)
		require.NoError(t, err)
		tk, err := w.store.GetTask(t.Context(), taskID)
		require.NoError(t, err)
		section := slices.IndexFunc(sections, func(s string) bool { return strings.Contains(s, tk.Contract().Title().String()) })
		require.GreaterOrEqual(t, section, 0, "%s has a section", key)
		text := sections[section]
		require.Contains(t, text, "Checks on "+tk.Submitted().Commit().String()[:12], key)
		require.Contains(t, text, "- guard: pass", key)
		require.Contains(t, text, "- checklist: pass", key)
		require.Contains(t, text, "- review: pass", key)
		require.Contains(t, text, "Merged into "+goalValue.Branch().String(), key)
	}
	var tasks []domain.Task
	receipts := map[domain.TaskID][]domain.Receipt{}
	for _, id := range goalValue.Tasks() {
		tk, err := w.store.GetTask(t.Context(), id)
		require.NoError(t, err)
		tasks = append(tasks, tk)
		receipts[id], err = w.store.Receipts(t.Context(), id)
		require.NoError(t, err)
	}
	require.Equal(t, land.BuildGoalBody(goalValue, tasks, receipts, land.NamesOf(t.Context(), w.store)), body, "the body the lander was given is the one the engine builds from the receipts")
}
