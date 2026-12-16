package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCommand_AKeyUsedForAnotherBodyOrAnotherTypeIsRefusedAndNothingRuns(t *testing.T) {
	h := start(t)
	h.login(t)
	rename := `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`
	require.Equal(t, http.StatusOK, h.command(t, "key-1", rename).StatusCode)
	before := h.snapshot(t).AsOfSeq

	otherBody := h.command(t, "key-1", `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Dick"}}`)
	otherType := h.command(t, "key-1", `{"type":"audit.verify","payload":{}}`)

	for _, resp := range []*http.Response{otherBody, otherType} {
		require.Equal(t, "idempotency_key_reused", h.code(t, resp, http.StatusConflict))
	}
	snap := h.snapshot(t)
	require.Equal(t, before, snap.AsOfSeq, "neither refused request changed anything")
	require.Equal(t, "Rich", snap.Personas[1].Name)
}

func TestCommand_AKeyUsedForAnotherTypeWithTheSamePayloadIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.command(t, "key-1", `{"type":"lane.resume","payload":{}}`).StatusCode)

	resp := h.command(t, "key-1", `{"type":"audit.verify","payload":{}}`)

	require.Equal(t, "idempotency_key_reused", h.code(t, resp, http.StatusConflict))
}

func TestCommand_ARetrySpelledDifferentlyButTheSameCommandStillReplays(t *testing.T) {
	h := start(t)
	h.login(t)
	first := h.command(t, "key-1", `{"type":"persona.rename","payload":{"persona_id":"richard","name":"Rich"}}`)
	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))

	retry := h.command(t, "key-1", `{ "payload": { "name": "Rich", "persona_id": "richard" }, "type": "persona.rename" }`)

	require.Equal(t, http.StatusOK, retry.StatusCode)
	require.Equal(t, "true", retry.Header.Get("Idempotent-Replayed"))
}
