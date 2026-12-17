package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type threadShape struct {
	PersonaID   string `json:"persona_id"`
	Live        bool   `json:"live"`
	Chat        bool   `json:"chat"`
	Suggestions []struct {
		ID    string `json:"id"`
		Brief string `json:"brief"`
	} `json:"suggestions"`
	Items []struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	} `json:"items"`
}

type sentShape struct {
	MessageID string `json:"message_id"`
	RunID     string `json:"run_id"`
	Queued    bool   `json:"queued"`
}

func (h *harness) thread(t *testing.T, persona string) threadShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/thread/"+persona, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[threadShape](t, resp)
}

func TestThread_ATalkStartsTheChatRunAndShowsUpInThePersonasThread(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "thread.send", `{"persona_id":"erlich","text":"hello Erlich"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	sent := decode[commandResult[sentShape]](t, resp).Result
	require.NotEmpty(t, sent.RunID)
	require.False(t, sent.Queued)
	require.Len(t, h.desk(t).Runs, 1)
	view := h.thread(t, "erlich")
	require.Equal(t, "erlich", view.PersonaID)
	require.True(t, view.Live)
	require.True(t, view.Chat)
	require.Len(t, view.Items, 1)
	require.Equal(t, "owner", view.Items[0].Kind)
	require.Equal(t, "hello Erlich", view.Items[0].Text)
	require.Empty(t, h.thread(t, "dinesh").Items)
}

func TestThread_ANewConversationIsRefusedWhileThePersonaIsLive(t *testing.T) {
	h := start(t)
	h.login(t)
	h.startRun(t, "erlich")

	require.Equal(t, "run_busy", h.code(t, h.send(t, "persona.new_conversation", `{"persona_id":"erlich"}`), http.StatusConflict))
	require.Equal(t, http.StatusOK, h.send(t, "persona.new_conversation", `{"persona_id":"dinesh"}`).StatusCode)
}

func TestThread_RefusesAnEmptyMessageAnUnknownPersonaAndUnknownFields(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Equal(t, "invalid", h.code(t, h.send(t, "thread.send", `{"persona_id":"erlich","text":"  "}`), http.StatusBadRequest))
	require.Equal(t, "not_found", h.code(t, h.send(t, "thread.send", `{"persona_id":"nobody","text":"hi"}`), http.StatusNotFound))
	require.Equal(t, "invalid", h.code(t, h.send(t, "thread.send", `{"persona_id":"erlich","text":"hi","extra":1}`), http.StatusBadRequest))
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/thread/nobody", "", nil)
	require.Equal(t, "not_found", h.code(t, resp, http.StatusNotFound))
}

func TestThread_AHostSuggestionShowsInItsThreadAndTheOwnerAcceptsOrDismissesItByCommand(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	first, err := h.ideas.Suggest(t.Context(), "erlich", "Add a logo to the landing page", "")
	require.NoError(t, err)
	second, err := h.ideas.Suggest(t.Context(), "erlich", "Write the launch post", "")
	require.NoError(t, err)

	view := h.thread(t, "erlich")
	require.Len(t, view.Suggestions, 2)
	require.Equal(t, "Add a logo to the landing page", view.Suggestions[0].Brief)
	require.Empty(t, h.thread(t, "dinesh").Suggestions)

	resp := h.send(t, "suggestion.accept", fmt.Sprintf(`{"persona_id":"erlich","suggestion_id":%q,"project_id":%q}`, first.ID, project.ID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	started := decode[commandResult[goalShape]](t, resp).Result
	require.Equal(t, "planning", started.State)
	require.Equal(t, project.ID, started.ProjectID)
	resp = h.send(t, "suggestion.dismiss", fmt.Sprintf(`{"persona_id":"erlich","suggestion_id":%q}`, second.ID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Empty(t, h.thread(t, "erlich").Suggestions)
	require.Equal(t, "not_found", h.code(t, h.send(t, "suggestion.dismiss", fmt.Sprintf(`{"persona_id":"erlich","suggestion_id":%q}`, second.ID)), http.StatusNotFound))
	require.Equal(t, "invalid", h.code(t, h.send(t, "suggestion.accept", `{"persona_id":"erlich","suggestion_id":"x","project_id":"y"}`), http.StatusBadRequest))
}
