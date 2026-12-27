package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type activityProbe struct{ whileHeld func(id domain.PersonaID) }

type rosterActivity struct {
	runs  *run.Service
	goals *goal.Service
	store *memorydriver.Store
	probe *activityProbe
}

func (a rosterActivity) WhileIdle(ctx context.Context, ids []domain.PersonaID, do func() error) (bool, error) {
	if len(ids) == 0 {
		return true, do()
	}
	inner := false
	held, err := a.runs.WhileIdle(ids[0], func() error {
		if a.probe.whileHeld != nil {
			a.probe.whileHeld(ids[0])
		}
		var err error
		inner, err = a.WhileIdle(ctx, ids[1:], do)
		return err
	})
	return held && inner, err
}

func (a rosterActivity) Working(ctx context.Context, id domain.PersonaID) (bool, error) {
	_, held, err := a.runs.LiveOf(ctx, id)
	return held, err
}

func (a rosterActivity) WhileNotPlanning(ctx context.Context, do func() error) (bool, error) {
	return a.goals.WhileNotPlanning(ctx, do)
}

func (a rosterActivity) EngagementOf(ctx context.Context, id domain.PersonaID) (domain.Engagement, error) {
	board, err := a.store.Board(ctx)
	if err != nil {
		return domain.EngagementNone, err
	}
	rooms, err := a.store.Rooms(ctx, room.Filter{})
	if err != nil {
		return domain.EngagementNone, err
	}
	stopped, err := a.runs.Stopped(ctx)
	if err != nil {
		return domain.EngagementNone, err
	}
	return domain.EngagementOf(board.Tasks, rooms.Rooms, stopped, id), nil
}

type personaShape struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Custom bool   `json:"custom"`
	Brief  string `json:"brief"`
}

type hostSwapShape struct {
	NewHost personaShape `json:"new_host"`
	OldHost personaShape `json:"old_host"`
}

func (h *harness) refusal(t *testing.T, kind, payload string, status int) (code, message, field string) {
	t.Helper()
	resp := h.send(t, kind, payload)
	require.Equal(t, status, resp.StatusCode)
	got := decode[struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Field   string `json:"field"`
		} `json:"error"`
	}](t, resp)
	return got.Error.Code, got.Error.Message, got.Error.Field
}

func (h *harness) addCeleste(t *testing.T) personaShape {
	t.Helper()
	resp := h.send(t, "persona.add", `{"id":"celeste","name":"Celeste","role":"pm","brief":"Plain words."}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[personaShape]](t, resp).Result
}

func (h *harness) persona(t *testing.T, id string) personaShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/persona/"+id, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[personaShape](t, resp)
}

func TestPersonaAdd_AddsACustomPersonaAndKeepsTheBriefOutOfTheRoster(t *testing.T) {
	h := start(t)
	h.login(t)

	added := h.addCeleste(t)

	require.Equal(t, personaShape{ID: "celeste", Name: "Celeste", Role: "pm", Custom: true}, added)
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil)
	raw := decode[map[string]any](t, resp)
	personas := raw["personas"].([]any)
	require.Len(t, personas, 18)
	last := personas[17].(map[string]any)
	require.Equal(t, "celeste", last["id"])
	require.Equal(t, true, last["custom"])
	require.NotContains(t, last, "brief")
	require.Equal(t, false, personas[0].(map[string]any)["custom"])
	require.Equal(t, "Plain words.", h.persona(t, "celeste").Brief)
}

func TestPersonaAdd_Refusals(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.add", `{"id":"ada","name":"Ada","role":"pm"}`).StatusCode)

	code, message, _ := h.refusal(t, "persona.add", `{"id":"celeste","name":"Again","role":"pm"}`, http.StatusConflict)
	require.Equal(t, "conflict", code)
	require.Equal(t, "There is already a persona with that id.", message)

	code, message, _ = h.refusal(t, "persona.add", `{"id":"other","name":"Other","role":"pm"}`, http.StatusConflict)
	require.Equal(t, "conflict", code)
	require.Equal(t, "The office has no free desk.", message)
	require.Len(t, h.snapshot(t).Personas, 19)
}

func TestPersonaAdd_RefusesBadInput(t *testing.T) {
	h := start(t)
	h.login(t)
	tests := []struct {
		name    string
		payload string
		field   string
	}{
		{"host role", `{"id":"c","name":"C","role":"host"}`, "role"},
		{"unknown role", `{"id":"c","name":"C","role":"janitor"}`, "role"},
		{"empty name", `{"id":"c","name":" ","role":"pm"}`, "name"},
		{"bad id", `{"id":"Big Head","name":"C","role":"pm"}`, "persona_id"},
		{"empty id", `{"id":"","name":"C","role":"pm"}`, "persona_id"},
		{"brief over the limit", fmt.Sprintf(`{"id":"c","name":"C","role":"pm","brief":%q}`, strings.Repeat("x", 20001)), "brief"},
		{"brief with a control character", `{"id":"c","name":"C","role":"pm","brief":"a\u0000b"}`, "brief"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, field := h.refusal(t, "persona.add", tt.payload, http.StatusBadRequest)

			require.Equal(t, "invalid", code)
			require.Equal(t, tt.field, field)
		})
	}
	code, message, _ := h.refusal(t, "persona.add", `{"id":"c","name":"C","role":"host"}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.Contains(t, message, "Make host")
	require.Len(t, h.snapshot(t).Personas, 17)
}

func TestPersonaAdd_AcceptsTheBriefLimitExactly(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "persona.add", fmt.Sprintf(`{"id":"c","name":"C","role":"pm","brief":%q}`, strings.Repeat("é", 4000)))

	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestPersonaMakeHost_SwapsInOneStepAndTheOldHostKeepsItsName(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)

	resp := h.send(t, "persona.make_host", `{"persona_id":"celeste","old_host_role":"qa"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	swap := decode[commandResult[hostSwapShape]](t, resp).Result
	require.Equal(t, "host", swap.NewHost.Role)
	require.Equal(t, personaShape{ID: "erlich", Name: "Erlich", Role: "qa"}, swap.OldHost)
	hosts := 0
	for _, p := range decode[struct {
		Personas []personaShape `json:"personas"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil)).Personas {
		if p.Role == "host" {
			hosts++
			require.Equal(t, "celeste", p.ID)
		}
	}
	require.Equal(t, 1, hosts)
}

func TestPersonaMakeHost_TheOldHostTakesTheIncomingPersonasRoleByDefault(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "persona.make_host", `{"persona_id":"richard"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "architect", decode[commandResult[hostSwapShape]](t, resp).Result.OldHost.Role)
	back := h.send(t, "persona.make_host", `{"persona_id":"erlich"}`)
	require.Equal(t, http.StatusOK, back.StatusCode)
	swap := decode[commandResult[hostSwapShape]](t, back).Result
	require.Equal(t, "host", swap.NewHost.Role)
	require.Equal(t, "architect", swap.OldHost.Role)
}

func TestPersonaMakeHost_ARoleLeftWithNobodyIsRefusedWithTheNamesInTheSentence(t *testing.T) {
	h := start(t)
	h.login(t)

	code, message, _ := h.refusal(t, "persona.make_host", `{"persona_id":"richard","old_host_role":"pm"}`, http.StatusConflict)

	require.Equal(t, "conflict", code)
	require.Equal(t, "Richard is the only architect. Pick architect for Erlich, or add another architect first.", message)
	require.Equal(t, "host", h.persona(t, "erlich").Role)
}

func TestPersonaMakeHost_Refusals(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)

	code, message, _ := h.refusal(t, "persona.make_host", `{"persona_id":"erlich"}`, http.StatusConflict)
	require.Equal(t, "conflict", code)
	require.Equal(t, "Erlich is already the host.", message)
	h.refusal(t, "persona.make_host", `{"persona_id":"nobody"}`, http.StatusNotFound)
	_, _, field := h.refusal(t, "persona.make_host", `{"persona_id":"celeste","old_host_role":"host"}`, http.StatusBadRequest)
	require.Equal(t, "old_host_role", field)
	_, _, field = h.refusal(t, "persona.make_host", `{"persona_id":"celeste","old_host_role":"janitor"}`, http.StatusBadRequest)
	require.Equal(t, "old_host_role", field)
}

type pendingShape struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	NextRole  string `json:"next_role"`
	GoingHome bool   `json:"going_home"`
	HostSwap  *struct {
		OldHostRole string `json:"old_host_role"`
	} `json:"host_swap"`
	Suggestions []struct {
		ID    string `json:"id"`
		Brief string `json:"brief"`
	} `json:"suggestions"`
}

type waitingSwapShape struct {
	NewHost    pendingShape `json:"new_host"`
	OldHost    pendingShape `json:"old_host"`
	WaitingFor []string     `json:"waiting_for"`
}

func (h *harness) pendingOf(t *testing.T, id string) pendingShape {
	t.Helper()
	roster := decode[struct {
		Personas []pendingShape `json:"personas"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil))
	for _, p := range roster.Personas {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("%s is not on the floor", id)
	return pendingShape{}
}

func TestPersonaMakeHost_WaitsWhileTheHostHasALiveRunAndTheOwnerCanCancelIt(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	h.startRun(t, "erlich")

	resp := h.send(t, "persona.make_host", `{"persona_id":"celeste"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	swap := decode[commandResult[waitingSwapShape]](t, resp).Result
	require.Equal(t, []string{"Erlich"}, swap.WaitingFor)
	require.Equal(t, "pm", swap.NewHost.Role)
	require.Equal(t, "pm", swap.NewHost.HostSwap.OldHostRole)
	require.Equal(t, "host", h.persona(t, "erlich").Role)
	require.Equal(t, "pm", h.pendingOf(t, "celeste").HostSwap.OldHostRole)

	cancel := h.send(t, "persona.cancel_pending", `{"persona_id":"celeste"}`)

	require.Equal(t, http.StatusOK, cancel.StatusCode)
	require.Nil(t, decode[commandResult[pendingShape]](t, cancel).Result.HostSwap)
	require.Nil(t, h.pendingOf(t, "celeste").HostSwap)
	require.Equal(t, "pm", h.persona(t, "celeste").Role)
}

func TestPersonaMakeHost_SuggestionsWaitingForTheOwnerMoveToTheNewHost(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.Nil(t, h.pendingOf(t, "erlich").Suggestions, "no suggestions, no field")
	_, err := h.ideas.Suggest(t.Context(), "erlich", "Add a logo to the landing page", "")
	require.NoError(t, err)
	_, err = h.ideas.Suggest(t.Context(), "erlich", "Write the launch post", "")
	require.NoError(t, err)

	require.Len(t, h.pendingOf(t, "erlich").Suggestions, 2)

	resp := h.send(t, "persona.make_host", `{"persona_id":"celeste"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Nil(t, h.pendingOf(t, "erlich").Suggestions)
	waiting := h.pendingOf(t, "celeste").Suggestions
	require.Len(t, waiting, 2)
	require.Equal(t, "Add a logo to the landing page", waiting[0].Brief)
	dismissed := h.send(t, "suggestion.dismiss", fmt.Sprintf(`{"persona_id":"celeste","suggestion_id":%q}`, waiting[0].ID))
	require.Equal(t, http.StatusOK, dismissed.StatusCode)
}

func TestPersonaDismiss_WaitsForALiveRunAndTheOwnerCanCancelIt(t *testing.T) {
	h := start(t)
	h.login(t)
	h.startRun(t, "dinesh")

	resp := h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.True(t, decode[commandResult[pendingShape]](t, resp).Result.GoingHome)
	require.True(t, h.pendingOf(t, "dinesh").GoingHome)
	require.Len(t, h.roster(t).Personas, 17)

	cancel := h.send(t, "persona.cancel_pending", `{"persona_id":"dinesh"}`)

	require.Equal(t, http.StatusOK, cancel.StatusCode)
	require.False(t, h.pendingOf(t, "dinesh").GoingHome)
	code, message, _ := h.refusal(t, "persona.cancel_pending", `{"persona_id":"dinesh"}`, http.StatusConflict)
	require.Equal(t, "conflict", code)
	require.Equal(t, "Nothing is waiting for Dinesh any more.", message)
	gone := h.send(t, "persona.dismiss", `{"persona_id":"richard"}`)
	require.Equal(t, http.StatusOK, gone.StatusCode)
	_, message, _ = h.refusal(t, "persona.cancel_pending", `{"persona_id":"richard"}`, http.StatusConflict)
	require.Equal(t, "Richard was already sent home. Hire them to bring them back.", message)
	code, _, _ = h.refusal(t, "persona.cancel_pending", `{"persona_id":"nobody"}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
}

func TestPersonaSetRole_ChangesAFreePersonaAtOnceAndABusyOneWhenTheyFinish(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "persona.set_role", `{"persona_id":"richard","role":"builder"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "builder", decode[commandResult[pendingShape]](t, resp).Result.Role)
	require.Equal(t, "builder", h.persona(t, "richard").Role)
	require.Empty(t, h.pendingOf(t, "richard").NextRole)

	h.startRun(t, "dinesh")
	resp = h.send(t, "persona.set_role", `{"persona_id":"dinesh","role":"qa"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	waiting := decode[commandResult[pendingShape]](t, resp).Result
	require.Equal(t, "builder", waiting.Role)
	require.Equal(t, "qa", waiting.NextRole)
	require.Equal(t, "qa", h.pendingOf(t, "dinesh").NextRole)

	cancel := h.send(t, "persona.cancel_pending", `{"persona_id":"dinesh"}`)

	require.Equal(t, http.StatusOK, cancel.StatusCode)
	require.Empty(t, h.pendingOf(t, "dinesh").NextRole)
}

func TestPersonaSetRole_Refusals(t *testing.T) {
	h := start(t)
	h.login(t)

	_, message, _ := h.refusal(t, "persona.set_role", `{"persona_id":"erlich","role":"builder"}`, http.StatusConflict)
	require.Equal(t, "Erlich is the host. Make another persona host first.", message)
	h.refusal(t, "persona.set_role", `{"persona_id":"nobody","role":"builder"}`, http.StatusNotFound)
	for _, role := range []string{"host", "janitor", ""} {
		_, _, field := h.refusal(t, "persona.set_role", `{"persona_id":"richard","role":"`+role+`"}`, http.StatusBadRequest)
		require.Equal(t, "role", field)
	}
	require.Equal(t, "architect", h.persona(t, "richard").Role)
}

func TestPersonaSetBrief_ChangesACustomPersonasBriefOnly(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)

	resp := h.send(t, "persona.set_brief", `{"persona_id":"celeste","brief":"  New words. "}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "New words.", decode[commandResult[personaShape]](t, resp).Result.Brief)
	require.Equal(t, "New words.", h.persona(t, "celeste").Brief)
	resp = h.send(t, "persona.set_brief", `{"persona_id":"richard","brief":"Keep the plan short."}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "Keep the plan short.", h.persona(t, "richard").Brief)
	_, _, field := h.refusal(t, "persona.set_brief", fmt.Sprintf(`{"persona_id":"celeste","brief":%q}`, strings.Repeat("x", 20001)), http.StatusBadRequest)
	require.Equal(t, "brief", field)
}

func TestPersonaCommands_AreListedAsCapabilities(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	require.Subset(t, got.Capabilities, []string{"persona.add", "persona.make_host", "persona.set_brief", "snapshot.persona"})
	require.NotContains(t, got.Capabilities, "persona.set_access")
}

func TestPersonaCommands_NeedTheSameGuardsAsEveryCommand(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodPost, "/api/v1/commands", `{"type":"persona.add","payload":{"id":"c","name":"C","role":"pm"}}`, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k"})

	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Len(t, h.snapshot(t).Personas, 17)
}

func TestPersonaAdd_RefusesTheReservedIds(t *testing.T) {
	h := start(t)
	h.login(t)

	for _, id := range []string{"owner", "engine", "none"} {
		code, message, _ := h.refusal(t, "persona.add", fmt.Sprintf(`{"id":%q,"name":"Someone","role":"pm"}`, id), http.StatusConflict)

		require.Equal(t, "conflict", code, id)
		require.Equal(t, "That id is reserved.", message, id)
	}
	require.Len(t, h.snapshot(t).Personas, 17)
}

func TestPersonaMakeHost_AMessageSentWhileTheSwapHoldsTheHostsSlotIsQueuedAndTheSwapWaitsForItNotStartedOnTheOldRole(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	var sentDuring sentShape
	h.held.whileHeld = func(id domain.PersonaID) {
		if id != "erlich" {
			return
		}
		resp := h.send(t, "thread.send", fmt.Sprintf(`{"persona_id":%q,"text":"are you there?"}`, id))
		require.Equal(t, http.StatusOK, resp.StatusCode)
		sentDuring = decode[commandResult[sentShape]](t, resp).Result
	}

	resp := h.send(t, "persona.make_host", `{"persona_id":"celeste"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.True(t, sentDuring.Queued, "the message waited")
	require.Empty(t, sentDuring.RunID, "no run started on the old role")
	require.Empty(t, h.desk(t).Runs)
	require.Equal(t, []string{"Erlich"}, decode[commandResult[waitingSwapShape]](t, resp).Result.WaitingFor)
	require.Equal(t, "host", h.persona(t, "erlich").Role)
	require.Equal(t, "pm", h.pendingOf(t, "celeste").HostSwap.OldHostRole)
}
