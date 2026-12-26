package suggestion_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/suggestion"
)

type env struct{ n int }

func (e *env) Now() time.Time { return time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC) }

func (e *env) NewID() string {
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

type goals struct {
	submitted [][2]string
	err       error
}

func (g *goals) Submit(_ context.Context, project, brief string) (goal.GoalView, error) {
	if g.err != nil {
		return goal.GoalView{}, g.err
	}
	g.submitted = append(g.submitted, [2]string{project, brief})
	return goal.GoalView{ID: "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"}, nil
}

func newRig(t *testing.T) (*suggestion.Service, *memory.Store, *goals) {
	t.Helper()
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	g := &goals{}
	return suggestion.New(store, g, &env{}), store, g
}

func waiting(t *testing.T, store *memory.Store, persona string) []domain.GoalSuggestion {
	t.Helper()
	p, err := store.Get(t.Context(), domain.PersonaID(persona))
	require.NoError(t, err)
	return p.Suggestions()
}

func TestSuggest_TheHostKeepsAGoalForTheOwnerAndNoOneElseMay(t *testing.T) {
	svc, store, _ := newRig(t)

	view, err := svc.Suggest(t.Context(), "erlich", "Add a logo to the landing page", "")

	require.NoError(t, err)
	require.Equal(t, "Add a logo to the landing page", view.Brief)
	require.Len(t, waiting(t, store, "erlich"), 1)
	_, err = svc.Suggest(t.Context(), "dinesh", "Add a logo", "")
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = svc.Suggest(t.Context(), "erlich", "  ", "")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestAccept_TheOwnerStartsTheGoalOnAProjectAndTheSuggestionLeaves(t *testing.T) {
	svc, store, goals := newRig(t)
	view, err := svc.Suggest(t.Context(), "erlich", "Add a logo to the landing page", "")
	require.NoError(t, err)

	started, err := svc.Accept(t.Context(), "erlich", view.ID, "project-1")

	require.NoError(t, err)
	require.Equal(t, "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", started.ID)
	require.Equal(t, [][2]string{{"project-1", "Add a logo to the landing page"}}, goals.submitted)
	require.Empty(t, waiting(t, store, "erlich"))
	_, err = svc.Accept(t.Context(), "erlich", view.ID, "project-1")
	require.ErrorIs(t, err, domain.ErrNotFound, "an answered suggestion cannot be accepted twice")
	require.Len(t, goals.submitted, 1)
}

func TestAccept_AGoalThatCannotStartLeavesTheSuggestionWaiting(t *testing.T) {
	svc, store, goals := newRig(t)
	view, err := svc.Suggest(t.Context(), "erlich", "Add a logo", "")
	require.NoError(t, err)
	goals.err = domain.NotFound("project", domain.PersonaID("nope"))

	_, err = svc.Accept(t.Context(), "erlich", view.ID, "nope")

	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Len(t, waiting(t, store, "erlich"), 1)
}

func TestDismiss_TheSuggestionLeavesAndNoGoalIsStarted(t *testing.T) {
	svc, store, goals := newRig(t)
	view, err := svc.Suggest(t.Context(), "erlich", "Add a logo", "")
	require.NoError(t, err)

	require.NoError(t, svc.Dismiss(t.Context(), "erlich", view.ID))

	require.Empty(t, waiting(t, store, "erlich"))
	require.Empty(t, goals.submitted)
	require.ErrorIs(t, svc.Dismiss(t.Context(), "erlich", view.ID), domain.ErrNotFound)
}

func TestAcceptAndDismiss_TellTheHooksOnlyWhenASuggestionLeaves(t *testing.T) {
	svc, _, goals := newRig(t)
	resolved := 0
	svc.AfterResolve(func() { resolved++ })
	first, err := svc.Suggest(t.Context(), "erlich", "Add a logo", "")
	require.NoError(t, err)
	second, err := svc.Suggest(t.Context(), "erlich", "Add a footer", "")
	require.NoError(t, err)

	require.NoError(t, svc.Dismiss(t.Context(), "erlich", first.ID))
	require.Error(t, svc.Dismiss(t.Context(), "erlich", first.ID))
	goals.err = domain.NotFound("project", domain.PersonaID("nope"))
	_, failed := svc.Accept(t.Context(), "erlich", second.ID, "nope")
	goals.err = nil
	_, err = svc.Accept(t.Context(), "erlich", second.ID, "project-1")
	require.NoError(t, err)

	require.Error(t, failed)
	require.Equal(t, 2, resolved, "a dismissal and an accepted goal, not a refusal")
}

type told struct{ messages [][2]string }

func (t *told) tell(_ context.Context, persona domain.PersonaID, text string) error {
	t.messages = append(t.messages, [2]string{persona.String(), text})
	return nil
}

func TestRequest_AColleagueAsksTheHostAndTheCardRemembersWhoAndWhere(t *testing.T) {
	svc, store, _ := newRig(t)

	view, err := svc.Request(t.Context(), suggestion.Request{From: "dinesh", Project: "project-1", What: "Redo the header", Why: "I cannot judge spacing", Role: "ux"})

	require.NoError(t, err)
	require.Equal(t, "Redo the header\n\nWanted: ux.\n\nWhy: I cannot judge spacing", view.Brief)
	cards := waiting(t, store, "erlich")
	require.Len(t, cards, 1)
	require.Equal(t, domain.PersonaID("dinesh"), cards[0].From)
	require.Equal(t, domain.ProjectID("project-1"), cards[0].Project)
	require.Empty(t, waiting(t, store, "dinesh"))
}

func TestRequest_TheHostAndAnUnparseableRequestAreRefused(t *testing.T) {
	svc, store, _ := newRig(t)

	_, err := svc.Request(t.Context(), suggestion.Request{From: "erlich", What: "Redo the header"})
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = svc.Request(t.Context(), suggestion.Request{From: "dinesh", What: "  "})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = svc.Request(t.Context(), suggestion.Request{From: "dinesh", What: "x", Role: "host"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = svc.Request(t.Context(), suggestion.Request{From: "nobody", What: "x"})
	require.ErrorIs(t, err, domain.ErrNotFound)

	require.Empty(t, waiting(t, store, "erlich"))
}

func TestRequest_TheAskerIsToldHowItEndedAndTheHostsOwnSuggestionsTellNobody(t *testing.T) {
	svc, _, _ := newRig(t)
	messages := &told{}
	svc.WithTell(messages.tell)
	taken, err := svc.Request(t.Context(), suggestion.Request{From: "dinesh", What: "Redo the header"})
	require.NoError(t, err)
	refused, err := svc.Request(t.Context(), suggestion.Request{From: "gwart", What: "Write the docs"})
	require.NoError(t, err)
	own, err := svc.Suggest(t.Context(), "erlich", "Add a logo", "")
	require.NoError(t, err)

	_, err = svc.Accept(t.Context(), "erlich", taken.ID, "project-1")
	require.NoError(t, err)
	require.NoError(t, svc.Dismiss(t.Context(), "erlich", refused.ID))
	require.NoError(t, svc.Dismiss(t.Context(), "erlich", own.ID))

	require.Equal(t, [][2]string{
		{"dinesh", "The owner took up your request: \"Redo the header\". It is now a goal and the host plans it. Carry on with what you can do meanwhile."},
		{"gwart", "The owner did not take up your request: \"Write the docs\". Carry on without it, or ask a colleague with a question."},
	}, messages.messages)
	for _, message := range messages.messages {
		got, _ := domain.EngineMessageOf(message[1])
		require.Equal(t, domain.EngineNews, got.Kind, message[1])
	}
}

func TestMayRequest_EveryoneButTheHost(t *testing.T) {
	svc, _, _ := newRig(t)

	require.True(t, svc.MayRequest(t.Context(), "dinesh"))
	require.False(t, svc.MayRequest(t.Context(), "erlich"))
	require.False(t, svc.MayRequest(t.Context(), "nobody"))
}

func TestIsHost_OnlyTheHost(t *testing.T) {
	svc, _, _ := newRig(t)
	require.True(t, svc.IsHost(t.Context(), "erlich"))
	require.False(t, svc.IsHost(t.Context(), "dinesh"))
	require.False(t, svc.IsHost(t.Context(), "nobody"))
}
