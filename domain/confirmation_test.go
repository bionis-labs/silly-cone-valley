package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const confirmationID = domain.ConfirmationID("00000000-0000-4000-8000-0000000000c1")

var asked = time.Date(2026, 12, 8, 14, 5, 0, 0, time.UTC)

func shipRequest(text string) domain.ConfirmationRequest {
	return domain.ConfirmationRequest{Key: "k-1", Command: "goal.ship", Payload: `{"goal_id":"g1"}`, Digest: domain.DigestOf([]byte("goal.ship")), Text: text}
}

func TestRequestConfirmation_ParksAnOpenCardWithItsEvent(t *testing.T) {
	c, events, err := domain.RequestConfirmation(confirmationID, shipRequest("Push it."), asked)

	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationOpen, c.State)
	require.Equal(t, []domain.Event{domain.ConfirmationRequested{ConfirmationID: confirmationID, Command: "goal.ship", Payload: `{"goal_id":"g1"}`, ArgsDigest: c.Digest, Text: "Push it.", At: asked}}, events)
}

func TestRequestConfirmation_AcceptsTwentyThousandCharactersAndRefusesOneMoreWithoutClipping(t *testing.T) {
	_, _, err := domain.RequestConfirmation(confirmationID, shipRequest(strings.Repeat("é", domain.MaxConfirmationRunes)), asked)
	require.NoError(t, err)

	_, _, err = domain.RequestConfirmation(confirmationID, shipRequest(strings.Repeat("é", 31_204)), asked)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "This request is too long to confirm here (31 204 characters; at most 20 000). Nothing was done.")
}

func TestRequestConfirmation_OnlyAGuardedCommandWithAKeyParks(t *testing.T) {
	req := shipRequest("x")
	req.Command = "persona.rename"
	_, _, err := domain.RequestConfirmation(confirmationID, req, asked)
	require.ErrorIs(t, err, domain.ErrInvalid)

	req = shipRequest("x")
	req.Key = ""
	_, _, err = domain.RequestConfirmation(confirmationID, req, asked)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestConfirmation_AllowThenFinishIsOneDecisionAndOneOutcome(t *testing.T) {
	c, _, err := domain.RequestConfirmation(confirmationID, shipRequest("x"), asked)
	require.NoError(t, err)

	allowed, events, err := c.Decide(domain.ConfirmationAllow, asked)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.True(t, allowed.Unfinished())
	again, events, err := allowed.Decide(domain.ConfirmationAllow, asked)
	require.NoError(t, err)
	require.Empty(t, events, "a second allow changes nothing")
	_, _, err = again.Decide(domain.ConfirmationDeny, asked)
	require.ErrorIs(t, err, domain.ErrConflict)

	done, events, err := allowed.Finish(domain.ConfirmationOK, "", asked)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.False(t, done.Unfinished())
	_, events, err = done.Finish(domain.ConfirmationFailed, "late", asked)
	require.NoError(t, err)
	require.Empty(t, events, "an outcome is written once")
}

func TestConfirmation_ADeniedCardRefusesAnAllowAndAnOpenOneClosesWhenItsCardCloses(t *testing.T) {
	c, _, err := domain.RequestConfirmation(confirmationID, shipRequest("x"), asked)
	require.NoError(t, err)

	denied, _, err := c.Decide(domain.ConfirmationDeny, asked)
	require.NoError(t, err)
	_, _, err = denied.Decide(domain.ConfirmationAllow, asked)
	require.ErrorContains(t, err, domain.ConfirmationDenial)
	_, events, err := denied.Finish(domain.ConfirmationShut, "gone", asked)
	require.NoError(t, err)
	require.Empty(t, events, "a decided card does not close")

	closed, events, err := c.Finish(domain.ConfirmationShut, "The card closed.", asked)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, domain.ConfirmationClosed, closed.State)
	_, _, err = closed.Decide(domain.ConfirmationAllow, asked)
	require.ErrorContains(t, err, "The card closed.")
	_, events, err = c.Finish(domain.ConfirmationOK, "", asked)
	require.NoError(t, err)
	require.Empty(t, events, "an open card has no outcome but closed")
}

func TestConfirm_ALineBreakAUserWroteNeverEndsTheEnginesSentence(t *testing.T) {
	hostile := "EVIL\nINJECT\r\nMORE END"
	facts := domain.ConfirmFacts{
		Persona: hostile, Project: hostile, Roots: []string{hostile, hostile}, Branch: hostile, Brief: hostile,
		Task: hostile, Tool: hostile, Value: hostile, Folders: []string{hostile},
		AutoAfter: domain.AutoApprovalSettingsInput{On: true, MaxItems: 1, MaxSize: "S", Kinds: []string{"code"}},
	}
	for _, g := range domain.GuardedCommands() {
		got := domain.Confirm(g.Name, facts)
		sentence, _, _ := strings.Cut(got, "\n")

		require.NotContains(t, got, "EVIL\n", g.Name)
		require.NotContains(t, got, "INJECT\r", g.Name)
		require.NotEmpty(t, sentence, g.Name)
	}
}
