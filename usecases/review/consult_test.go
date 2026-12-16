package review_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
)

const emptyStateAsk = "Does the empty state say what to do next?"

func (r *rig) consulted(t *testing.T, author domain.PersonaID) (domain.Task, review.Request) {
	t.Helper()
	tk := r.standalone(t, 1, author)
	tk, err := r.store.UpdateTask(t.Context(), tk.ID(), func(k domain.Task) (domain.Task, []domain.Event, error) {
		return k.AskForConsult(domain.ConsultInput{Role: "ux", Ask: emptyStateAsk}, at)
	})
	require.NoError(t, err)
	gates := domain.ProfileFor(tk.Kind(), nil, tk.Review()).Gates()
	req := r.request(t, tk, domain.Goal{})
	req.Gate = gates[len(gates)-1]
	return tk, req
}

func consultApproval() domain.VerdictInput {
	return domain.VerdictInput{Reasoning: "read the page", Verdict: "approved", Categories: []domain.CategoryInput{
		{Category: "question", Result: "pass", Evidence: evidence("page.ts")},
	}}
}

func TestReview_AConsultIsReadByAPersonaOfItsRoleWithOneQuickPassOnItsQuestion(t *testing.T) {
	r := newRig(t, persona("dinesh", domain.RoleBuilder), persona("gilfoyle", domain.RoleReviewer), persona("monica", domain.RoleUX))
	_, req := r.consulted(t, "dinesh")
	r.answers(consultApproval())

	got, err := r.svc.Review(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, domain.ReviewApproved, got.Verdict())
	started, _, _ := r.runs.snapshot()
	require.Equal(t, domain.PersonaID("monica"), started[0].Persona)
	require.False(t, started[0].FreshReviewer)
	require.Contains(t, started[0].Prompt, "You are consulted as a UX designer on another persona's work")
	require.Contains(t, started[0].Prompt, "- question: the work answers this question well: "+emptyStateAsk)
	require.Contains(t, started[0].Prompt, "Once you approve, you are not asked again on this task.")
	require.NotContains(t, started[0].Prompt, "- correctness:")
}

func TestReview_AConsultWithNobodyOfItsRoleWaitsForThatRoleUntilOneIsHired(t *testing.T) {
	r := newRig(t)
	tk, req := r.consulted(t, "dinesh")

	waiting := r.reviewAsync(t.Context(), req)
	eventually.Until(t, func() bool { return len(r.svc.WaitingForReviewer()) == 1 }, time.Minute, time.Millisecond, "the consult waits")
	require.Equal(t, map[domain.TaskID]domain.Role{tk.ID(): domain.RoleUX}, r.svc.WaitingForReviewer())
	started, _, _ := r.runs.snapshot()
	require.Empty(t, started, "the reviewer on the floor does not take a ux consult")
	r.answers(consultApproval())
	r.roster.hire(persona("monica", domain.RoleUX))
	r.svc.Arrived()

	require.NoError(t, (<-waiting.out).err)
	started, _, _ = r.runs.snapshot()
	require.Equal(t, domain.PersonaID("monica"), started[0].Persona)
}

func TestReview_AConsultTheOwnerTookAwayIsNoLongerNeeded(t *testing.T) {
	r := newRig(t)
	tk, req := r.consulted(t, "dinesh")
	_, err := r.store.UpdateTask(t.Context(), tk.ID(), func(k domain.Task) (domain.Task, []domain.Event, error) {
		choice, err := domain.ParseReviewChoice(domain.ReviewChoiceInput{Level: "full"}, domain.ChosenByOwner)
		require.NoError(t, err)
		return k.SetReview(choice, at)
	})
	require.NoError(t, err)

	_, err = r.svc.Review(t.Context(), req)

	require.ErrorIs(t, err, review.ErrReviewNotNeeded)
}

func TestReview_TheWaitForAConsultNamesTheConsultsRoleOnTheTask(t *testing.T) {
	r := newRig(t)
	tk, req := r.consulted(t, "dinesh")

	waiting := r.reviewAsync(t.Context(), req)
	eventually.Until(t, func() bool { return reviewWaitingEvents(t, r, tk) == 1 }, time.Minute, time.Millisecond, "the wait is on the task's history")
	require.Equal(t, []domain.Role{domain.RoleUX}, reviewWaitingRoles(t, r, tk))
	r.answers(consultApproval())
	r.roster.hire(persona("monica", domain.RoleUX))
	r.svc.Arrived()
	require.NoError(t, (<-waiting.out).err)
}
