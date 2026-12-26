package bridges

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func TestWhatTheHostIsToldAboutAGoalChangeIsKnownAsTheEnginesWord(t *testing.T) {
	changed := goal.GoalView{ID: "2b7e1516-28ae-4d2a-abf7-158809cf4f3c"}
	for text, outcome := range map[string]goal.AmendmentOutcome{
		`The change you proposed to goal 2b7e1516-28ae-4d2a-abf7-158809cf4f3c ("Drop\nlogin") was rejected: Not now.`:                             {Goal: changed, Decision: goal.AmendmentRejected, Reason: "Drop\nlogin", Note: "Not now"},
		`The change to goal 2b7e1516-28ae-4d2a-abf7-158809cf4f3c ("Drop login") was approved by the owner.`:                                       {Goal: changed, By: domain.ApprovedByOwner, Reason: "Drop login"},
		`The change to goal 2b7e1516-28ae-4d2a-abf7-158809cf4f3c ("Drop login") was approved by the project's auto-approval. Dropped: Add login.`: {Goal: changed, By: domain.ApprovedByEngine, Reason: "Drop login", Dropped: []string{"Add login"}},
	} {
		require.Equal(t, text, amendmentText(outcome))
		known, _ := domain.EngineMessageOf(text)
		require.Equal(t, domain.EngineNews, known.Kind, text)
	}
}
