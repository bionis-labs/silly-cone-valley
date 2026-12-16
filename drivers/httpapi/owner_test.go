package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func (h *harness) ownerLook(t *testing.T) any {
	t.Helper()
	desk := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/desk", "", nil))
	owner, ok := desk["owner"].(map[string]any)
	require.True(t, ok, "the desk snapshot carries the owner")
	require.Contains(t, owner, "look", "the look key is there even for the plain look")
	return owner["look"]
}

func TestOwnerSetLook_StoresTheLookAndTheDeskSnapshotCarriesIt(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Nil(t, h.ownerLook(t), "the owner starts in the plain look")

	resp := h.send(t, "owner.set_look", `{"look":`+skyLookJSON+`}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	look := decode[commandResult[map[string]any]](t, resp).Result["look"].(map[string]any)
	require.Equal(t, "#f0d6c2", look["skin"], "colours are stored in lower case")
	require.Equal(t, "ziphoodie", look["outfit"])
	require.NotContains(t, look, "pants", "an unset optional field is left out")
	require.Equal(t, []any{"headset", "freckles"}, look["acc"])
	require.Equal(t, look, h.ownerLook(t))
	require.Nil(t, h.rosterLook(t, "erlich"), "no persona is dressed by it")
}

func TestOwnerSetLook_NullGoesBackToThePlainLookAndAMissingKeyIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "owner.set_look", `{"look":`+skyLookJSON+`}`).StatusCode)

	code, message, field := h.refusal(t, "owner.set_look", `{}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.Equal(t, "look", field)
	require.Contains(t, message, "Send a look, or null to remove it.")
	require.NotNil(t, h.ownerLook(t), "a missing key never clears the look")

	resp := h.send(t, "owner.set_look", `{"look":null}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Nil(t, decode[commandResult[map[string]any]](t, resp).Result["look"])
	require.Nil(t, h.ownerLook(t))
}

func TestOwnerSetLook_RefusesAPieceTheFigureDoesNotHaveAndChangesNothing(t *testing.T) {
	h := start(t)
	h.login(t)

	code, message, field := h.refusal(t, "owner.set_look", `{"look":{"skin":"#f0d6c2","hair":"#8fb4d9","style":"mohawk-of-doom","shirt":"#eef1f8","acc":[]}}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.Equal(t, "look", field)
	require.Contains(t, message, "Hair style")
	_, message, _ = h.refusal(t, "owner.set_look", `{"look":"plain"}`, http.StatusBadRequest)
	require.Contains(t, message, "The look must be an object")

	require.Nil(t, h.ownerLook(t))
}

func TestOwnerSetLook_IsACapabilityAndNeedsTheOwnersSession(t *testing.T) {
	h := start(t)
	headers := map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "k", "Content-Type": "application/json"}
	body := `{"type":"owner.set_look","payload":{"look":` + skyLookJSON + `}}`
	resp := h.do(t, http.MethodPost, "/api/v1/commands", body, headers)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	h.login(t)
	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))
	require.Contains(t, got.Capabilities, "owner.set_look")
	resp = h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k2"})
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Nil(t, h.ownerLook(t), "nothing was written")
}
