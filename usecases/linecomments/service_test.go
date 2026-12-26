package linecomments_test

import (
	"cmp"
	"context"
	"strings"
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
	commit    string
	submitted []string
}

func (w *world) GetTask(context.Context, domain.TaskID) (domain.Task, error) { return w.task, nil }
func (w *world) GetGoal(context.Context, domain.GoalID) (domain.Goal, error) {
	return domain.Goal{}, nil
}
func (w *world) Board(context.Context) (task.Snapshot, error) { return w.board, nil }

func (w *world) Review(context.Context, string) (task.ReviewView, error) {
	return task.ReviewView{Commit: cmp.Or(w.commit, handedIn), Text: w.diff, Truncated: true}, nil
}

func (w *world) SetReview(context.Context, task.SetReviewInput) (task.TaskView, error) {
	return task.TaskView{}, nil
}

func (w *world) Hold(domain.TaskID) (func(), bool) { return func() {}, true }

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
	opened, err := domain.RestoreGoal(domain.GoalSnapshot{ID: id, ProjectID: project, Brief: brief, PullAddress: address, PullBranch: "feature", PullRoot: domain.RootID(rootOf(address)), State: domain.GoalStatePlanning, RootBases: []domain.RootCommit{{Root: "repo", Commit: base}, {Root: "web", Commit: base}}})
	require.NoError(g.t, err)
	g.w.board.Goals = append(g.w.board.Goals, opened)
	return goal.GoalView{ID: goalID}, nil
}

func (g goals) Submit(ctx context.Context, _, brief string) (goal.GoalView, error) {
	g.w.submitted = append(g.w.submitted, brief)
	return goal.GoalView{ID: goalID}, nil
}

type mergedPull struct{}

func (mergedPull) Merged(address string) bool { return address == pull }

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
	return w, linecomments.New(w, w, w, goals{w, t}).WithPushes(w)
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

func TestSend_WorkWhosePullRequestIsMergedOpensANewGoal(t *testing.T) {
	w, svc := newWorld(t)
	svc.WithPullStates(mergedPull{})

	sent, err := svc.Send(t.Context(), comment(1, "old", "old"))

	require.NoError(t, err)
	require.Equal(t, domain.CommentsToNewGoal, sent.Outcome)
	require.Equal(t, goalID, sent.GoalID.String())
	require.Len(t, w.submitted, 1)
	require.Contains(t, w.submitted[0], `the finished task "Add the limit"`)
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

func withTwoRepositories(t *testing.T, w *world, otherPull string) {
	t.Helper()
	snap := w.task.Snapshot()
	subject := snap.Delivery.Roots()[0].Subject
	var err error
	snap.Delivery, err = domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}, {Root: "web", Subject: subject}})
	require.NoError(t, err)
	snap.Pin = domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: subject.Commit()}, {Root: "web", Commit: subject.Commit()}})
	if otherPull != "" {
		landing, err := domain.ParseLanding(snap.ID.Branch(), true, otherPull, "")
		require.NoError(t, err)
		snap.Landings = append(snap.Landings, domain.RootLanding{Root: "web", Landing: landing})
	}
	w.task, err = domain.RestoreTask(snap)
	require.NoError(t, err)
	w.diff = "--- a/repo/x.go\n+++ b/repo/x.go\n@@ -0,0 +1 @@\n+one\n--- a/web/x.go\n+++ b/web/x.go\n@@ -0,0 +1 @@\n+two\n"
}

func onBoth(w *world, paths ...string) linecomments.Input {
	in := linecomments.Input{TaskID: taskID, Commit: w.task.Submitted().Commit().String()}
	for _, path := range paths {
		quote := "one"
		if strings.HasPrefix(path, "web/") {
			quote = "two"
		}
		in.Comments = append(in.Comments, domain.LineComment{Path: path, Side: "new", Line: 1, Quote: quote, Text: "Keep it"})
	}
	return in
}

func TestSend_WithSeveralRepositoriesTheRootOfTheFileNamesThePullRequest(t *testing.T) {
	const webPull = "https://github.com/o/web/pull/2"
	for name, c := range map[string]struct {
		otherPull string
		paths     []string
		want      string
	}{
		"one with a pull request":    {webPull, []string{"web/x.go"}, ""},
		"one without":                {"", []string{"web/x.go"}, "there is no pull request for \"web/x.go\" line 1"},
		"two pull requests together": {webPull, []string{"repo/x.go", "web/x.go"}, "these comments are on two pull requests"},
	} {
		w, svc := newWorld(t)
		withTwoRepositories(t, w, c.otherPull)
		w.commit = w.task.Submitted().Commit().String()

		_, err := svc.Send(t.Context(), onBoth(w, c.paths...))

		if c.want == "" {
			require.NoError(t, err, name)
			require.Equal(t, webPull, w.board.Goals[0].PullTarget().Address(), name)
			continue
		}
		require.ErrorContains(t, err, c.want, name)
		require.Empty(t, w.submitted, name)
	}
}

func rootOf(address string) string {
	if strings.Contains(address, "/o/web/") {
		return "web"
	}
	return "repo"
}
