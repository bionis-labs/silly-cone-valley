package run_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestMetrics_WithNoRunsThereAreNoRates(t *testing.T) {
	r := newRig(t)

	got, err := r.svc.Metrics(t.Context())

	require.NoError(t, err)
	require.Zero(t, got.Opened)
	require.Nil(t, got.CardsPerAgentHour)
	require.Nil(t, got.MedianDecisionSeconds)
}

func TestMetrics_CountsTheCardsTheOwnerWasAskedAndHowLongTheyTookToDecide(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	card := r.openCards(t, view.ID, 1).Approvals[0]
	require.NoError(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}))
	settled(t, answer)
	r.ask(t.Context(), session, "toolu_2", "Bash", bashInput("git clean -fd"))
	r.openCards(t, view.ID, 1)

	got, err := r.svc.Metrics(t.Context())

	require.NoError(t, err)
	require.Equal(t, 2, got.Opened)
	require.Equal(t, 1, got.Decided)
	require.Positive(t, got.ActiveSeconds)
	require.NotNil(t, got.MedianDecisionSeconds)
	require.Positive(t, *got.MedianDecisionSeconds)
}
