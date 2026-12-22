package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type detailShape struct {
	ID        string  `json:"id"`
	Role      string  `json:"role"`
	ModelTier *string `json:"model_tier"`
	ModelName *string `json:"model_name"`
	Model     struct {
		Effective string `json:"effective"`
		Source    string `json:"source"`
		Setting   string `json:"setting"`
	} `json:"model"`
	Runtime        string  `json:"runtime"`
	NotesEnabled   bool    `json:"notes_enabled"`
	NotesMode      string  `json:"notes_mode"`
	NotesProposals bool    `json:"notes_proposals"`
	OwnSetup       bool    `json:"own_setup"`
	Chrome         *string `json:"chrome"`
	ChromeEveryone bool    `json:"chrome_everyone"`
}

func (h *harness) detail(t *testing.T, id string) detailShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/persona/"+id, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[detailShape](t, resp)
}

func TestPersonaSnapshot_ShowsTheEffectiveModelAndWhereItComesFrom(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)

	host := h.detail(t, "erlich")
	builder := h.detail(t, "richard")
	custom := h.detail(t, "celeste")

	require.Nil(t, host.ModelTier)
	require.Equal(t, "opus", host.Model.Effective)
	require.Equal(t, "default", host.Model.Source, "nothing set SCV_MODEL_HOST")
	require.Equal(t, "model_host", host.Model.Setting)
	require.Equal(t, "sonnet", builder.Model.Effective)
	require.Equal(t, "role", builder.Model.Source, "the owner set SCV_MODEL_BUILDER")
	require.Equal(t, "model_builder", builder.Model.Setting)
	require.Equal(t, "sonnet", custom.Model.Effective, "a pm shares the builder group")
	require.True(t, host.NotesEnabled)
}

func TestPersonaSetModel_StoresTheTierAndTheAnswerAndTheSnapshotShowTheNewEffectiveModel(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "persona.set_model", `{"persona_id":"richard","tier":"deep"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	answer := decode[commandResult[detailShape]](t, resp).Result
	require.Equal(t, "deep", *answer.ModelTier)
	require.Equal(t, "opus-deep", answer.Model.Effective)
	require.Equal(t, "persona", answer.Model.Source)
	require.Equal(t, "model_deep", answer.Model.Setting)
	require.Equal(t, answer, h.detail(t, "richard"))

	resp = h.send(t, "persona.set_model", `{"persona_id":"richard","tier":null}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	back := h.detail(t, "richard")
	require.Nil(t, back.ModelTier)
	require.Equal(t, "sonnet", back.Model.Effective)
	require.Equal(t, "role", back.Model.Source)
}

func TestPersonaSetModel_ANamedModelReplacesTheTierAndNullGoesBackToTheRole(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_model", `{"persona_id":"richard","tier":"deep"}`).StatusCode)

	resp := h.send(t, "persona.set_model", `{"persona_id":"richard","model":"claude-haiku-4-5"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	answer := decode[commandResult[detailShape]](t, resp).Result
	require.Equal(t, "claude-haiku-4-5", *answer.ModelName)
	require.Nil(t, answer.ModelTier)
	require.Equal(t, "claude-haiku-4-5", answer.Model.Effective)
	require.Equal(t, "persona", answer.Model.Source)
	require.Empty(t, answer.Model.Setting)
	require.Equal(t, answer, h.detail(t, "richard"))

	require.Equal(t, http.StatusOK, h.send(t, "persona.set_model", `{"persona_id":"richard","model":null}`).StatusCode)
	back := h.detail(t, "richard")
	require.Nil(t, back.ModelName)
	require.Nil(t, back.ModelTier)
	require.Equal(t, "sonnet", back.Model.Effective)
}

func TestPersonaSetModel_RefusesANameThatIsNotAModelNameAndATierWithAName(t *testing.T) {
	h := start(t)
	h.login(t)

	for _, payload := range []string{
		`{"persona_id":"richard","model":"-p"}`,
		`{"persona_id":"richard","model":"--dangerously-skip-permissions"}`,
		`{"persona_id":"richard","model":"opus 4"}`,
		`{"persona_id":"richard","model":"opus\nhaiku"}`,
		`{"persona_id":"richard","model":""}`,
		`{"persona_id":"richard","model":7}`,
		`{"persona_id":"richard","tier":"fast","model":"haiku"}`,
	} {
		code, message, field := h.refusal(t, "persona.set_model", payload, http.StatusBadRequest)
		require.Equal(t, "invalid", code, payload)
		require.Equal(t, "model", field, payload)
		require.NotEmpty(t, message, payload)
	}
	require.Nil(t, h.detail(t, "richard").ModelName, "nothing refused was stored")
}

func TestPersonaSetSetup_TurnsTheOwnersClaudeSetupOnAndOffForAPackPersonaAndNeedsTheKey(t *testing.T) {
	h := start(t)
	h.login(t)
	require.False(t, h.detail(t, "gilfoyle").OwnSetup, "the cast starts without the owner's setup")

	resp := h.send(t, "persona.set_setup", `{"persona_id":"gilfoyle","own_setup":true}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.True(t, decode[commandResult[detailShape]](t, resp).Result.OwnSetup)
	require.True(t, h.detail(t, "gilfoyle").OwnSetup)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_setup", `{"persona_id":"gilfoyle","own_setup":false}`).StatusCode)
	require.False(t, h.detail(t, "gilfoyle").OwnSetup)
	_, _, field := h.refusal(t, "persona.set_setup", `{"persona_id":"gilfoyle"}`, http.StatusBadRequest)
	require.Equal(t, "own_setup", field)
	_, _, _ = h.refusal(t, "persona.set_setup", `{"persona_id":"nobody","own_setup":true}`, http.StatusNotFound)
}

func TestPersonaSetChrome_TakesOnOffAndNullAndNeedsTheKey(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Nil(t, h.detail(t, "gilfoyle").Chrome, "a persona starts on the default")
	for _, value := range []string{"on", "off"} {
		resp := h.send(t, "persona.set_chrome", `{"persona_id":"gilfoyle","chrome":"`+value+`"}`)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, &value, decode[commandResult[detailShape]](t, resp).Result.Chrome)
		require.Equal(t, &value, h.detail(t, "gilfoyle").Chrome)
	}
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_chrome", `{"persona_id":"gilfoyle","chrome":null}`).StatusCode)
	require.Nil(t, h.detail(t, "gilfoyle").Chrome)
	for _, payload := range []string{`{"persona_id":"gilfoyle"}`, `{"persona_id":"gilfoyle","chrome":"maybe"}`, `{"persona_id":"gilfoyle","chrome":""}`, `{"persona_id":"gilfoyle","chrome":true}`} {
		code, message, field := h.refusal(t, "persona.set_chrome", payload, http.StatusBadRequest)
		require.Equal(t, "invalid", code, payload)
		require.Equal(t, "chrome", field, payload)
		want := "Chrome must be on, off or null."
		if payload == `{"persona_id":"gilfoyle"}` {
			want = "Send chrome, on, off or null. Null follows the setting for everyone."
		}
		require.Equal(t, "chrome: "+want, message, payload)
	}
	_, _, _ = h.refusal(t, "persona.set_chrome", `{"persona_id":"nobody","chrome":"on"}`, http.StatusNotFound)
}

func TestPersonaSnapshot_ShowsTheChromeSettingForEveryoneAsItIsNow(t *testing.T) {
	h := start(t)
	h.login(t)
	require.False(t, h.detail(t, "gilfoyle").ChromeEveryone)

	require.Equal(t, http.StatusOK, h.send(t, "settings.set", `{"key":"chrome","value":"on"}`).StatusCode)

	require.True(t, h.detail(t, "gilfoyle").ChromeEveryone)
	require.Nil(t, h.detail(t, "gilfoyle").Chrome)
}

func TestPersonaSetRuntime_SwitchesBetweenClaudeAndCodexAndRefusesAnythingElse(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, "claude", h.detail(t, "gilfoyle").Runtime)

	resp := h.send(t, "persona.set_runtime", `{"persona_id":"gilfoyle","runtime":"codex"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "codex", decode[commandResult[detailShape]](t, resp).Result.Runtime)
	require.Equal(t, "codex", h.detail(t, "gilfoyle").Runtime)
	_, _, field := h.refusal(t, "persona.set_runtime", `{"persona_id":"gilfoyle","runtime":"gemini"}`, http.StatusBadRequest)
	require.Equal(t, "runtime", field)
	_, _, _ = h.refusal(t, "persona.set_runtime", `{"persona_id":"nobody","runtime":"codex"}`, http.StatusNotFound)
}

func TestTeamSetRuntime_MovesEveryoneAndSavesTheDefaultForNewPeople(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "team.set_runtime", `{"runtime":"codex"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "codex", h.detail(t, "gilfoyle").Runtime)
	entries := decode[settingsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/settings", "", nil)).Entries
	var saved string
	for _, e := range entries {
		if e.Key == "default_runtime" {
			saved = e.Value
		}
	}
	require.Equal(t, "codex", saved)
	_, _, field := h.refusal(t, "team.set_runtime", `{"runtime":"gemini"}`, http.StatusBadRequest)
	require.Equal(t, "runtime", field)
}

func TestPersonaSetModel_TheHostMayChooseATierToo(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "persona.set_model", `{"persona_id":"erlich","tier":"fast"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "haiku", h.detail(t, "erlich").Model.Effective)
}

func TestPersonaSetModel_RefusesWhatIsNotATierAndNamesTheField(t *testing.T) {
	h := start(t)
	h.login(t)

	for _, payload := range []string{
		`{"persona_id":"richard","tier":"default"}`,
		`{"persona_id":"richard","tier":"medium"}`,
		`{"persona_id":"richard","tier":""}`,
		`{"persona_id":"richard","tier":7}`,
		`{"persona_id":"richard"}`,
	} {
		code, message, field := h.refusal(t, "persona.set_model", payload, http.StatusBadRequest)
		require.Equal(t, "invalid", code, payload)
		require.Equal(t, "tier", field, payload)
		require.NotEmpty(t, message, payload)
	}
	code, _, _ := h.refusal(t, "persona.set_model", `{"persona_id":"nobody","tier":"fast"}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
	_, _, _ = h.refusal(t, "persona.set_model", `{"persona_id":"richard","tier":"fast","extra":1}`, http.StatusBadRequest)
	require.Nil(t, h.detail(t, "richard").ModelTier, "nothing refused was stored")
}

func TestPersonaSetMemory_SwitchesNotesOffAndOnAndRequiresTheValue(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "persona.set_memory", `{"persona_id":"richard","notes_enabled":false}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.False(t, decode[commandResult[detailShape]](t, resp).Result.NotesEnabled)
	require.False(t, h.detail(t, "richard").NotesEnabled)
	require.True(t, h.detail(t, "gilfoyle").NotesEnabled, "only that persona changed")
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_memory", `{"persona_id":"richard","notes_enabled":true}`).StatusCode)
	require.True(t, h.detail(t, "richard").NotesEnabled)
	_, _, field := h.refusal(t, "persona.set_memory", `{"persona_id":"richard"}`, http.StatusBadRequest)
	require.Equal(t, "notes_enabled", field)
	_, _, _ = h.refusal(t, "persona.set_memory", `{"persona_id":"richard","notes_enabled":"no"}`, http.StatusBadRequest)
	code, _, _ := h.refusal(t, "persona.set_memory", `{"persona_id":"nobody","notes_enabled":false}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
}

func TestEditorCommands_AreListedAsCapabilitiesAndNeedTheSameGuardsAsEveryCommand(t *testing.T) {
	h := start(t)
	h.login(t)
	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))
	for _, name := range []string{"persona.set_model", "persona.set_memory", "persona.set_setup", "persona.set_chrome"} {
		require.Contains(t, got.Capabilities, name)
	}
	payloads := map[string]string{
		"persona.set_model":  `{"persona_id":"richard","tier":"fast"}`,
		"persona.set_memory": `{"persona_id":"richard","notes_enabled":false}`,
		"persona.set_setup":  `{"persona_id":"richard","own_setup":true}`,
		"persona.set_chrome": `{"persona_id":"richard","chrome":"on"}`,
	}

	for kind, payload := range payloads {
		body := fmt.Sprintf(`{"type":%q,"payload":%s}`, kind, payload)
		evil := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k"})
		require.Equal(t, http.StatusForbidden, evil.StatusCode, "%s with a foreign origin", kind)
		noClient := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": h.origin, "Idempotency-Key": "k"})
		require.Equal(t, http.StatusForbidden, noClient.StatusCode, "%s without the client header", kind)
		noKey := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": h.origin, "X-SCV-Client": "1"})
		require.Equal(t, http.StatusBadRequest, noKey.StatusCode, "%s without an idempotency key", kind)
	}
	require.Nil(t, h.detail(t, "richard").ModelTier)
	require.True(t, h.detail(t, "richard").NotesEnabled)
	require.False(t, h.detail(t, "richard").OwnSetup)
	require.Nil(t, h.detail(t, "richard").Chrome)
}

func TestEditorCommands_NeedTheSession(t *testing.T) {
	h := start(t)

	resp := h.send(t, "persona.set_model", `{"persona_id":"richard","tier":"fast"}`)

	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestPersonaSetModel_ARepeatedKeyAnswersTheSameWithoutWritingAgain(t *testing.T) {
	h := start(t)
	h.login(t)

	body := `{"type":"persona.set_model","payload":{"persona_id":"richard","tier":"deep"}}`
	first := h.command(t, "same-key", body)
	second := h.command(t, "same-key", body)

	require.Equal(t, http.StatusOK, first.StatusCode)
	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, http.StatusOK, second.StatusCode)
	require.Equal(t, "true", second.Header.Get("Idempotent-Replayed"))
}
