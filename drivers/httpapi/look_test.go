package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

const skyLookJSON = `{"skin":"#F0D6C2","hair":"#8fb4d9","style":"long","shirt":"#eef1f8","outfit":"ziphoodie","accent":"#e07a5f","acc":["headset","freckles"]}`

func (h *harness) rosterLook(t *testing.T, id string) map[string]any {
	t.Helper()
	raw := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil))
	for _, p := range raw["personas"].([]any) {
		persona := p.(map[string]any)
		if persona["id"] == id {
			look, _ := persona["look"].(map[string]any)
			return look
		}
	}
	t.Fatalf("persona %q is not in the roster", id)
	return nil
}

func TestPersonaSetLook_StoresTheLookAndTheRosterAndThePersonaSnapshotCarryIt(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.Nil(t, h.rosterLook(t, "celeste"), "a persona starts with no look")

	resp := h.send(t, "persona.set_look", `{"persona_id":"celeste","look":`+skyLookJSON+`}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	answer := decode[commandResult[map[string]any]](t, resp).Result
	look := answer["look"].(map[string]any)
	require.Equal(t, "#f0d6c2", look["skin"], "colours are stored in lower case")
	require.Equal(t, "ziphoodie", look["outfit"])
	require.NotContains(t, look, "pants", "an unset optional field is left out")
	require.Equal(t, []any{"headset", "freckles"}, look["acc"])
	require.Equal(t, look, h.rosterLook(t, "celeste"))
	detail := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/celeste", "", nil))
	require.Equal(t, look, detail["look"])
	require.Equal(t, "Plain words.", detail["brief"], "the brief is untouched")
}

func TestPersonaSetLook_ANullLookClearsItAndAnEmptyAccessoryListStaysAList(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	resp := h.send(t, "persona.set_look", `{"persona_id":"celeste","look":{"skin":"#f0d6c2","hair":"#8fb4d9","style":"long","shirt":"#eef1f8","acc":[]}}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, []any{}, h.rosterLook(t, "celeste")["acc"])

	resp = h.send(t, "persona.set_look", `{"persona_id":"celeste","look":null}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Nil(t, h.rosterLook(t, "celeste"))
}

func TestPersonaSetLook_AMissingLookKeyIsRefusedAndNeverClearsTheLookAndAccessoriesAreOptional(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	resp := h.send(t, "persona.set_look", `{"persona_id":"celeste","look":{"skin":"#f0d6c2","hair":"#8fb4d9","style":"long","shirt":"#eef1f8"}}`)
	require.Equal(t, http.StatusOK, resp.StatusCode, "acc may be left out")
	require.Equal(t, []any{}, h.rosterLook(t, "celeste")["acc"])

	code, message, field := h.refusal(t, "persona.set_look", `{"persona_id":"celeste"}`, http.StatusBadRequest)

	require.Equal(t, "invalid", code)
	require.Equal(t, "look", field)
	require.Contains(t, message, "Send a look, or null to remove it.")
	require.NotNil(t, h.rosterLook(t, "celeste"), "the look is still there")
	_, message, _ = h.refusal(t, "persona.set_look", `{"persona_id":"celeste","look":"plain"}`, http.StatusBadRequest)
	require.Contains(t, message, "The look must be an object")
	_, _, _ = h.refusal(t, "persona.set_look", `{"persona_id":"celeste","look":{"skin":"#f0d6c2","tint":"x"}}`, http.StatusBadRequest)
	require.NotNil(t, h.rosterLook(t, "celeste"))
	resp = h.send(t, "persona.set_look", `{"persona_id":"celeste","look": null }`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Nil(t, h.rosterLook(t, "celeste"), "null is the way to clear")
}

func TestPersonaSetLook_Refusals(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)

	code, _, _ := h.refusal(t, "persona.set_look", `{"persona_id":"nobody","look":`+skyLookJSON+`}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
	code, message, field := h.refusal(t, "persona.set_look", `{"persona_id":"celeste","look":{"skin":"#f0d6c2","hair":"blue","style":"long","shirt":"#eef1f8","acc":[]}}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.Equal(t, "look", field)
	require.Contains(t, message, "Hair colour must look like #aabbcc.")
	_, message, _ = h.refusal(t, "persona.set_look", `{"persona_id":"celeste","look":{"skin":"#f0d6c2","hair":"#8fb4d9","style":"long","shirt":"#eef1f8","acc":["watch","watch"]}}`, http.StatusBadRequest)
	require.Contains(t, message, `Accessory "watch" is listed twice.`)
	_, message, _ = h.refusal(t, "persona.set_look", `{"persona_id":"celeste","look":{"skin":"#f0d6c2","hair":"#8fb4d9","shirt":"#eef1f8","acc":[]}}`, http.StatusBadRequest)
	require.Contains(t, message, "Hair style is needed.")
	_, _, _ = h.refusal(t, "persona.set_look", `{"persona_id":"celeste","look":{"skin":"#f0d6c2","tint":"x"}}`, http.StatusBadRequest)
	require.Nil(t, h.rosterLook(t, "celeste"), "a refused command changes nothing")
}

func TestPersonaSetLook_DressesAShowPersonaAndTheHostAndNullReturnsToTheShowsLook(t *testing.T) {
	h := start(t)
	h.login(t)
	for _, id := range []string{"richard", "erlich"} {
		require.Nil(t, h.rosterLook(t, id), id+" has the show's look until the owner dresses them")

		resp := h.send(t, "persona.set_look", `{"persona_id":"`+id+`","look":`+skyLookJSON+`}`)

		require.Equal(t, http.StatusOK, resp.StatusCode, id)
		look := decode[commandResult[map[string]any]](t, resp).Result["look"].(map[string]any)
		require.Equal(t, "#f0d6c2", look["skin"], id)
		require.Equal(t, look, h.rosterLook(t, id), id)
		detail := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/"+id, "", nil))
		require.Equal(t, look, detail["look"], id)
		require.Equal(t, false, detail["custom"] == true, id)

		resp = h.send(t, "persona.set_look", `{"persona_id":"`+id+`","look":null}`)

		require.Equal(t, http.StatusOK, resp.StatusCode, id)
		require.Nil(t, h.rosterLook(t, id), id+" is back to the show's look")
	}
}

func TestPersonaSetLook_ARefusedLookForAShowPersonaChangesNothingAndNamesTheField(t *testing.T) {
	h := start(t)
	h.login(t)

	code, message, field := h.refusal(t, "persona.set_look", `{"persona_id":"richard","look":{"skin":"#f0d6c2","hair":"#8fb4d9","style":"mohawk-of-doom","shirt":"#eef1f8","acc":[]}}`, http.StatusBadRequest)

	require.Equal(t, "invalid", code)
	require.Equal(t, "look", field)
	require.Contains(t, message, "Hair style")
	require.Nil(t, h.rosterLook(t, "richard"))
}

func TestPersonaSetLook_IsListedAsACapabilityAndNeedsTheSameGuardsAsEveryCommand(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))
	require.Contains(t, got.Capabilities, "persona.set_look")

	resp := h.do(t, http.MethodPost, "/api/v1/commands", `{"type":"persona.set_look","payload":{"persona_id":"celeste","look":`+skyLookJSON+`}}`, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k"})

	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Nil(t, h.rosterLook(t, "celeste"))
}

func TestPersonaSetLook_ForAShowPersonaNeedsTheOwnersSessionAndAWrongTokenIsNotOne(t *testing.T) {
	h := start(t)
	headers := map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "k", "Content-Type": "application/json"}
	body := `{"type":"persona.set_look","payload":{"persona_id":"richard","look":` + skyLookJSON + `}}`

	resp := h.do(t, http.MethodPost, "/api/v1/commands", body, headers)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	headers["Authorization"] = "Bearer not-the-launch-token"
	headers["Idempotency-Key"] = "k2"
	resp = h.do(t, http.MethodPost, "/api/v1/commands", body, headers)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	h.login(t)
	require.Nil(t, h.rosterLook(t, "richard"), "nothing was written")
}

func TestPersonaSetLook_ASentHomePersonaKeepsTheLookAndTheHirableListCarriesIt(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_look", `{"persona_id":"dinesh","look":`+skyLookJSON+`}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`).StatusCode)

	raw := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil))
	away := 0
	for _, entry := range raw["hirable"].([]any) {
		item := entry.(map[string]any)
		if item["id"] != "dinesh" {
			require.NotContains(t, item, "look")
			continue
		}
		away++
		require.Equal(t, "#f0d6c2", item["look"].(map[string]any)["skin"], "someone sent home is listed with the look the owner gave them")
	}
	require.Equal(t, 1, away)
	detail := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/dinesh", "", nil))
	require.Equal(t, true, detail["dismissed"])
	require.Equal(t, "#f0d6c2", detail["look"].(map[string]any)["skin"])
	require.Equal(t, http.StatusOK, h.send(t, "persona.hire", `{"persona_id":"dinesh"}`).StatusCode)
	require.Equal(t, "#f0d6c2", h.rosterLook(t, "dinesh")["skin"], "hired back with the look")
}
