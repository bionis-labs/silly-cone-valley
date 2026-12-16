package httpapi_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func (h *harness) rosterEntry(t *testing.T, id string) map[string]any {
	t.Helper()
	raw := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil))
	for _, p := range raw["personas"].([]any) {
		persona := p.(map[string]any)
		if persona["id"] == id {
			return persona
		}
	}
	t.Fatalf("persona %q is not in the roster", id)
	return nil
}

func TestPersonaSetTitle_StoresTheTitleAndTheRosterAndThePersonaSnapshotCarryIt(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.NotContains(t, h.rosterEntry(t, "celeste"), "title", "a persona starts with no title")

	resp := h.send(t, "persona.set_title", `{"persona_id":"celeste","title":"  Chief of Vibes "}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	answer := decode[commandResult[map[string]any]](t, resp).Result
	require.Equal(t, "Chief of Vibes", answer["title"], "the title is trimmed")
	require.Equal(t, "Chief of Vibes", h.rosterEntry(t, "celeste")["title"])
	detail := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/celeste", "", nil))
	require.Equal(t, "Chief of Vibes", detail["title"])
	require.Equal(t, "Celeste", detail["name"], "the name is untouched")
	require.Equal(t, "Plain words.", detail["brief"], "and so is the brief")
}

func TestPersonaSetTitle_NullAndABlankTitleClearItAndAMissingKeyNeverDoes(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_title", `{"persona_id":"celeste","title":"Chief of Vibes"}`).StatusCode)

	code, message, field := h.refusal(t, "persona.set_title", `{"persona_id":"celeste"}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.Equal(t, "title", field)
	require.Contains(t, message, "Send a title, or null to remove it.")
	require.Equal(t, "Chief of Vibes", h.rosterEntry(t, "celeste")["title"], "a missing key does not clear")
	_, message, _ = h.refusal(t, "persona.set_title", `{"persona_id":"celeste","title":7}`, http.StatusBadRequest)
	require.Contains(t, message, "The title must be text, or null.")
	_, _, _ = h.refusal(t, "persona.set_title", `{"persona_id":"celeste","title":"x","motto":"y"}`, http.StatusBadRequest)

	require.Equal(t, http.StatusOK, h.send(t, "persona.set_title", `{"persona_id":"celeste","title":null}`).StatusCode)
	require.NotContains(t, h.rosterEntry(t, "celeste"), "title")
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_title", `{"persona_id":"celeste","title":"Again"}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_title", `{"persona_id":"celeste","title":"   "}`).StatusCode)
	require.NotContains(t, h.rosterEntry(t, "celeste"), "title", "a blank title is no title")
}

func TestPersonaSetTitle_ADecomposedLetterAndACompatibilityLetterAreStoredComposed(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)

	resp := h.send(t, "persona.set_title", `{"persona_id":"celeste","title":"Cafe\u0301 Lead"}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "Caf\u00e9 Lead", h.rosterEntry(t, "celeste")["title"])

	resp = h.send(t, "persona.set_title", `{"persona_id":"celeste","title":"\u212a team"}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "K team", h.rosterEntry(t, "celeste")["title"], "the Kelvin sign is stored as a K")
}

func TestPersonaSetTitle_AcceptsAnyScriptAnEmojiAndMarkupAsPlainText(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)

	for _, title := range []string{"Chief 🎉", "رئيس", "מנהל מוצר", "Шеф", "主任", "<img src=x onerror=alert(1)>", `Chief "of" Vibes`} {
		require.Equal(t, http.StatusOK, h.send(t, "persona.set_title", `{"persona_id":"celeste","title":`+strconv.Quote(title)+`}`).StatusCode, title)
		require.Equal(t, title, h.rosterEntry(t, "celeste")["title"])
	}
}

func TestPersonaSetTitle_RefusesWithASentenceThatNamesTheFieldAndChangesNothing(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_title", `{"persona_id":"celeste","title":"Keep Me"}`).StatusCode)

	for name, tc := range map[string]struct{ title, why string }{
		"too long":       {`"` + strings.Repeat("a", 41) + `"`, "at most 40 characters"},
		"a joiner":       {`"Chief\u200dVibes"`, "control, hidden"},
		"an unassigned":  {`"Chief\u0378Vibes"`, "control, hidden"},
		"a private use":  {`"Chief\ue000Vibes"`, "control, hidden"},
		"emoji only":     {`"\ud83c\udf89"`, "at least one letter or digit"},
		"a bidi marks":   {`"Chief \u202eVibes"`, "control, hidden"},
		"a zero width":   {`"Chief\u200bVibes"`, "control, hidden"},
		"a control":      {`"Chief\u0007Vibes"`, "control, hidden"},
		"a new line":     {`"Chief\nVibes"`, "control, hidden"},
		"two spaces":     {`"Chief  Vibes"`, "two spaces"},
		"only symbols":   {`"..."`, "at least one letter or digit"},
		"a persona name": {`"` + strings.Repeat("é", 41) + `"`, "at most 40 characters"},
	} {
		code, message, field := h.refusal(t, "persona.set_title", `{"persona_id":"celeste","title":`+tc.title+`}`, http.StatusBadRequest)
		require.Equal(t, "invalid", code, name)
		require.Equal(t, "title", field, name)
		require.Contains(t, message, tc.why, name)
	}
	code, _, _ := h.refusal(t, "persona.set_title", `{"persona_id":"nobody","title":"Chief"}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
	require.Equal(t, "Keep Me", h.rosterEntry(t, "celeste")["title"], "a refused command changes nothing")
}

func TestPersonaSetProps_StoresThePropsInThePickersOrderAndTheSnapshotsCarryThem(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.NotContains(t, h.rosterEntry(t, "celeste"), "props")

	resp := h.send(t, "persona.set_props", `{"persona_id":"celeste","props":["books","plant","mug"]}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	answer := decode[commandResult[map[string]any]](t, resp).Result
	require.Equal(t, []any{"plant", "mug", "books"}, answer["props"])
	require.Equal(t, []any{"plant", "mug", "books"}, h.rosterEntry(t, "celeste")["props"])
	detail := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/celeste", "", nil))
	require.Equal(t, []any{"plant", "mug", "books"}, detail["props"])

	require.Equal(t, http.StatusOK, h.send(t, "persona.set_props", `{"persona_id":"celeste","props":[]}`).StatusCode)
	require.NotContains(t, h.rosterEntry(t, "celeste"), "props", "an empty list clears")
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_props", `{"persona_id":"celeste","props":["lamp"]}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_props", `{"persona_id":"celeste","props":null}`).StatusCode)
	require.NotContains(t, h.rosterEntry(t, "celeste"), "props", "null clears too")
}

func TestPersonaSetProps_RefusesAMissingKeyUnknownDuplicateAndTooManyAndChangesNothing(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_props", `{"persona_id":"celeste","props":["frame"]}`).StatusCode)

	code, message, field := h.refusal(t, "persona.set_props", `{"persona_id":"celeste"}`, http.StatusBadRequest)
	require.Equal(t, "invalid", code)
	require.Equal(t, "props", field)
	require.Contains(t, message, "Send a list of props, or null to remove them.")
	_, message, _ = h.refusal(t, "persona.set_props", `{"persona_id":"celeste","props":"plant"}`, http.StatusBadRequest)
	require.Contains(t, message, "The props must be a list of prop ids, or null.")
	for name, tc := range map[string]struct{ props, why string }{
		"unknown":   {`["rocket"]`, "not one of the desk props"},
		"duplicate": {`["mug","mug"]`, "picked once"},
		"five":      {`["plant","mug","lamp","figurine","frame"]`, "at most 4"},
		"text":      {`["<b>"]`, "not one of the desk props"},
	} {
		code, message, field := h.refusal(t, "persona.set_props", `{"persona_id":"celeste","props":`+tc.props+`}`, http.StatusBadRequest)
		require.Equal(t, "invalid", code, name)
		require.Equal(t, "props", field, name)
		require.Contains(t, message, tc.why, name)
	}
	code, _, _ = h.refusal(t, "persona.set_props", `{"persona_id":"nobody","props":["mug"]}`, http.StatusNotFound)
	require.Equal(t, "not_found", code)
	require.Equal(t, []any{"frame"}, h.rosterEntry(t, "celeste")["props"])
}

func TestPersonaSetTitleAndProps_ForAShowPersonaAndTheHost(t *testing.T) {
	h := start(t)
	h.login(t)
	for _, id := range []string{"richard", "erlich"} {
		require.Equal(t, http.StatusOK, h.send(t, "persona.set_title", `{"persona_id":"`+id+`","title":"Head of Snacks"}`).StatusCode, id)
		require.Equal(t, http.StatusOK, h.send(t, "persona.set_props", `{"persona_id":"`+id+`","props":["mug"]}`).StatusCode, id)
		entry := h.rosterEntry(t, id)
		require.Equal(t, "Head of Snacks", entry["title"], id)
		require.Equal(t, []any{"mug"}, entry["props"], id)
		require.NotEqual(t, "Head of Snacks", entry["name"], "a title never replaces a name")
	}
}

func TestPersonaSetTitleAndProps_AreListedAsCapabilitiesAndNeedTheOwnersSessionAndTheGuards(t *testing.T) {
	h := start(t)
	h.login(t)
	h.addCeleste(t)
	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))
	require.Contains(t, got.Capabilities, "persona.set_title")
	require.Contains(t, got.Capabilities, "persona.set_props")

	for _, body := range []string{
		`{"type":"persona.set_title","payload":{"persona_id":"celeste","title":"Hacked"}}`,
		`{"type":"persona.set_props","payload":{"persona_id":"celeste","props":["mug"]}}`,
	} {
		resp := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k"})
		require.Equal(t, http.StatusForbidden, resp.StatusCode, "another origin is refused")
	}
	require.NotContains(t, h.rosterEntry(t, "celeste"), "title")
	require.NotContains(t, h.rosterEntry(t, "celeste"), "props")
}

func TestPersonaSetTitleAndProps_WithNoSessionOrAWrongTokenAreUnauthorisedAndWriteNothing(t *testing.T) {
	h := start(t)
	headers := map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "k", "Content-Type": "application/json"}
	bodies := []string{
		`{"type":"persona.set_title","payload":{"persona_id":"richard","title":"Hacked"}}`,
		`{"type":"persona.set_props","payload":{"persona_id":"richard","props":["mug"]}}`,
	}
	for i, body := range bodies {
		headers["Idempotency-Key"] = "none-" + string(rune('a'+i))
		resp := h.do(t, http.MethodPost, "/api/v1/commands", body, headers)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		headers["Authorization"] = "Bearer not-the-launch-token"
		headers["Idempotency-Key"] = "wrong-" + string(rune('a'+i))
		resp = h.do(t, http.MethodPost, "/api/v1/commands", body, headers)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		delete(headers, "Authorization")
	}

	h.login(t)
	entry := h.rosterEntry(t, "richard")
	require.NotContains(t, entry, "title", "nothing was written")
	require.NotContains(t, entry, "props")
}

func TestPersonaSetTitleAndProps_ASentHomePersonaKeepsThemAndTheHirableListCarriesThemAndHiringBackKeepsThem(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_title", `{"persona_id":"dinesh","title":"Night Watch"}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_props", `{"persona_id":"dinesh","props":["lamp","books"]}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.dismiss", `{"persona_id":"dinesh"}`).StatusCode)

	raw := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/roster", "", nil))
	away := 0
	for _, entry := range raw["hirable"].([]any) {
		item := entry.(map[string]any)
		if item["id"] != "dinesh" {
			require.NotContains(t, item, "title")
			require.NotContains(t, item, "props")
			continue
		}
		away++
		require.Equal(t, "Night Watch", item["title"])
		require.Equal(t, []any{"lamp", "books"}, item["props"])
	}
	require.Equal(t, 1, away)
	detail := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/persona/dinesh", "", nil))
	require.Equal(t, true, detail["dismissed"])
	require.Equal(t, "Night Watch", detail["title"])
	require.Equal(t, http.StatusOK, h.send(t, "persona.hire", `{"persona_id":"dinesh"}`).StatusCode)
	back := h.rosterEntry(t, "dinesh")
	require.Equal(t, "Night Watch", back["title"])
	require.Equal(t, []any{"lamp", "books"}, back["props"])
}
