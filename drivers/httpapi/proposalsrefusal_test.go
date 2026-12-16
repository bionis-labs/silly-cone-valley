package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNoteProposals_ARefusedDecisionCarriesTheEnginesOwnSentence(t *testing.T) {
	h := start(t)
	h.login(t)
	h.proposeAs(t, "gilfoyle", "Reviews")
	id := h.proposalsList(t).Proposals[0].ID
	require.Equal(t, http.StatusOK, h.send(t, "memory.accept", fmt.Sprintf(`{"proposal_id":%q}`, id)).StatusCode)

	code, message, _ := h.refusal(t, "memory.reject", fmt.Sprintf(`{"proposal_id":%q}`, id), http.StatusConflict)

	require.Equal(t, "conflict", code)
	require.Equal(t, "This note was accepted, so it cannot be rejected.", message)
}

func TestNoteProposals_TheReasonRefusalSaysNoTabsOrControlCharacters(t *testing.T) {
	h := start(t)
	h.login(t)
	h.proposeAs(t, "gilfoyle", "Reviews")
	id := h.proposalsList(t).Proposals[0].ID

	_, message, field := h.refusal(t, "memory.reject", fmt.Sprintf(`{"proposal_id":%q,"reason":"a\tb"}`, id), http.StatusBadRequest)

	require.Equal(t, "reason", field)
	require.Contains(t, message, "no tabs or other control characters")
}
