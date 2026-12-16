package e2e_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type walkProposal struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	State    string `json:"state"`
	RecordID string `json:"record_id"`
	Reason   string `json:"reason"`
	Replayed bool   `json:"replayed"`
}

func proposalsOf(a *api) []walkProposal {
	var got struct {
		Proposals []walkProposal `json:"proposals"`
	}
	a.get("/api/v1/snapshot/note-proposals", &got)
	return got.Proposals
}

func TestProposalsWalk_ANoteFromAPersonaOnProposalsWaitsForTheOwnerAndSurvivesARestart(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	a := serveAPI(t, w)
	a.ok("persona.set_memory", `{"persona_id":"erlich","notes_proposals":true}`)
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"Rate limit","text":"The API allows 100 requests a minute."}`))
	w.awaitTurns(t, talk.RunID, 2)

	notes := filepath.Join(w.cfg.VaultDir(), "personas", "erlich", "notes", "*.md")
	files, err := filepath.Glob(notes)
	require.NoError(t, err)
	require.Empty(t, files, "nothing is written to the vault before the owner accepts")
	waiting := proposalsOf(a)
	require.Len(t, waiting, 1)
	require.Equal(t, walkProposal{ID: waiting[0].ID, Title: "Rate limit", State: "pending"}, waiting[0])

	w.restart(t)
	a2 := serveAPI(t, w)
	require.Equal(t, waiting, proposalsOf(a2), "the proposal is in the database, so a restart keeps it")
}

func TestProposalsWalk_AcceptingWritesOneCommittedNoteTheOwnerDecidedAndASecondAcceptWritesNothing(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	a := serveAPI(t, w)
	a.ok("persona.set_memory", `{"persona_id":"erlich","notes_proposals":true}`)
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)
	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"Rate limit","text":"The API allows 100 requests a minute."}`))
	w.awaitTurns(t, talk.RunID, 2)
	id := proposalsOf(a)[0].ID

	before := shell(t, w.cfg.VaultDir(), "git", "rev-list", "--count", "--all")
	first := a.ok("memory.accept", fmt.Sprintf(`{"proposal_id":%q}`, id))
	afterFirst := shell(t, w.cfg.VaultDir(), "git", "rev-list", "--count", "--all")
	second := a.ok("memory.accept", fmt.Sprintf(`{"proposal_id":%q}`, id))
	afterSecond := shell(t, w.cfg.VaultDir(), "git", "rev-list", "--count", "--all")
	require.Equal(t, strconv.Itoa(atoi(t, before)+1), afterFirst, "the accept made one commit")
	require.Equal(t, afterFirst, afterSecond, "the second accept made none")

	var accepted struct {
		Result walkProposal `json:"result"`
	}
	require.NoError(t, json.Unmarshal(first, &accepted))
	require.Equal(t, "accepted", accepted.Result.State)
	require.NotEmpty(t, accepted.Result.RecordID)
	var replayed struct {
		Result walkProposal `json:"result"`
	}
	require.NoError(t, json.Unmarshal(second, &replayed))
	require.True(t, replayed.Result.Replayed)
	require.Equal(t, accepted.Result.RecordID, replayed.Result.RecordID)
	files, err := filepath.Glob(filepath.Join(w.cfg.VaultDir(), "personas", "erlich", "notes", "*.md"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.Contains(t, string(raw), `author: "erlich"`)
	require.Contains(t, string(raw), `decided_by: "owner"`)
	require.Contains(t, string(raw), `run: "`+talk.RunID+`"`)
	require.Contains(t, string(raw), "The API allows 100 requests a minute.")
	commit := shell(t, w.cfg.VaultDir(), "git", "log", "--format=%an%n%s", "--", filepath.Join("personas", "erlich", "notes", filepath.Base(files[0])))
	require.Equal(t, "erlich\nnote: Rate limit", commit, "one commit, by the persona")
	require.Empty(t, shell(t, w.cfg.VaultDir(), "git", "status", "--porcelain"))

	var listing struct {
		Records []struct {
			Title  string `json:"title"`
			Author string `json:"author"`
		} `json:"records"`
	}
	eventually.Until(t, func() bool {
		a.get("/api/v1/snapshot/records?type=note", &listing)
		return len(listing.Records) == 1
	}, time.Minute, 50*time.Millisecond, "the accepted note is an ordinary record")
	require.Equal(t, "Rate limit", listing.Records[0].Title)
	require.Equal(t, "erlich", listing.Records[0].Author)
}

func TestProposalsWalk_RejectingWritesNothingAndThenAcceptingIsRefused(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	a := serveAPI(t, w)
	a.ok("persona.set_memory", `{"persona_id":"erlich","notes_proposals":true}`)
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)
	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"Rate limit","text":"The API allows 100 requests a minute."}`))
	w.awaitTurns(t, talk.RunID, 2)
	id := proposalsOf(a)[0].ID

	before := shell(t, w.cfg.VaultDir(), "git", "rev-list", "--count", "--all")
	a.ok("memory.reject", fmt.Sprintf(`{"proposal_id":%q,"reason":"Not worth keeping."}`, id))
	a.refused("memory.accept", fmt.Sprintf(`{"proposal_id":%q}`, id), 409, "conflict")
	require.Equal(t, before, shell(t, w.cfg.VaultDir(), "git", "rev-list", "--count", "--all"), "no commit was made")

	files, err := filepath.Glob(filepath.Join(w.cfg.VaultDir(), "personas", "erlich", "notes", "*.md"))
	require.NoError(t, err)
	require.Empty(t, files)
	require.Equal(t, []walkProposal{{ID: id, Title: "Rate limit", State: "rejected", Reason: "Not worth keeping."}}, proposalsOf(a))
}

func TestProposalsWalk_APersonaOnTheDefaultStillSavesAtOnce(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	a := serveAPI(t, w)
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"Rate limit","text":"The API allows 100 requests a minute."}`))
	w.awaitTurns(t, talk.RunID, 2)

	files, err := filepath.Glob(filepath.Join(w.cfg.VaultDir(), "personas", "erlich", "notes", "*.md"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Empty(t, proposalsOf(a))
}

func atoi(t *testing.T, text string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.TrimSpace(text))
	require.NoError(t, err)
	return n
}
