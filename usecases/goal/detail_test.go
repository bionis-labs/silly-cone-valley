package goal_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type fakeWaiter struct {
	reasons map[domain.TaskID]schedule.Reason
}

func (f fakeWaiter) Reasons(context.Context) map[domain.TaskID]schedule.Reason { return f.reasons }

type fakeChanges struct {
	files []domain.FileChange
	err   error
	asked int
}

func (f *fakeChanges) GoalChanges(context.Context, domain.Goal) ([]domain.FileChange, error) {
	f.asked++
	return f.files, f.err
}

func subjectOf(n int) domain.Subject {
	s, err := domain.ParseSubject(fmt.Sprintf("%040x", n), fmt.Sprintf("%040x", n+1000))
	if err != nil {
		panic(err)
	}
	return s
}

func (r *rig) setTask(t *testing.T, id string, change func(*domain.TaskSnapshot), events ...domain.Event) domain.Task {
	t.Helper()
	taskID, _ := domain.ParseTaskID(id)
	current, err := r.store.GetTask(t.Context(), taskID)
	require.NoError(t, err)
	snap := current.Snapshot()
	change(&snap)
	restored, err := domain.RestoreTask(snap)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), restored, events...))
	return restored
}

func (r *rig) submittedAs(t *testing.T, id string, state domain.TaskState, commit int) domain.Task {
	t.Helper()
	taskID, _ := domain.ParseTaskID(id)
	submitted := domain.TaskSubmitted{TaskID: taskID, Commit: subjectOf(commit).Commit().String(), Tree: subjectOf(commit).Tree().String(), At: at}
	return r.setTask(t, id, func(s *domain.TaskSnapshot) {
		s.State, s.Attempts, s.Persona = state, 1, "dinesh"
		s.Pin = domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(1)}})
		s.Delivery, _ = domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subjectOf(commit)}})
		for _, c := range s.Contract.Criteria {
			s.Checklist = append(s.Checklist, domain.ChecklistEntry{Criterion: "a" + fmt.Sprint(len(s.Checklist)+1), Met: true, Evidence: c})
		}
	}, submitted)
}

func (r *rig) receipt(t *testing.T, id, gate string, commit int, ended time.Duration) {
	t.Helper()
	r.receiptIn(t, id, "", gate, commit, ended)
}

func (r *rig) receiptIn(t *testing.T, id string, root domain.RootID, gate string, commit int, ended time.Duration) {
	t.Helper()
	taskID, _ := domain.ParseTaskID(id)
	gateID, _ := domain.ParseGateID(gate)
	receipt, err := domain.NewReceipt(taskID, gateID, subjectOf(commit), domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "ok"}}, at, at.Add(ended))
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), receipt.In(root)))
}

func (r *rig) reviewReceipt(t *testing.T, id string, commit int, approved bool) {
	t.Helper()
	taskID, _ := domain.ParseTaskID(id)
	gateID, _ := domain.ParseGateID("review")
	input := domain.VerdictInput{Verdict: "approved", Categories: []domain.CategoryInput{
		{Category: "correctness", Result: "pass", Evidence: []domain.CitationInput{{Path: "a.txt", Line: 1, Quote: "x"}}},
		{Category: "tests", Result: "pass", Evidence: []domain.CitationInput{{Path: "a.txt", Line: 1, Quote: "x"}}},
		{Category: "scope", Result: "pass", Evidence: []domain.CitationInput{{Path: "a.txt", Line: 1, Quote: "x"}}},
		{Category: "conflicts", Result: "pass", Evidence: []domain.CitationInput{{Path: "a.txt", Line: 1, Quote: "x"}}},
	}}
	if !approved {
		input = domain.VerdictInput{Verdict: "changes_requested", Findings: []domain.FindingInput{
			{Severity: "major", Category: "correctness", Path: "a.txt", Line: 1, Text: "off by one", Fix: "use <="},
			{Severity: "minor", Category: "tests", Text: "no place"},
		}}
	}
	review, err := domain.ParseVerdict(input, []string{"correctness", "tests", "scope", "conflicts"})
	require.NoError(t, err)
	receipt, err := domain.NewReviewReceipt(taskID, gateID, subjectOf(commit), review, at, at.Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), receipt))
}

func (r *rig) runningGoal(t *testing.T) goal.GoalView {
	t.Helper()
	view := r.proposed(t)
	approved, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	return approved
}

func TestDetail_ShowsEachTaskWithItsDependenciesSizeWaitingReasonMergeReportStallAndTheLatestReviewSummary(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)
	a, b, c := approved.Tasks[0].Task, approved.Tasks[1].Task, approved.Tasks[2].Task
	r.submittedAs(t, a, domain.TaskStateVerifying, 11)
	r.reviewReceipt(t, a, 11, false)
	r.setTask(t, b, func(s *domain.TaskSnapshot) { s.Merge = "conflicts in a.txt" })
	cID, _ := domain.ParseTaskID(c)
	bID, _ := domain.ParseTaskID(b)
	r.svc.WithWaiting(fakeWaiter{reasons: map[domain.TaskID]schedule.Reason{cID: {Text: "waiting for Task a and 1 more"}, bID: {Text: "no idle builder", NeedsYou: true}}})

	detail, err := r.svc.Detail(t.Context(), approved.ID)

	require.NoError(t, err)
	require.Len(t, detail.Tasks, 3)
	first, second, third := detail.Tasks[0], detail.Tasks[1], detail.Tasks[2]
	require.Equal(t, "a", first.Key)
	require.Equal(t, "verifying", first.State)
	require.Equal(t, &goal.ReviewSummary{Verdict: "changes_requested", Findings: 1, Dropped: 1}, first.Review)
	require.Equal(t, "S", first.Size)
	require.Equal(t, "builder", first.Role)
	require.Equal(t, "no idle builder", second.Waiting)
	require.True(t, second.NeedsYou)
	require.False(t, third.NeedsYou)
	require.False(t, first.NeedsYou)
	require.Equal(t, "conflicts in a.txt", second.Merge)
	require.Equal(t, "waiting for Task a and 1 more", third.Waiting)
	require.ElementsMatch(t, []string{a, b}, third.Deps)
	require.Empty(t, first.Deps)
	require.Nil(t, second.Review)
	require.Nil(t, detail.Ship, "only a goal that is ready to ship has a ship card")
	require.Equal(t, 3, detail.Goal.Total)
}

func TestDetail_ARunningGoalWithNoSchedulerStillShowsItsTasksWithNoWaitingReason(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)

	detail, err := r.svc.Detail(t.Context(), approved.ID)

	require.NoError(t, err)
	for _, entry := range detail.Tasks {
		require.Empty(t, entry.Waiting)
	}
	_, err = r.svc.Detail(t.Context(), "00000000-0000-4000-8000-0000000000ff")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.Detail(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func (r *rig) readyToShip(t *testing.T, approved goal.GoalView) {
	t.Helper()
	for i, entry := range approved.Tasks {
		commit := 20 + i
		r.submittedAs(t, entry.Task, domain.TaskStateDone, commit)
		r.receipt(t, entry.Task, "guard", commit, time.Second)
		r.reviewReceipt(t, entry.Task, commit, true)
	}
	goalID, _ := domain.ParseGoalID(approved.ID)
	_, err := r.store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Finish(slices.Repeat([]domain.GoalTaskOutcome{{State: domain.TaskStateDone}}, len(approved.Tasks)), at)
	})
	require.NoError(t, err)
}

func TestDetail_TheShipCardListsEachTasksGatesAndTheDiffOfTheGoal(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)
	r.readyToShip(t, approved)
	changes := &fakeChanges{files: []domain.FileChange{{Path: "a.txt", Kind: domain.ChangeAdded, LinesAdded: 3}, {Path: "b.txt", Kind: domain.ChangeModified, LinesAdded: 2, LinesGone: 1}}}
	r.svc.WithChanges(changes)

	detail, err := r.svc.Detail(t.Context(), approved.ID)

	require.NoError(t, err)
	require.NotNil(t, detail.Ship)
	require.Len(t, detail.Ship.Tasks, 3)
	first := detail.Ship.Tasks[0]
	require.Equal(t, "Task a", first.Title)
	require.Equal(t, subjectOf(20).Commit().String(), first.Commit)
	var own []string
	for _, rc := range first.Own {
		own = append(own, rc.Gate)
		require.Equal(t, first.Commit, rc.Commit)
	}
	require.ElementsMatch(t, []string{"guard", "review"}, own)
	require.Equal(t, &goal.DiffStats{Files: []goal.DiffFile{{Path: "a.txt", Kind: "added", Added: 3}, {Path: "b.txt", Kind: "modified", Added: 2, Removed: 1}}, Total: 2, Added: 5, Removed: 1}, detail.Ship.Diff)
	require.Empty(t, detail.Ship.DiffProblem)
}

func TestDetail_TheShipCardKeepsTheGatesOfEveryRootOfATask(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)
	r.readyToShip(t, approved)
	id := approved.Tasks[0].Task
	taskID, _ := domain.ParseTaskID(id)
	roots := []domain.RootSubject{{Root: "api", Subject: subjectOf(40)}, {Root: "web", Subject: subjectOf(41)}}
	r.setTask(t, id, func(s *domain.TaskSnapshot) {
		s.Pin = domain.NewPin([]domain.RootCommit{{Root: "api", Commit: hash(1)}, {Root: "web", Commit: hash(2)}})
		s.Delivery, _ = domain.NewDelivery(roots)
	}, domain.TaskSubmitted{TaskScope: domain.TaskScope{TaskID: taskID}, Commit: hash(42).String(), Tree: hash(43).String(), Delivery: roots, At: at})
	r.receiptIn(t, id, "api", "guard", 40, 2*time.Second)
	r.receiptIn(t, id, "web", "guard", 41, 3*time.Second)

	detail, err := r.svc.Detail(t.Context(), approved.ID)

	require.NoError(t, err)
	where := func(rs []task.ReceiptView) []string {
		var out []string
		for _, rc := range rs {
			out = append(out, rc.Root+" "+rc.Gate)
		}
		return out
	}
	first := detail.Ship.Tasks[0]
	require.ElementsMatch(t, []string{"api guard", "web guard"}, where(first.Own))
}

func TestDetail_TheShipCardNamesEveryRepositoryAnyTaskChangedEvenOnesTheLastTaskNeverHad(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)
	r.readyToShip(t, approved)
	roots := []domain.RootSubject{{Root: "api", Subject: subjectOf(40)}, {Root: "web", Subject: subjectOf(41)}}
	r.setTask(t, approved.Tasks[0].Task, func(s *domain.TaskSnapshot) {
		s.Pin = domain.NewPin([]domain.RootCommit{{Root: "api", Commit: hash(1)}, {Root: "web", Commit: hash(2)}})
		s.Delivery, _ = domain.NewDelivery(roots)
	})

	detail, err := r.svc.Detail(t.Context(), approved.ID)

	require.NoError(t, err)
	require.Equal(t, []string{"api", "web", "repo"}, detail.Ship.Roots)
	require.Equal(t, detail.Ship.Roots, detail.Goal.ShipRoots)
}

func TestDetail_TheDiffOfTheShipCardIsCappedAndAFailureToReadItIsAProblemOnTheCardNotAFailedPage(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)
	r.readyToShip(t, approved)
	var many []domain.FileChange
	for i := range 250 {
		many = append(many, domain.FileChange{Path: fmt.Sprintf("f%03d.txt", i), Kind: domain.ChangeAdded, LinesAdded: 1})
	}
	changes := &fakeChanges{files: many}
	r.svc.WithChanges(changes)

	capped, err := r.svc.Detail(t.Context(), approved.ID)

	require.NoError(t, err)
	require.Len(t, capped.Ship.Diff.Files, 200)
	require.Equal(t, 250, capped.Ship.Diff.Total)
	require.Equal(t, 250, capped.Ship.Diff.Added, "totals count every file, not only the listed ones")
	require.True(t, capped.Ship.Diff.Truncated)
	changes.files, changes.err = nil, errors.New("the integration clone is gone")
	broken, err := r.svc.Detail(t.Context(), approved.ID)
	require.NoError(t, err)
	require.Nil(t, broken.Ship.Diff)
	require.Contains(t, broken.Ship.DiffProblem, "the integration clone is gone")
	require.Len(t, broken.Ship.Tasks, 3)
}

func TestList_GivesEveryGoalWithItsCountsOfMergedAndCancelledTasks(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)
	r.submittedAs(t, approved.Tasks[0].Task, domain.TaskStateDone, 5)
	r.setTask(t, approved.Tasks[1].Task, func(s *domain.TaskSnapshot) { s.State = domain.TaskStateCancelled })

	list, err := r.svc.List(t.Context())

	require.NoError(t, err)
	views := list.Goals
	require.NotZero(t, list.AsOf)
	require.Len(t, views, 1)
	require.Equal(t, 3, views[0].Total)
	require.Equal(t, 1, views[0].Merged)
	require.Equal(t, 1, views[0].Cancelled)
	require.Equal(t, "running", views[0].State)
}

type fakeOpener struct {
	opened []string
	err    error
}

func (f *fakeOpener) Open(_ context.Context, address string) error {
	f.opened = append(f.opened, address)
	return f.err
}

func TestOpenLink_OpensTheRecordedPullRequestOrCompareAddressOfAShippedGoalAndNothingElse(t *testing.T) {
	r := newRig(t)
	approved := r.runningGoal(t)
	r.readyToShip(t, approved)
	goalID, _ := domain.ParseGoalID(approved.ID)
	opener := &fakeOpener{}
	r.svc.WithOpener(opener)
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), approved.ID, "repo", "pull_request"), domain.ErrConflict, "a goal that was not shipped has no address")
	stored, err := r.store.GetGoal(t.Context(), goalID)
	require.NoError(t, err)
	landing, err := domain.ParseLanding(stored.Branch(), true, "https://github.com/o/r/pull/9", "")
	require.NoError(t, err)
	_, err = r.store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Ship([]domain.RootLanding{{Root: "repo", Landing: landing}}, at)
	})
	require.NoError(t, err)

	require.NoError(t, r.svc.OpenLink(t.Context(), approved.ID, "repo", "pull_request"))
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), approved.ID, "repo", "compare"), domain.ErrConflict, "there is no compare address on record")
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), approved.ID, "repo", "file:///etc/passwd"), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), "00000000-0000-4000-8000-0000000000ff", "repo", "pull_request"), domain.ErrNotFound)
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), "nope", "repo", "pull_request"), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), approved.ID, "web", "pull_request"), domain.ErrConflict, "a root the goal did not push has no address")
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), approved.ID, "Not A Root", "pull_request"), domain.ErrInvalid)
	require.Equal(t, []string{"https://github.com/o/r/pull/9"}, opener.opened)
	opener.err = errors.New("no browser")
	require.ErrorContains(t, r.svc.OpenLink(t.Context(), approved.ID, "repo", "pull_request"), "no browser")
	r.svc.WithOpener(nil)
	require.ErrorIs(t, r.svc.OpenLink(t.Context(), approved.ID, "repo", "pull_request"), domain.ErrConflict)
}
