package httpapi_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type deskShape struct {
	ID   string  `json:"id"`
	Desk *string `json:"desk"`
}

func (h *harness) desks(t *testing.T) map[string]*string {
	t.Helper()
	got := decode[struct {
		Personas []deskShape `json:"personas"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil))
	out := map[string]*string{}
	for _, p := range got.Personas {
		out[p.ID] = p.Desk
	}
	return out
}

func requireDesk(t *testing.T, want string, got *string) {
	t.Helper()
	require.NotNil(t, got)
	require.Equal(t, want, *got)
}

func TestPersonaSetDesk_PinsAPersonaAndTheRosterAndThePersonaSnapshotCarryTheDesk(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`).StatusCode)

	resp := h.send(t, "persona.set_desk", `{"persona_id":"jared","desk":"stealth-garage-1-1"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, deskShape{ID: "jared", Desk: new("stealth-garage-1-1")}, decode[commandResult[deskShape]](t, resp).Result)
	desks := h.desks(t)
	requireDesk(t, "stealth-garage-1-1", desks["jared"])
	require.Nil(t, desks["richard"], "automatic reads as null")
	detail := decode[deskShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/jared", "", nil))
	requireDesk(t, "stealth-garage-1-1", detail.Desk)
	raw := h.do(t, http.MethodGet, "/api/v1/snapshot/persona/richard", "", nil)
	body, err := io.ReadAll(raw.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), `"desk":null`)
}

func TestPersonaSetDesk_NullClearsToAutomaticAndEachRefusalHasItsCodeAndSentence(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_desk", `{"persona_id":"jared","desk":"stealth-garage-1-1"}`).StatusCode)

	cases := []struct {
		name    string
		payload string
		status  int
		code    string
		message string
	}{
		{"an unknown desk", `{"persona_id":"jared","desk":"stealth-garage-9-9"}`, http.StatusBadRequest, "invalid", "desk: is not a known desk"},
		{"the host desk", `{"persona_id":"jared","desk":"pitch-deck"}`, http.StatusConflict, "conflict", "That is the host's desk."},
		{"the host moved", `{"persona_id":"erlich","desk":"fife"}`, http.StatusConflict, "conflict", "The host sits at the host desk."},
		{"a desk held by someone else", `{"persona_id":"jared","desk":"stealth-garage-1-3"}`, http.StatusConflict, "conflict", "Jian-Yang sits there. Swap with them instead."},
		{"a repeat", `{"persona_id":"jared","desk":"stealth-garage-1-1"}`, http.StatusConflict, "conflict", "Jared already has that desk."},
		{"a persona not on the floor", `{"persona_id":"dinesh","desk":"fife"}`, http.StatusConflict, "conflict", "Dinesh was sent home."},
		{"an unknown persona", `{"persona_id":"nobody","desk":"fife"}`, http.StatusNotFound, "not_found", ""},
		{"an unknown member", `{"persona_id":"jared","desk":"fife","extra":1}`, http.StatusBadRequest, "invalid", ""},
	}
	for _, c := range cases {
		code, message, _ := h.refusal(t, "persona.set_desk", c.payload, c.status)
		require.Equal(t, c.code, code, c.name)
		if c.message != "" {
			require.Equal(t, c.message, message, c.name)
		}
	}
	requireDesk(t, "stealth-garage-1-1", h.desks(t)["jared"])

	resp := h.send(t, "persona.set_desk", `{"persona_id":"jared","desk":null}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Nil(t, h.desks(t)["jared"])
	resp = h.send(t, "persona.set_desk", `{"persona_id":"richard","desk":null}`)
	require.Equal(t, http.StatusConflict, resp.StatusCode, "null means automatic and richard already is")
	code, message, field := h.refusal(t, "persona.set_desk", `{"persona_id":"richard"}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.Equal(t, "desk", field)
	require.Contains(t, message, "null")
	_, _, field = h.refusal(t, "persona.set_desk", `{"persona_id":"richard","desk":7}`, http.StatusBadRequest)
	require.Equal(t, "desk", field)
}

func TestPersonaSwapDesks_ExchangesTwoPersonasDesksAndRefusesTheRest(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "persona.swap_desks", `{"a":"dinesh","b":"jared"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[commandResult[struct {
		Personas []deskShape `json:"personas"`
	}]](t, resp).Result
	require.Equal(t, []deskShape{{ID: "dinesh", Desk: new("stealth-garage-1-2")}, {ID: "jared", Desk: new("stealth-garage-1-1")}}, got.Personas)
	desks := h.desks(t)
	requireDesk(t, "stealth-garage-1-2", desks["dinesh"])
	requireDesk(t, "stealth-garage-1-1", desks["jared"])

	_, message, _ := h.refusal(t, "persona.swap_desks", `{"a":"erlich","b":"jared"}`, http.StatusConflict)
	require.Equal(t, "The host sits at the host desk.", message)
	_, message, _ = h.refusal(t, "persona.swap_desks", `{"a":"jared","b":"jared"}`, http.StatusConflict)
	require.Equal(t, "Pick two different people to swap.", message)
	code, _, _ := h.refusal(t, "persona.swap_desks", `{"a":"jared","b":"nobody"}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
	require.Equal(t, desks, h.desks(t), "refused swaps change nothing")
}

func TestPersonaHire_WithADeskSeatsTheHireAndRefusesAnOccupiedDesk(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"gilfoyle"}`).StatusCode)

	_, message, _ := h.refusal(t, "persona.hire", `{"persona_id":"gilfoyle","desk":"stealth-garage-1-1"}`, http.StatusConflict)
	require.Equal(t, "Dinesh sits there. Pick a free desk.", message)
	code, _, _ := h.refusal(t, "persona.hire", `{"persona_id":"gilfoyle","desk":"nowhere"}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.NotContains(t, h.desks(t), "gilfoyle")

	resp := h.send(t, "persona.hire", `{"persona_id":"gilfoyle","desk":"stealth-garage-3-4"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	requireDesk(t, "stealth-garage-3-4", h.desks(t)["gilfoyle"])
}

func TestPersonaDeskCommands_AreCapabilitiesAndNeedTheSameGuardsAsEveryCommand(t *testing.T) {
	h := start(t)
	h.login(t)
	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))
	require.Contains(t, got.Capabilities, "persona.set_desk")
	require.Contains(t, got.Capabilities, "persona.swap_desks")

	resp := h.do(t, http.MethodPost, "/api/v1/commands", `{"type":"persona.set_desk","payload":{"persona_id":"jared","desk":"fife"}}`, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k"})

	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Nil(t, h.desks(t)["jared"])
}
