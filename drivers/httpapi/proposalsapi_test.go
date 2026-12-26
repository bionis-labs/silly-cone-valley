package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type proposalNotes struct {
	mu      sync.Mutex
	written []string
}

func (n *proposalNotes) Find(context.Context, domain.PersonaID, domain.Note, time.Time) (domain.RecordID, bool, error) {
	return "", false, nil
}

func (n *proposalNotes) SaveAccepted(_ context.Context, persona domain.PersonaID, _ domain.RunID, note domain.Note, _ time.Time) (domain.RecordID, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.written = append(n.written, note.Title())
	return domain.RecordID(fmt.Sprintf("personas/%s/notes/20261203-093000-%d", persona, len(n.written))), nil
}

func (n *proposalNotes) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.written)
}

type proposalShape struct {
	ID        string  `json:"id"`
	PersonaID string  `json:"persona_id"`
	Title     string  `json:"title"`
	Text      string  `json:"text"`
	State     string  `json:"state"`
	DecidedAt *string `json:"decided_at"`
	RecordID  string  `json:"record_id"`
	Reason    string  `json:"reason"`
	Replayed  bool    `json:"replayed"`
}

type proposalsShape struct {
	AsOfSeq   uint64          `json:"as_of_seq"`
	Proposals []proposalShape `json:"proposals"`
	Limits    struct {
		PerPersona int `json:"per_persona"`
		Total      int `json:"total"`
	} `json:"limits"`
}

func (h *harness) proposalsList(t *testing.T) proposalsShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/note-proposals", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[proposalsShape](t, resp)
}

func (h *harness) proposeAs(t *testing.T, persona, title string) {
	t.Helper()
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_memory", fmt.Sprintf(`{"persona_id":%q,"notes_proposals":true}`, persona)).StatusCode)
	_, err := h.memory.Remember(t.Context(), domain.PersonaID(persona), "run-1", title, "Ask for a failing test first.")
	require.NoError(t, err)
}

func TestNoteProposals_TheSwitchHoldsANoteAndTheSnapshotListsItForTheOwner(t *testing.T) {
	h := start(t)
	h.login(t)

	set := h.send(t, "persona.set_memory", `{"persona_id":"gilfoyle","notes_proposals":true}`)
	require.Equal(t, http.StatusOK, set.StatusCode)
	require.Equal(t, "proposals", decode[commandResult[struct {
		Mode string `json:"notes_mode"`
	}]](t, set).Result.Mode)
	_, err := h.memory.Remember(t.Context(), "gilfoyle", "run-1", "Reviews", "Ask for a failing test first.")
	require.NoError(t, err)

	got := h.proposalsList(t)
	require.Len(t, got.Proposals, 1)
	require.Equal(t, "pending", got.Proposals[0].State)
	require.Equal(t, "Reviews", got.Proposals[0].Title)
	require.Equal(t, "gilfoyle", got.Proposals[0].PersonaID)
	require.Equal(t, domain.MaxPendingProposalsPerPersona, got.Limits.PerPersona)
	require.Equal(t, domain.MaxPendingProposals, got.Limits.Total)
	require.Zero(t, h.notes.count(), "nothing was written")
	require.Equal(t, "proposals", h.detail(t, "gilfoyle").NotesMode)
	require.Equal(t, "at_once", h.detail(t, "dinesh").NotesMode)
}

func TestNoteProposals_SetMemoryTakesEitherSwitchAndNeedsOne(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Equal(t, http.StatusOK, h.send(t, "persona.set_memory", `{"persona_id":"gilfoyle","notes_proposals":true}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_memory", `{"persona_id":"gilfoyle","notes_enabled":false}`).StatusCode)
	require.Equal(t, "off", h.detail(t, "gilfoyle").NotesMode)
	require.True(t, h.detail(t, "gilfoyle").NotesProposals, "the hold is remembered while notes are off")
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_memory", `{"persona_id":"gilfoyle","notes_enabled":true}`).StatusCode)
	require.Equal(t, "proposals", h.detail(t, "gilfoyle").NotesMode, "the choice to hold notes came back with the switch")
	_, _, field := h.refusal(t, "persona.set_memory", `{"persona_id":"gilfoyle"}`, http.StatusBadRequest)
	require.Equal(t, "notes_enabled", field)
}

func TestNoteProposals_AcceptWritesTheNoteOnceAndAReplayOfTheSameKeyOrANewKeyChangesNothing(t *testing.T) {
	h := start(t)
	h.login(t)
	h.proposeAs(t, "gilfoyle", "Reviews")
	id := h.proposalsList(t).Proposals[0].ID
	body := fmt.Sprintf(`{"type":"memory.accept","payload":{"proposal_id":%q}}`, id)

	first := h.command(t, "accept-1", body)
	replay := h.command(t, "accept-1", body)
	again := h.command(t, "accept-2", body)

	require.Equal(t, http.StatusOK, first.StatusCode)
	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "true", replay.Header.Get("Idempotent-Replayed"))
	got := decode[commandResult[proposalShape]](t, again).Result
	require.Equal(t, "accepted", got.State)
	require.True(t, got.Replayed)
	require.NotEmpty(t, got.RecordID)
	require.Equal(t, 1, h.notes.count())
	require.NotNil(t, h.proposalsList(t).Proposals[0].DecidedAt)
}

func TestNoteProposals_RejectKeepsTheReasonWritesNothingAndRefusesALaterAccept(t *testing.T) {
	h := start(t)
	h.login(t)
	h.proposeAs(t, "gilfoyle", "Reviews")
	id := h.proposalsList(t).Proposals[0].ID

	rejected := h.send(t, "memory.reject", fmt.Sprintf(`{"proposal_id":%q,"reason":"Too vague."}`, id))
	code, _, _ := h.refusal(t, "memory.accept", fmt.Sprintf(`{"proposal_id":%q}`, id), http.StatusConflict)

	require.Equal(t, http.StatusOK, rejected.StatusCode)
	require.Equal(t, "rejected", decode[commandResult[proposalShape]](t, rejected).Result.State)
	require.Equal(t, "conflict", code)
	require.Zero(t, h.notes.count())
	got := h.proposalsList(t).Proposals
	require.Equal(t, "Too vague.", got[0].Reason)
}

func TestNoteProposals_RefusalsAreStructured(t *testing.T) {
	h := start(t)
	h.login(t)
	h.proposeAs(t, "gilfoyle", "Reviews")
	id := h.proposalsList(t).Proposals[0].ID

	notFound, _, _ := h.refusal(t, "memory.accept", `{"proposal_id":"00000000-0000-4000-8000-000000000042"}`, http.StatusNotFound)
	badID, _, field := h.refusal(t, "memory.reject", `{"proposal_id":"nope"}`, http.StatusBadRequest)
	longReason, _, reasonField := h.refusal(t, "memory.reject", fmt.Sprintf(`{"proposal_id":%q,"reason":%q}`, id, strings.Repeat("a", 2001)), http.StatusBadRequest)
	_, _, _ = h.refusal(t, "memory.accept", fmt.Sprintf(`{"proposal_id":%q,"extra":1}`, id), http.StatusBadRequest)

	require.Equal(t, "not_found", notFound)
	require.Equal(t, "invalid", badID)
	require.Equal(t, "proposal_id", field)
	require.Equal(t, "invalid", longReason)
	require.Equal(t, "reason", reasonField)
}

func TestNoteProposals_OnlyTheSignedInOwnerReachesThemAndEveryGuardApplies(t *testing.T) {
	anon := start(t)
	require.Equal(t, http.StatusUnauthorized, anon.do(t, http.MethodGet, "/api/v1/snapshot/note-proposals", "", nil).StatusCode)
	for _, kind := range []string{"memory.accept", "memory.reject"} {
		body := fmt.Sprintf(`{"type":%q,"payload":{"proposal_id":"00000000-0000-4000-8000-000000000042"}}`, kind)
		require.Equal(t, http.StatusUnauthorized, anon.command(t, "anon-"+kind, body).StatusCode, kind)
	}
	h := start(t)
	h.login(t)
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))
	require.Subset(t, hello.Capabilities, []string{"memory.accept", "memory.reject", "snapshot.note_proposals"})

	for _, kind := range []string{"memory.accept", "memory.reject"} {
		body := fmt.Sprintf(`{"type":%q,"payload":{"proposal_id":"00000000-0000-4000-8000-000000000042"}}`, kind)
		evil := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "k"})
		require.Equal(t, http.StatusForbidden, evil.StatusCode, kind)
		noClient := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": h.origin, "Idempotency-Key": "k"})
		require.Equal(t, http.StatusForbidden, noClient.StatusCode, kind)
		noKey := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": h.origin, "X-SCV-Client": "1"})
		require.Equal(t, http.StatusBadRequest, noKey.StatusCode, kind)
	}
}
