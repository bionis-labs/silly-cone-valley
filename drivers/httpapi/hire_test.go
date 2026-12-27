package httpapi_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type hirableShape struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Dismissed bool   `json:"dismissed"`
}

type rosterShape struct {
	Personas []personaShape `json:"personas"`
	Hirable  []hirableShape `json:"hirable"`
}

func (h *harness) roster(t *testing.T) rosterShape {
	t.Helper()
	return decode[rosterShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil))
}

func TestPersonaDismiss_SendsSomeoneHomeAndTheRosterStopsListingThemButHistoryStillNamesThem(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	roster := h.roster(t)
	require.Len(t, roster.Personas, 16)
	for _, p := range roster.Personas {
		require.NotEqual(t, "dinesh", p.ID)
	}
	require.Contains(t, roster.Hirable, hirableShape{ID: "dinesh", Name: "Dinesh", Role: "builder", Dismissed: true})
	detail := decode[struct {
		Name      string `json:"name"`
		Dismissed bool   `json:"dismissed"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/dinesh", "", nil))
	require.Equal(t, "Dinesh", detail.Name)
	require.True(t, detail.Dismissed)
}

func TestPersonaDismiss_Refusals(t *testing.T) {
	h := start(t)
	h.login(t)

	code, message, _ := h.refusal(t, "persona.dismiss", `{"persona_id":"erlich"}`, http.StatusConflict)
	require.Equal(t, "conflict", code)
	require.Equal(t, "Make another persona host first.", message)
	code, _, _ = h.refusal(t, "persona.dismiss", `{"persona_id":"nobody"}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`).StatusCode)
	_, message, _ = h.refusal(t, "persona.dismiss", `{"persona_id":"dinesh"}`, http.StatusConflict)
	require.Equal(t, "Dinesh has already been sent home.", message)
	code, _, _ = h.refusal(t, "persona.dismiss", `{"persona_id":"dinesh","extra":1}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
}

func TestPersonaHire_BringsASentHomePersonaBackAndRefusesWhoIsAlreadyHere(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"gilfoyle"}`).StatusCode)

	resp := h.send(t, "persona.hire", `{"persona_id":"gilfoyle"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, personaShape{ID: "gilfoyle", Name: "Gilfoyle", Role: "reviewer"}, decode[commandResult[personaShape]](t, resp).Result)
	roster := h.roster(t)
	require.Len(t, roster.Personas, 17)
	require.Empty(t, roster.Hirable)
	_, message, _ := h.refusal(t, "persona.hire", `{"persona_id":"gilfoyle"}`, http.StatusConflict)
	require.Equal(t, "Gilfoyle is already on the floor.", message)
	code, _, _ := h.refusal(t, "persona.hire", `{"persona_id":"nobody"}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
}

func TestPersonaHire_AFullOfficeHasNoFreeDesk(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.add", `{"id":"ada","name":"Ada","role":"pm"}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.add", `{"id":"other","name":"Other","role":"pm"}`).StatusCode)

	_, message, _ := h.refusal(t, "persona.hire", `{"persona_id":"dinesh"}`, http.StatusConflict)

	require.Equal(t, "The office has no free desk.", message)
}

func TestRosterSnapshot_ListsTheCastNotYetHiredThenWhoWasSentHomeInTheShowsOrder(t *testing.T) {
	h := start(t)
	h.login(t)
	for _, id := range []string{"monica", "richard", "dinesh"} {
		require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"`+id+`"}`).StatusCode)
	}

	roster := h.roster(t)

	var ids []string
	for _, c := range roster.Hirable {
		ids = append(ids, c.ID)
	}
	require.Equal(t, []string{"richard", "dinesh", "monica"}, ids)
	require.True(t, slices.ContainsFunc(roster.Hirable, func(c hirableShape) bool { return c.Dismissed }))
}

func TestCapabilities_NameBothHiringCommands(t *testing.T) {
	h := start(t)

	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	require.Contains(t, hello.Capabilities, "persona.hire")
	require.Contains(t, hello.Capabilities, "persona.dismiss")
}

func (h *harness) seedInterruptedRun(t *testing.T, id, persona string) {
	t.Helper()
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace(t.TempDir())
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	started, _ := domain.StartRunInSession(runID, domain.PersonaID(persona), workspace, model, 0, false, "", false, time.Now())
	live, _, err := started.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, time.Now())
	require.NoError(t, err)
	interrupted, _, err := live.Interrupted(domain.InterruptEngineRestart, time.Now())
	require.NoError(t, err)
	require.NoError(t, h.store.SaveRun(t.Context(), interrupted))
}

func TestRunResume_ARunOfAPersonaSentHomeIsRefusedWithTheSentence(t *testing.T) {
	h := start(t)
	h.login(t)
	h.seedInterruptedRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "dinesh")
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`).StatusCode)

	code, message, _ := h.refusal(t, "run.resume", `{"run_id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}`, http.StatusConflict)

	require.Equal(t, "conflict", code)
	require.Equal(t, "Dinesh is not on the floor. Hire them back first.", message)
}
