package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/system"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type reviewerRoster struct{}

func (reviewerRoster) Snapshot(context.Context) (roster.Snapshot, error) {
	name, _ := domain.ParseName("Gilfoyle")
	return roster.Snapshot{Personas: []domain.Persona{domain.NewPersona("gilfoyle", name, domain.RoleReviewer)}}, nil
}

type scriptedRuns struct {
	mu     sync.Mutex
	script func(req review.StartRun)
	last   review.StartRun
}

func (*scriptedRuns) CanStart(context.Context, domain.PersonaID) error { return nil }

func (r *scriptedRuns) Start(_ context.Context, req review.StartRun) error {
	r.mu.Lock()
	r.last = req
	r.mu.Unlock()
	go r.script(req)
	return nil
}

func (*scriptedRuns) Reopen(context.Context, domain.RunID, review.ResearchAgent, domain.WebAccess, bool) (run.TaskRun, error) {
	return run.TaskRun{}, nil
}

func (*scriptedRuns) Stop(context.Context, domain.RunID) error { return nil }

func (*scriptedRuns) Close(domain.RunID) {}

func (*scriptedRuns) LeftReviewer(context.Context, domain.RunID) (run.TaskRun, bool, error) {
	return run.TaskRun{}, false, nil
}

func TestGoalWalk_TheReviewerOfAGoalTaskReadsItsCommitInADetachedWorktreeAndSeesTheOtherTaskAndTheSharedFile(t *testing.T) {
	t.Parallel()
	w := newGoalWorld(t)
	first, second := w.taskID(1), w.taskID(2)
	cloneA, cloneB := w.cloneOf(first, true), w.cloneOf(second, true)
	w.start(first, cloneA)
	w.start(second, cloneB)
	w.edit(cloneA, "limit=20")
	writeFile(t, cloneA.Root, "notes.txt", "only in the first task\n")
	shell(t, cloneA.Root, "git", "add", "-A")
	shell(t, cloneA.Root, "git", "commit", "--quiet", "-m", "notes")
	w.edit(cloneB, "limit=30")
	w.submitOnly(first, cloneA)
	w.submitOnly(second, cloneB)
	current, err := w.store.GetTask(t.Context(), first)
	require.NoError(t, err)
	var gotBrief review.Brief
	var seenConfig, seenNotes string
	var siblingDiff review.DiffPage
	runs := &scriptedRuns{}
	var lookHead string
	runs.script = func(req review.StartRun) {
		lookHead = strings.TrimSpace(shell(t, req.Workspace, "git", "rev-parse", "HEAD"))
		config, _ := os.ReadFile(filepath.Join(req.Workspace, "config.txt"))
		notes, _ := os.ReadFile(filepath.Join(req.Workspace, "notes.txt"))
		seenConfig, seenNotes = strings.TrimSpace(string(config)), strings.TrimSpace(string(notes))
		var err error
		gotBrief, err = req.Agent.Brief(context.Background(), req.RunID)
		require.NoError(t, err)
		siblingDiff, err = req.Agent.Diff(context.Background(), req.RunID, review.DiffQuery{Task: second.String()})
		require.NoError(t, err)
		evidence := []domain.CitationInput{{Path: "config.txt", Line: 1, Quote: "limit=20"}}
		var categories []domain.CategoryInput
		for _, c := range []string{"correctness", "tests", "scope", "conflicts"} {
			categories = append(categories, domain.CategoryInput{Category: c, Result: "pass", Evidence: evidence})
		}
		_, err = req.Agent.Verdict(context.Background(), req.RunID, domain.VerdictInput{Reasoning: "checked it", Verdict: "approved", Categories: categories})
		require.NoError(t, err)
	}
	reviews := review.New(reviewerRoster{}, runs, w.git, system.New()).WithTasks(w.store)
	gate := w.reviewGate()

	got, err := reviews.Review(t.Context(), review.Request{Task: current, Gate: gate, Subject: current.Submitted(), Repository: w.project.Home().Repository(), Goal: w.goalNow(t)})

	require.NoError(t, err)
	require.Equal(t, domain.ReviewApproved, got.Verdict())
	require.Equal(t, "limit=20", seenConfig, "the reviewer's folder holds the submitted commit")
	require.Equal(t, current.Submitted().Commit().String(), lookHead)
	require.Equal(t, w.project.Home().Repository().Look(review.LookPrefix+first.String()+"-"+current.Submitted().Commit().String()), runs.last.Workspace)
	require.Equal(t, "only in the first task", seenNotes)
	require.Equal(t, "Raise the limit everywhere", gotBrief.Goal)
	require.Len(t, gotBrief.Siblings, 1)
	require.Equal(t, second.String(), gotBrief.Siblings[0].Task)
	require.Equal(t, []string{"config.txt"}, gotBrief.Siblings[0].Changed)
	require.Equal(t, []review.Overlap{{Path: "config.txt", Tasks: []string{second.String()}}}, gotBrief.Overlaps, "notes.txt is only in this task")
	require.Contains(t, siblingDiff.Text, "+limit=30")
	require.NoDirExists(t, runs.last.Workspace, "the reviewer's worktree is gone when the review is over")
	require.NotContains(t, shell(t, w.source, "git", "worktree", "list"), runs.last.Workspace)
}

func (w *goalWorld) reviewGate() domain.Gate {
	gates := w.profile.Gates()
	return gates[len(gates)-1]
}

func (w *goalWorld) submitOnly(id domain.TaskID, clone worktree) {
	w.t.Helper()
	head, err := w.git.Head(w.t.Context(), clone.Root, id.Branch())
	require.NoError(w.t, err)
	current, err := w.store.GetTask(w.t.Context(), id)
	require.NoError(w.t, err)
	_, err = w.store.UpdateTask(w.t.Context(), id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Submit(current.Run(), head, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "config.txt"}}, time.Now())
	})
	require.NoError(w.t, err)
}

func (*scriptedRuns) FreshSubagents(context.Context, domain.PersonaID) bool { return true }
