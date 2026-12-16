package httpapi_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	editNote     = "personas/dinesh/notes/20261127-093000-rate-limit"
	editDecision = "decisions/2026-11-27-add-a-rate-limit"
	editResearch = "research/2026-11-26-compare-libraries"
)

type editedShape struct {
	Result struct {
		ID       string `json:"id"`
		BaseHash string `json:"base_hash"`
		Updated  string `json:"updated"`
		Revision *struct {
			Commit  string `json:"commit"`
			Author  string `json:"author"`
			Subject string `json:"subject"`
		} `json:"revision"`
		Uncommitted string `json:"uncommitted"`
	} `json:"result"`
}

type editFailure struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Field   string `json:"field"`
		Current *struct {
			BaseHash string `json:"base_hash"`
			HasText  bool   `json:"has_text"`
			Title    string `json:"title"`
			Body     string `json:"body"`
		} `json:"current"`
	} `json:"error"`
}

type openedRecord struct {
	Body     string `json:"body"`
	BaseHash string `json:"base_hash"`
	Editable bool   `json:"editable"`
	Record   struct {
		Title   string `json:"title"`
		Updated string `json:"updated"`
	} `json:"record"`
}

func (h *harness) openRecord(t *testing.T, id string) openedRecord {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/record/"+id, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[openedRecord](t, resp)
}

func (h *harness) editRecord(t *testing.T, key string, payload map[string]any) *http.Response {
	t.Helper()
	body, err := json.Marshal(map[string]any{"type": "record.edit", "payload": payload})
	require.NoError(t, err)
	return h.command(t, key, string(body))
}

func edit(id, hash, title, body string) map[string]any {
	return map[string]any{"id": id, "base_hash": hash, "title": title, "body": body}
}

func TestRecordEdit_SavesTheTitleAndBodyAndAnswersWithTheNewHashTheTimeAndTheRevision(t *testing.T) {
	h := start(t)
	h.login(t)
	opened := h.openRecord(t, editNote)
	require.True(t, opened.Editable)
	require.Len(t, opened.BaseHash, 64)

	resp := h.editRecord(t, "edit-1", edit(editNote, opened.BaseHash, "Rate limit, revised", "The API allows 200 requests a minute."))

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[editedShape](t, resp)
	require.Equal(t, editNote, got.Result.ID)
	require.NotEqual(t, opened.BaseHash, got.Result.BaseHash)
	require.NotEmpty(t, got.Result.Updated)
	require.NotNil(t, got.Result.Revision)
	require.Equal(t, "dinesh", got.Result.Revision.Author, "the fake history answers with its own revision")
	require.Empty(t, got.Result.Uncommitted)
	after := h.openRecord(t, editNote)
	require.Equal(t, "Rate limit, revised", after.Record.Title)
	require.Equal(t, "The API allows 200 requests a minute.", after.Body)
	require.Equal(t, got.Result.BaseHash, after.BaseHash)
	require.Equal(t, 1, h.vault.replaceCount())
}

func TestRecordEdit_ARepeatedKeyReplaysTheStoredAnswerAndWritesNothingMore(t *testing.T) {
	h := start(t)
	h.login(t)
	opened := h.openRecord(t, editDecision)

	first := h.editRecord(t, "edit-twice", edit(editDecision, opened.BaseHash, "Plan approved, again", "Ship it twice."))
	second := h.editRecord(t, "edit-twice", edit(editDecision, opened.BaseHash, "Plan approved, again", "Ship it twice."))

	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "true", second.Header.Get("Idempotent-Replayed"))
	require.Equal(t, decode[editedShape](t, first).Result, decode[editedShape](t, second).Result)
	require.Equal(t, 1, h.vault.replaceCount())
}

func TestRecordEdit_ANewKeyOnTheOldBaseHashAfterASaveIsAConflictThatCarriesTheSavedVersion(t *testing.T) {
	h := start(t)
	h.login(t)
	opened := h.openRecord(t, editNote)
	require.Equal(t, http.StatusOK, h.editRecord(t, "edit-a", edit(editNote, opened.BaseHash, "First", "first text")).StatusCode)

	resp := h.editRecord(t, "edit-b", edit(editNote, opened.BaseHash, "Second", "second text"))

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	failed := decode[editFailure](t, resp)
	require.Equal(t, "conflict", failed.Error.Code)
	require.NotNil(t, failed.Error.Current)
	require.True(t, failed.Error.Current.HasText)
	require.Equal(t, "First", failed.Error.Current.Title)
	require.Equal(t, "first text", failed.Error.Current.Body)
	require.Equal(t, h.openRecord(t, editNote).BaseHash, failed.Error.Current.BaseHash)
	require.Equal(t, 1, h.vault.replaceCount())
}

func TestRecordEdit_AConflictOverTheBodyCapCarriesOnlyTheHash(t *testing.T) {
	h := startWithRecords(t, recordsSetup{plant: func(v *recordsVault) {
		big, err := domain.ParseRecord(domain.RecordInput{
			ID: "decisions/2026-11-27-big", Type: "decision", Title: "Big", Status: "accepted", Author: "erlich", DecidedBy: "owner", Item: recordsGoal, Run: "none",
			Created: "2026-11-27T09:30:00Z", Updated: "2026-11-27T09:30:00Z", Body: strings.Repeat("x", domain.MaxRecordEditBodyBytes+100),
		})
		require.NoError(t, err)
		v.files[big.ID().Path()] = records.Found{ID: big.ID(), Path: big.ID().Path(), Record: big, Hash: fakeHash(big)}
	}})
	h.login(t)

	resp := h.editRecord(t, "edit-big", edit("decisions/2026-11-27-big", strings.Repeat("0", 64), "Mine", "mine"))

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	failed := decode[editFailure](t, resp)
	require.Equal(t, "conflict", failed.Error.Code)
	require.False(t, failed.Error.Current.HasText)
	require.Empty(t, failed.Error.Current.Body)
	require.Len(t, failed.Error.Current.BaseHash, 64)
}

func TestRecordEdit_AResearchRecordIsEditableAndStaysAnUntrustedResearchRecordAfterTheSave(t *testing.T) {
	h := start(t)
	h.login(t)
	opened := h.openRecord(t, editResearch)
	require.True(t, opened.Editable)

	resp := h.editRecord(t, "edit-research", edit(editResearch, opened.BaseHash, "Changed", "changed"))

	require.Equal(t, http.StatusOK, resp.StatusCode)
	after := decode[recordShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/record/"+editResearch, "", nil))
	require.True(t, after.Record.Untrusted)
	require.Equal(t, "research", after.Record.Type)
	require.Equal(t, "changed", after.Body)
	require.Equal(t, 1, h.vault.replaceCount())
}

func TestRecordEdit_AnUnreadableRecordIsReadOnlyAndAnUnknownOneIsNotFound(t *testing.T) {
	h := start(t)
	h.login(t)
	hash := strings.Repeat("a", 64)

	broken := h.editRecord(t, "edit-broken", edit("decisions/2026-11-27-broken", hash, "T", "b"))
	missing := h.editRecord(t, "edit-missing", edit("decisions/2026-11-27-nope", hash, "T", "b"))

	require.Equal(t, "read_only", h.code(t, broken, http.StatusConflict))
	require.Equal(t, "not_found", h.code(t, missing, http.StatusNotFound))
	require.Zero(t, h.vault.replaceCount())
}

func TestRecordEdit_EveryBadInputIsInvalidWithTheFieldThatIsWrong(t *testing.T) {
	h := start(t)
	h.login(t)
	hash := h.openRecord(t, editNote).BaseHash
	cases := map[string]map[string]any{
		"id":        edit("../escape", hash, "T", "b"),
		"base_hash": edit(editNote, "not-a-hash", "T", "b"),
		"title":     edit(editNote, hash, "one\ntwo", "b"),
		"body":      edit(editNote, hash, "T", "a\u0000b"),
	}
	for field, payload := range cases {
		resp := h.editRecord(t, "edit-bad-"+field, payload)

		require.Equal(t, http.StatusBadRequest, resp.StatusCode, field)
		failed := decode[editFailure](t, resp)
		require.Equal(t, "invalid", failed.Error.Code, field)
		require.Equal(t, field, failed.Error.Field)
	}
	require.Zero(t, h.vault.replaceCount())
}

func TestRecordEdit_ABodyOverTheCapIsTooLargeAndOneAtTheCapIsSaved(t *testing.T) {
	h := start(t)
	h.login(t)
	hash := h.openRecord(t, editNote).BaseHash

	over := h.editRecord(t, "edit-over", edit(editNote, hash, "T", strings.Repeat("x", domain.MaxRecordEditBodyBytes+1)))
	atCap := h.editRecord(t, "edit-cap", edit(editNote, hash, "T", strings.Repeat("x", domain.MaxRecordEditBodyBytes)))

	require.Equal(t, "too_large", h.code(t, over, http.StatusRequestEntityTooLarge))
	require.Equal(t, http.StatusOK, atCap.StatusCode)
	require.Equal(t, 1, h.vault.replaceCount())
}

func TestRecordEdit_OnlyTheFourFieldsAreAcceptedSoNoEngineFieldCanBeSent(t *testing.T) {
	h := start(t)
	h.login(t)
	hash := h.openRecord(t, editNote).BaseHash
	for _, extra := range []string{"status", "author", "created", "updated", "untrusted", "type", "item", "decided_by", "run", "path", "links", "id2"} {
		payload := edit(editNote, hash, "T", "b")
		payload[extra] = "x"

		resp := h.editRecord(t, "edit-extra-"+extra, payload)

		require.Equal(t, "invalid", h.code(t, resp, http.StatusBadRequest), extra)
	}
	missingTitle := h.command(t, "edit-short", fmt.Sprintf(`{"type":"record.edit","payload":{"id":%q,"base_hash":%q,"body":"b"}}`, editNote, hash))
	require.Equal(t, http.StatusBadRequest, missingTitle.StatusCode)
	require.Zero(t, h.vault.replaceCount())
}

func TestRecordEdit_NeedsTheSessionTheOriginTheClientHeaderAndAKeyAndOnlyPostReachesIt(t *testing.T) {
	h := start(t)
	body := `{"type":"record.edit","payload":{"id":"` + editNote + `","base_hash":"` + strings.Repeat("a", 64) + `","title":"T","body":"b"}}`
	headers := func(drop string) map[string]string {
		all := map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Idempotency-Key": "edit-guard", "Content-Type": "application/json"}
		delete(all, drop)
		return all
	}

	unauthenticated := h.do(t, http.MethodPost, "/api/v1/commands", body, headers(""))
	h.login(t)
	foreign := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "edit-foreign", "Content-Type": "application/json"})
	noClient := h.do(t, http.MethodPost, "/api/v1/commands", body, headers("X-SCV-Client"))
	noKey := h.do(t, http.MethodPost, "/api/v1/commands", body, headers("Idempotency-Key"))

	require.Equal(t, http.StatusUnauthorized, unauthenticated.StatusCode)
	require.Equal(t, http.StatusForbidden, foreign.StatusCode)
	require.Equal(t, http.StatusForbidden, noClient.StatusCode)
	require.Equal(t, http.StatusBadRequest, noKey.StatusCode)
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		require.Contains(t, []int{http.StatusMethodNotAllowed, http.StatusNotFound}, h.do(t, method, "/api/v1/commands", body, headers("")).StatusCode, method)
	}
	require.Zero(t, h.vault.replaceCount())
}

func TestRecordEdit_TheHelloNamesTheCommand(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	require.True(t, slices.Contains(got, "record.edit"))
}

func TestRecordEdit_TheSnapshotOfAnEditableRecordCarriesTheHashOfTheStoredFile(t *testing.T) {
	h := start(t)
	h.login(t)

	for id, editable := range map[string]bool{editNote: true, editDecision: true, "standups/2026-11-27": true, editResearch: true, "decisions/2026-11-27-broken": false} {
		got := h.openRecord(t, id)

		require.Equal(t, editable, got.Editable, id)
		require.Equal(t, h.vault.files[id+".md"].Hash, got.BaseHash, id)
	}
}

func TestRecordEdit_OnlyThisCommandMayCarryMoreThan64KBAndEveryOtherCommandRefusesIt(t *testing.T) {
	h := start(t)
	h.login(t)
	hash := h.openRecord(t, editNote).BaseHash

	other := h.command(t, "big-other", `{"type":"standup.write","payload":{"pad":"`+strings.Repeat("x", 70<<10)+`"}}`)
	renameBig := h.command(t, "big-rename", `{"type":"persona.rename","payload":{"persona_id":"dinesh","name":"`+strings.Repeat("x", 70<<10)+`"}}`)
	large := h.editRecord(t, "big-edit", edit(editNote, hash, "T", strings.Repeat("x", domain.MaxRecordEditBodyBytes)))

	require.Equal(t, "invalid", h.code(t, other, http.StatusBadRequest))
	failed := decode[failure](t, renameBig)
	require.Equal(t, "invalid", failed.Error.Code)
	require.Equal(t, "a command may be at most 64 KB", failed.Error.Message)
	require.Equal(t, http.StatusOK, large.StatusCode, "a 256 KB text is accepted by record.edit")
	tooBig := h.command(t, "huge-edit", `{"type":"record.edit","payload":{"id":"`+editNote+`","base_hash":"`+hash+`","title":"T","body":"`+strings.Repeat("x", 3<<20)+`"}}`)
	require.Equal(t, http.StatusBadRequest, tooBig.StatusCode, "and nothing is read past 2 MiB")
}
