package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

type standupStub struct {
	mu       sync.Mutex
	drafts   []records.Draft
	indexing bool
	writeErr error
}

func (s *standupStub) Gather(context.Context, standup.Window) (standup.Gathered, error) {
	return standup.Gathered{}, nil
}

func (s *standupStub) List(context.Context, records.ListInput) (records.Listing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return records.Listing{Indexing: s.indexing, Records: []records.Entry{}}, nil
}

func (s *standupStub) Write(_ context.Context, in records.Draft) (records.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writeErr != nil {
		return records.View{}, s.writeErr
	}
	s.drafts = append(s.drafts, in)
	return records.View{ID: "standups/" + in.At.Format(time.DateOnly)}, nil
}

func (s *standupStub) written() []records.Draft {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]records.Draft(nil), s.drafts...)
}

func (h *harness) standupNow(t *testing.T, key string) *http.Response {
	t.Helper()
	return h.command(t, key, `{"type":"standup.write","payload":{}}`)
}

type standupResult struct {
	RecordID string `json:"record_id"`
}

func TestStandupWrite_WritesAnEngineStandupAndAnswersWithTheRecordID(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.standupNow(t, "standup-1")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[commandResult[standupResult]](t, resp)
	require.True(t, got.Accepted)
	drafts := h.standup.written()
	require.Len(t, drafts, 1)
	require.Equal(t, "standup", drafts[0].Type)
	require.Equal(t, "engine", drafts[0].Author)
	require.Equal(t, "standups/"+drafts[0].At.Format(time.DateOnly), got.Result.RecordID)
}

func TestStandupWrite_ARepeatedKeyReplaysTheAnswerAndWritesOnlyOneStandup(t *testing.T) {
	h := start(t)
	h.login(t)

	first := h.standupNow(t, "standup-twice")
	second := h.standupNow(t, "standup-twice")

	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "true", second.Header.Get("Idempotent-Replayed"))
	require.Equal(t, decode[commandResult[standupResult]](t, first).Result, decode[commandResult[standupResult]](t, second).Result)
	require.Len(t, h.standup.written(), 1)
}

func TestStandupWrite_AStandupThatCannotBeWrittenNowIsAConflictWithItsOwnCodeAndASentenceTheClientCanShow(t *testing.T) {
	h := start(t)
	h.login(t)
	h.standup.indexing = true

	resp := h.standupNow(t, "standup-busy")

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	failed := decode[failure](t, resp)
	require.Equal(t, "standup_unavailable", failed.Error.Code)
	require.Equal(t, "The vault is still being read. Try again in a moment.", failed.Error.Message)
	require.Empty(t, h.standup.written())
}

func TestStandupWrite_AFolderThatCannotHoldRecordsGivesTheVaultsReasonAsACapitalisedSentence(t *testing.T) {
	h := start(t)
	h.login(t)
	h.standup.writeErr = &domain.ConflictError{Reason: "the folder standups is a link or a file, so no record can be kept there. Replace it with a folder"}

	resp := h.standupNow(t, "standup-blocked")

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	failed := decode[failure](t, resp)
	require.Equal(t, "standup_unavailable", failed.Error.Code)
	require.Equal(t, "The folder standups is a link or a file, so no record can be kept there. Replace it with a folder.", failed.Error.Message)
}

func TestStandupWrite_AFailureTheEngineHasNoSentenceForIsAConflictThatPointsToTheLogAndNeverCarriesItsText(t *testing.T) {
	h := start(t)
	h.login(t)
	h.standup.writeErr = errors.New("write /Users/someone/vault/standups/x.md: disk full")

	resp := h.standupNow(t, "standup-disk")

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	failed := decode[failure](t, resp)
	require.Equal(t, "standup_unavailable", failed.Error.Code)
	require.Equal(t, "The standup could not be written. The engine log has the reason.", failed.Error.Message)
}

func TestStandupWrite_APayloadWithMembersIsInvalid(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.command(t, "standup-bad", `{"type":"standup.write","payload":{"title":"mine"}}`)

	require.Equal(t, "invalid", h.code(t, resp, http.StatusBadRequest))
	require.Empty(t, h.standup.written())
}

func TestStandupWrite_NeedsTheSessionAndTheCommandHeaders(t *testing.T) {
	h := start(t)

	unauthenticated := h.standupNow(t, "standup-no-session")
	h.login(t)
	noKey := h.do(t, http.MethodPost, "/api/v1/commands", `{"type":"standup.write","payload":{}}`, map[string]string{"Origin": h.origin, "X-SCV-Client": "1", "Content-Type": "application/json"})

	require.Equal(t, http.StatusUnauthorized, unauthenticated.StatusCode)
	require.Equal(t, http.StatusBadRequest, noKey.StatusCode)
	require.Empty(t, h.standup.written())
}
