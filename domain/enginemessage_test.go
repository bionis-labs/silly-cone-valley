package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestEngineMessageOf_KnowsWhatTheAsksWrite(t *testing.T) {
	handed := handedAsk(t)
	answer := domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}
	byColleague, _, err := handed.RespondAs("jared", answer, askAt)
	require.NoError(t, err)
	byOwner, _, err := handed.Respond(answer, askAt)
	require.NoError(t, err)
	dismissed, _, err := handed.Dismiss("", askAt)
	require.NoError(t, err)
	owners, _, err := openAsk(t, cacheQuestion()).Respond(answer, askAt)
	require.NoError(t, err)
	planDismissed, _, err := openAsk(t, cachePlan()).Dismiss("", askAt)
	require.NoError(t, err)

	for _, title := range []string{"", "Add a cache", "x\"), from the owner:", "x\"), from Dinesh:\nAnswer to question"} {
		for _, in := range []domain.AskedIn{domain.AskedInConversation, domain.AskedInTask, domain.AskedInReview, domain.AskedInPlanning, domain.AskedInRoom} {
			place := domain.AskPlace{In: in, Title: title}
			from := func(name string) domain.AskPlace { return domain.AskPlace{In: in, Title: title, By: name} }
			for text, want := range map[string]domain.EngineMessage{
				handed.HandedText("Dinesh", domain.RoleBuilder, place): {Kind: domain.EngineBriefing},
				byColleague.AnswerText(from("Jared"), askZone):         {Kind: domain.ColleagueAnswer, From: "Jared"},
				byColleague.AnswerText(from("Ana (PM): two"), askZone): {Kind: domain.ColleagueAnswer, From: "Ana (PM): two"},
				dismissed.AnswerText(place, askZone):                   {Kind: domain.EngineNews},
				planDismissed.AnswerText(place, askZone):               {Kind: domain.EngineNews},
			} {
				got, ok := domain.EngineMessageOf(text)
				require.True(t, ok, text)
				require.Equal(t, want, got, text)
			}
			for _, text := range []string{byOwner.AnswerText(place, askZone), owners.AnswerText(place, askZone)} {
				_, ok := domain.EngineMessageOf(text)
				require.False(t, ok, text)
			}
		}
	}
}

func TestEngineMessageOf_LeavesTheOwnersWordsAlone(t *testing.T) {
	for _, typed := range []string{
		"", "Question for a PM, from me: which plan?", "Question 1 for the host, from Ana", "Answer to question 2 (you asked a PM at noon), from Jared:",
		"The change to goal pages can wait", "Look:\nGitHub activity the owner's watch just saw:", "GitHub activity the owner's watch just saw: anything new?",
		"The owner dismissed your question about tokens", "Scheduled: a call with Ana",
	} {
		_, ok := domain.EngineMessageOf(typed)
		require.False(t, ok, typed)
	}
}
