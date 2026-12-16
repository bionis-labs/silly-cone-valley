package land_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
)

func submittedWith(t *testing.T, r *rig, goal domain.Goal, uid string, record domain.ReviewRecord) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(uid)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Reviewed", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, r.task.ProjectID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	if record.Level != "" {
		choice, err := domain.RestoreReviewChoice(record)
		require.NoError(t, err)
		created, _, err = created.SetReview(choice, at)
		require.NoError(t, err)
	}
	base, _ := domain.ParseGitHash(commitA)
	started, _, err := created.Start("erlich", runUID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(commitB, treeB)
	submitted, _, err := started.Submit(runUID, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "ok"}}, at)
	require.NoError(t, err)
	return submitted
}

func reviewReceipt(t *testing.T, tk domain.Task, reviewer domain.PersonaID) domain.Receipt {
	t.Helper()
	gate, _ := domain.ParseGateID("review")
	got, err := domain.NewReviewReceipt(tk.ID(), gate, tk.Submitted(), approvedReview(t, []string{"correctness", "scope"}).By(reviewer), at, at)
	require.NoError(t, err)
	return got.In("")
}

func TestBuildBody_TheReviewLineNamesTheReviewerWhenOneRanAndStaysHonestWhenNoneDid(t *testing.T) {
	r := newRig(t)
	goal := goalOf(t, r)
	names := func(id domain.PersonaID) string {
		if id == "gilfoyle" {
			return "Gilfoyle"
		}
		return ""
	}
	owner := domain.ReviewRecord{Level: domain.ReviewLight, By: domain.ChosenByOwner}
	reasoned := domain.ReviewRecord{Level: domain.ReviewLight, By: domain.ChosenByOwner, Reason: "A small endpoint."}
	none := domain.ReviewRecord{Level: domain.ReviewNone, By: domain.ChosenByOwner}
	cases := []struct {
		name     string
		record   domain.ReviewRecord
		reviewer domain.PersonaID
		want     string
	}{
		{"light by the owner, reviewed", owner, "gilfoyle", "Review: light, by Gilfoyle."},
		{"light with a reason, reviewed", reasoned, "gilfoyle", "Review: light, by Gilfoyle (the owner's choice: `A small endpoint.`)."},
		{"light by the owner, no reviewer ran", owner, "", "Review: light (the owner's choice)."},
		{"none by the owner", none, "", "Review: none (the owner's choice)."},
		{"a reviewer the roster no longer knows", owner, "gone", "Review: light, by a reviewer."},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tk := submittedWith(t, r, goal, fmt.Sprintf("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4b%02d", i), c.record)
			var receipts []domain.Receipt
			if c.reviewer != "" {
				receipts = append(receipts, reviewReceipt(t, tk, c.reviewer))
			}

			single := land.BuildBody(tk, receipts, names)
			whole := land.BuildGoalBody(goal, []domain.Task{tk}, map[domain.TaskID][]domain.Receipt{tk.ID(): receipts}, names)

			require.Contains(t, single, "\n"+c.want+"\n")
			require.Contains(t, whole, "\n"+c.want+"\n")
		})
	}
}
