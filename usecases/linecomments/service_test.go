package linecomments_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/linecomments"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	handedIn = "1111111111111111111111111111111111111111"
	tree     = "2222222222222222222222222222222222222222"
	taskID   = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	goalID   = "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	pull     = "https://github.com/o/r/pull/7"
)

type world struct {
	task      domain.Task
	board     task.Snapshot
	diff      string
	submitted []string
}

func (w *world) GetTask(context.Context, domain.TaskID) (domain.Task, error) { return w.task, nil }
func (w *world) GetGoal(context.Context, domain.GoalID) (domain.Goal, error) {
	return domain.Goal{}, nil
}
func (w *world) Board(context.Context) (task.Snapshot, error) { return w.board, nil }

func (w *world) Review(context.Context, string) (task.ReviewView, error) {
	return task.ReviewView{Commit: handedIn, Text: w.diff, Truncated: true}, nil
}

func (w *world) SendBack(context.Context, domain.TaskID, string, []domain.LineComment) error {
	return nil
}

type goals struct {
	w *world
	t *testing.T
}

func (g goals) Amend(context.Context, string, domain.AmendmentInput) (goal.GoalView, error) {
	return goal.GoalView{}, nil
}

func (g goals) SubmitOnPullRequest(_ context.Context, address, brief string) (goal.GoalView, error) {
	g.w.submitted = append(g.w.submitted, brief)
	id, err := domain.ParseGoalID(goalID)
	require.NoError(g.t, err)
	project, err := domain.ParseProjectID(taskID)
	require.NoError(g.t, err)
	base, err := domain.ParseGitHash(handedIn)
	require.NoError(g.t, err)
	opened, err := domain.RestoreGoal(domain.GoalSnapshot{ID: id, ProjectID: project, Brief: brief, PullAddress: address, PullBranch: "feature", PullRoot: "repo", State: domain.GoalStatePlanning, RootBases: []domain.RootCommit{{Root: "repo", Commit: base}}})
	require.NoError(g.t, err)
	g.w.board.Goals = append(g.w.board.Goals, opened)
	return goal.GoalView{ID: goalID}, nil
}

func finished(t *testing.T) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(taskID)
	require.NoError(t, err)
	project, err := domain.ParseProjectID(taskID)
	require.NoError(t, err)
	subject, err := domain.ParseSubject(handedIn, tree)
	require.NoError(t, err)
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}})
	require.NoError(t, err)
	landing, err := domain.ParseLanding(id.Branch(), true, pull, "")
	require.NoError(t, err)
	out, err := domain.RestoreTask(domain.TaskSnapshot{
		ID: id, ProjectID: project, State: domain.TaskStateDone, Persona: "jared", Attempts: 1,
		Pin: domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: subject.Commit()}}), Delivery: delivery,
		Checklist: []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "done"}},
		Landings:  []domain.RootLanding{{Root: "repo", Landing: landing}},
		Contract:  domain.ContractRecord{Title: "Add the limit", Objective: "limit it", Criteria: []string{"it limits"}},
	})
	require.NoError(t, err)
	return out
}

func newWorld(t *testing.T) (*world, *linecomments.Service) {
	t.Helper()
	w := &world{task: finished(t), diff: "--- a/x.go\n+++ b/x.go\n@@ -1 +1 @@\n-old\n+new\n"}
	return w, linecomments.New(w, w, w, goals{w, t})
}

func comment(line int, side, quote string) linecomments.Input {
	return linecomments.Input{TaskID: taskID, Commit: handedIn, Comments: []domain.LineComment{{Path: "x.go", Side: side, Line: line, Quote: quote, Text: "Keep it"}}}
}

func TestSend_WorkInAPullRequestOpensOneGoalOnItWithTheCommentsAsTheBrief(t *testing.T) {
	w, svc := newWorld(t)

	first, err := svc.Send(t.Context(), comment(1, "old", "old"))
	require.NoError(t, err)
	again, err := svc.Send(t.Context(), comment(1, "old", "old"))
	require.NoError(t, err)

	require.Equal(t, domain.CommentsToPullRequest, first.Outcome)
	require.Equal(t, goalID, first.GoalID.String())
	require.Equal(t, first, again)
	require.Len(t, w.submitted, 1)
	require.Contains(t, w.submitted[0], `"x.go" line 1 of the old file`)
	require.Contains(t, w.submitted[0], "Keep it")
}

func TestSend_ALineTheDiffDoesNotShowOrShowsOtherwiseIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		in   linecomments.Input
		want string
	}{
		"a line the cut diff stops before": {comment(40, "new", "new"), "is not in the changes of this commit"},
		"another quote":                    {comment(1, "new", "old"), "does not read as your comment quotes it"},
	} {
		w, svc := newWorld(t)

		_, err := svc.Send(t.Context(), c.in)

		require.ErrorIs(t, err, domain.ErrConflict, name)
		require.ErrorContains(t, err, c.want, name)
		require.Empty(t, w.submitted, name)
	}
}
