package httpapi_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
)

const knowledgeProject = "0b6f2c1e-4a7d-4c55-9a1e-2f8d5e7c9a10"

type knowledgePlaces struct{}

func (knowledgePlaces) Projects(context.Context) ([]knowledge.Project, error) {
	return []knowledge.Project{{ID: knowledgeProject, Name: "Storefront", Roots: []domain.RootID{"api", "web"}}}, nil
}

func (knowledgePlaces) Name(context.Context, domain.PersonaID) string { return "" }

func (knowledgePlaces) Researched(context.Context, string) bool { return false }

func knowledgeForTests(t *testing.T) *knowledge.Service {
	t.Helper()
	vault, err := vaultfs.Open(filepath.Join(t.TempDir(), "vault"), vaultfs.Git{PathEnv: os.Getenv("PATH"), Scratch: filepath.Join(t.TempDir(), "scratch")})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	return knowledge.New(vault, vault, knowledgePlaces{}, stubEnv{}).WithZone(time.UTC)
}

type knowledgeEntryShape struct {
	ID            string `json:"id"`
	Level         string `json:"level"`
	ProjectID     string `json:"project_id"`
	RootID        string `json:"root_id"`
	Title         string `json:"title"`
	Text          string `json:"text"`
	Status        string `json:"status"`
	Author        string `json:"author"`
	RetiredBy     string `json:"retired_by"`
	RetiredReason string `json:"retired_reason"`
	BaseHash      string `json:"base_hash"`
}

type knowledgeSavedShape struct {
	Entry       knowledgeEntryShape `json:"entry"`
	Change      string              `json:"change"`
	From        string              `json:"from"`
	Uncommitted string              `json:"uncommitted"`
}

type knowledgeListShape struct {
	Entries []knowledgeEntryShape `json:"entries"`
	Matched int                   `json:"matched"`
	Retired int                   `json:"retired"`
	Counts  []struct {
		Level  string `json:"level"`
		RootID string `json:"root_id"`
		Count  int    `json:"count"`
	} `json:"counts"`
}

type knowledgeDetailShape struct {
	Entry   knowledgeEntryShape `json:"entry"`
	History []struct {
		Commit  string `json:"commit"`
		Subject string `json:"subject"`
	} `json:"history"`
}

type knowledgeRefusal struct {
	Error struct {
		Code    string               `json:"code"`
		Message string               `json:"message"`
		Entry   *knowledgeEntryShape `json:"entry"`
	} `json:"error"`
}

func portPayload() map[string]any {
	return map[string]any{"level": "root", "project_id": knowledgeProject, "root_id": "api", "title": "API tests need Postgres on port 5433", "when": "Running the API tests", "text": "Use the `pg-test` container."}
}

func (h *harness) knowledgeCommand(t *testing.T, key, kind string, payload map[string]any) *http.Response {
	t.Helper()
	body, err := json.Marshal(map[string]any{"type": kind, "payload": payload})
	require.NoError(t, err)
	return h.command(t, key, string(body))
}

func (h *harness) keepEntry(t *testing.T, key string, payload map[string]any) knowledgeSavedShape {
	t.Helper()
	resp := h.knowledgeCommand(t, key, "knowledge.save", payload)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[knowledgeSavedShape]](t, resp).Result
}

func (h *harness) knowledgeList(t *testing.T, query string) knowledgeListShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/knowledge"+query, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[knowledgeListShape](t, resp)
}

func (h *harness) knowledgeEntry(t *testing.T, id string) knowledgeDetailShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/knowledge/"+id, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[knowledgeDetailShape](t, resp)
}

func TestKnowledgeSave_KeepsAnEntryAtOnceAsTheOwnerAndAReplayAnswersTheSame(t *testing.T) {
	h := startWithRecords(t, recordsSetup{knowledge: true})
	h.login(t)

	resp := h.knowledgeCommand(t, "keep-1", "knowledge.save", portPayload())
	require.Equal(t, http.StatusOK, resp.StatusCode, "no knowledge command is guarded")
	saved := decode[commandResult[knowledgeSavedShape]](t, resp).Result
	require.Equal(t, "created", saved.Change)
	require.Equal(t, "knowledge/"+knowledgeProject+"/api/api-tests-need-postgres-on-port-5433", saved.Entry.ID)
	require.Equal(t, "owner", saved.Entry.Author)
	require.Equal(t, "accepted", saved.Entry.Status)
	require.Empty(t, saved.Uncommitted)

	replay := h.knowledgeCommand(t, "keep-1", "knowledge.save", portPayload())
	require.Equal(t, http.StatusOK, replay.StatusCode)
	require.Equal(t, saved, decode[commandResult[knowledgeSavedShape]](t, replay).Result)
	other := portPayload()
	other["text"] = "Something else"
	require.Equal(t, "idempotency_key_reused", h.code(t, h.knowledgeCommand(t, "keep-1", "knowledge.save", other), http.StatusConflict))

	twice := h.knowledgeCommand(t, "keep-2", "knowledge.save", portPayload())
	require.Equal(t, http.StatusConflict, twice.StatusCode)
	refusal := decode[knowledgeRefusal](t, twice)
	require.Equal(t, "An entry with this title is already kept here; change it instead. Its id is "+saved.Entry.ID+".", refusal.Error.Message)
	require.Equal(t, saved.Entry.BaseHash, refusal.Error.Entry.BaseHash)

	listing := h.knowledgeList(t, "?project="+knowledgeProject)
	require.Len(t, listing.Entries, 1)
	require.Equal(t, "Use the `pg-test` container.", listing.Entries[0].Text)
	require.Len(t, listing.Counts, 1)
	require.Equal(t, "api", listing.Counts[0].RootID)
}

func TestKnowledgeSave_AChangeFromAnOlderVersionGetsTheConflictWithTheCurrentEntry(t *testing.T) {
	h := startWithRecords(t, recordsSetup{knowledge: true})
	h.login(t)
	saved := h.keepEntry(t, "keep", portPayload())
	change := portPayload()
	change["id"], change["base_hash"], change["text"] = saved.Entry.ID, saved.Entry.BaseHash, "Port 5433, after `make db`."
	changed := h.keepEntry(t, "change", change)
	require.Equal(t, "changed", changed.Change)

	stale := portPayload()
	stale["id"], stale["base_hash"], stale["text"] = saved.Entry.ID, saved.Entry.BaseHash, "Mine"
	resp := h.knowledgeCommand(t, "stale", "knowledge.save", stale)
	require.Equal(t, http.StatusConflict, resp.StatusCode)
	refusal := decode[knowledgeRefusal](t, resp)
	require.Equal(t, "conflict", refusal.Error.Code)
	require.Contains(t, refusal.Error.Message, "The owner changed this entry at ")
	require.Contains(t, refusal.Error.Message, " after you opened it. This is the current text; save again with your change on top of it.")
	require.Equal(t, "Port 5433, after `make db`.", refusal.Error.Entry.Text)
	require.Equal(t, changed.Entry.BaseHash, refusal.Error.Entry.BaseHash)

	move := portPayload()
	move["id"], move["base_hash"], move["level"], move["root_id"] = saved.Entry.ID, changed.Entry.BaseHash, "project", ""
	moved := h.keepEntry(t, "move", move)
	require.Equal(t, "moved", moved.Change)
	require.Equal(t, saved.Entry.ID, moved.From)
	require.Equal(t, "knowledge/"+knowledgeProject+"/api-tests-need-postgres-on-port-5433", moved.Entry.ID)

	long := portPayload()
	long["text"] = strings.Repeat("a", domain.MaxKnowledgeTextRunes+1)
	tooLong := h.knowledgeCommand(t, "long", "knowledge.save", long)
	require.Equal(t, http.StatusBadRequest, tooLong.StatusCode)
	require.Contains(t, decode[failure](t, tooLong).Error.Message, "The text is 1,501 characters; it may have at most 1,500.")
}

func TestKnowledgeRetireDeleteAndRestore_TheDeleteNamesItsCommitAndUndoBringsTheEntryBack(t *testing.T) {
	h := startWithRecords(t, recordsSetup{knowledge: true})
	h.login(t)
	saved := h.keepEntry(t, "keep", portPayload())

	retired := h.knowledgeCommand(t, "retire", "knowledge.retire", map[string]any{"id": saved.Entry.ID})
	require.Equal(t, http.StatusOK, retired.StatusCode, "the owner need not give a reason")
	require.Equal(t, "retired", decode[commandResult[knowledgeSavedShape]](t, retired).Result.Entry.Status)
	require.Empty(t, h.knowledgeList(t, "").Entries)
	withRetired := h.knowledgeList(t, "?retired=1")
	require.Len(t, withRetired.Entries, 1)
	require.Equal(t, 1, withRetired.Retired)
	require.Equal(t, "owner", withRetired.Entries[0].RetiredBy)

	restored := h.knowledgeCommand(t, "restore", "knowledge.restore", map[string]any{"id": saved.Entry.ID})
	require.Equal(t, http.StatusOK, restored.StatusCode)
	require.Equal(t, "accepted", decode[commandResult[knowledgeSavedShape]](t, restored).Result.Entry.Status)

	deleted := h.knowledgeCommand(t, "delete", "knowledge.delete", map[string]any{"id": saved.Entry.ID})
	require.Equal(t, http.StatusOK, deleted.StatusCode, "a delete needs no confirmation")
	gone := decode[commandResult[struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Commit string `json:"commit"`
	}]](t, deleted).Result
	require.Equal(t, saved.Entry.ID, gone.ID)
	require.Equal(t, "API tests need Postgres on port 5433", gone.Title)
	require.Len(t, gone.Commit, 40)
	require.Equal(t, "not_found", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/knowledge/"+saved.Entry.ID, "", nil), http.StatusNotFound))
	require.Equal(t, "not_found", h.code(t, h.knowledgeCommand(t, "delete-again", "knowledge.delete", map[string]any{"id": saved.Entry.ID}), http.StatusNotFound))

	undo := h.knowledgeCommand(t, "undo", "knowledge.restore", map[string]any{"id": saved.Entry.ID})
	require.Equal(t, http.StatusOK, undo.StatusCode)
	back := decode[commandResult[knowledgeSavedShape]](t, undo).Result
	require.Equal(t, "created", back.Change)
	require.Equal(t, "Use the `pg-test` container.", back.Entry.Text)
	detail := h.knowledgeEntry(t, saved.Entry.ID)
	require.Equal(t, "owner: restored knowledge API tests need Postgres on port 5433", detail.History[0].Subject)
	require.True(t, slices.ContainsFunc(detail.History, func(r struct {
		Commit  string `json:"commit"`
		Subject string `json:"subject"`
	}) bool {
		return r.Commit == gone.Commit
	}), "the history names the delete")
	diff := h.do(t, http.MethodGet, "/api/v1/snapshot/knowledge-diff/"+saved.Entry.ID+"?commit="+gone.Commit, "", nil)
	require.Equal(t, http.StatusOK, diff.StatusCode)
}

func TestKnowledgeSnapshot_RefusesAFilterItCannotRead(t *testing.T) {
	h := startWithRecords(t, recordsSetup{knowledge: true})
	h.login(t)
	require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/knowledge?level=folder", "", nil), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/knowledge?limit=x", "", nil), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/knowledge/decisions/2026-11-27-add-a-rate-limit", "", nil), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.knowledgeCommand(t, "bad", "knowledge.save", map[string]any{"level": "root", "title": "x", "text": "y"}), http.StatusBadRequest))
}
