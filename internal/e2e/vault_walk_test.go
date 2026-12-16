package e2e_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func TestVaultWalk_ANoteSavedInAChatRunIsARecordOnDiskThatNamesItsAuthorAndTheRun(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"Rate limit","text":"The API allows 100 requests a minute."}`))
	w.awaitTurns(t, talk.RunID, 2)

	files, err := filepath.Glob(filepath.Join(w.cfg.VaultDir(), "personas", "erlich", "notes", "*.md"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.Contains(t, string(raw), `type: "note"`)
	require.Contains(t, string(raw), `author: "erlich"`)
	require.Contains(t, string(raw), `run: "`+talk.RunID+`"`)
	require.Contains(t, string(raw), "The API allows 100 requests a minute.")
	commit := shell(t, w.cfg.VaultDir(), "git", "log", "--format=%an%n%s%n%(trailers:only,unfold)", "--", filepath.Join("personas", "erlich", "notes", filepath.Base(files[0])))
	require.Contains(t, commit, "erlich\nnote: Rate limit\n")
	require.Contains(t, commit, "Silly-Cone-Valley-Persona: erlich")
	require.Contains(t, commit, "Silly-Cone-Valley-Run: "+talk.RunID)
	require.Contains(t, commit, "Silly-Cone-Valley-Item: none")
	require.Empty(t, shell(t, w.cfg.VaultDir(), "git", "status", "--porcelain"))
}

func TestVaultWalk_ANoteSavedByAChatRunResumedAfterARestartNamesThatRun(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	w.restart(t)
	_, err = w.b.Run.Resume(t.Context(), talk.RunID)
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		detail, err := w.b.Run.Detail(t.Context(), talk.RunID, 0, 1)
		return err == nil && detail.Run.State == "live"
	}, time.Minute, 50*time.Millisecond, "the chat run is live again")
	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"After restart","text":"Still here."}`))

	pattern := filepath.Join(w.cfg.VaultDir(), "personas", "erlich", "notes", "*.md")
	eventually.Until(t, func() bool {
		files, err := filepath.Glob(pattern)
		return err == nil && len(files) == 1
	}, time.Minute, 50*time.Millisecond, "the resumed run saved its note")
	files, err := filepath.Glob(pattern)
	require.NoError(t, err)
	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.Contains(t, string(raw), `run: "`+talk.RunID+`"`)
}

func TestVaultWalk_ANoteSavedInAChatRunIsInTheRecordsSnapshotWithOneCommitByThePersona(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	a := serveAPI(t, w)
	talk, err := w.b.Thread.Send(t.Context(), "erlich", "hello Erlich")
	require.NoError(t, err)
	w.awaitTurns(t, talk.RunID, 1)

	require.NoError(t, w.b.Run.Send(t.Context(), talk.RunID, `fake:mcp memory_save {"title":"Rate limit","text":"The API allows 100 requests a minute."}`))
	w.awaitTurns(t, talk.RunID, 2)

	type entry struct {
		ID     string `json:"id"`
		Type   string `json:"type"`
		Title  string `json:"title"`
		Author string `json:"author"`
	}
	var listing struct {
		Indexing bool    `json:"indexing"`
		Vault    string  `json:"vault"`
		Records  []entry `json:"records"`
		Counts   struct {
			Note int `json:"note"`
		} `json:"counts"`
	}
	eventually.Until(t, func() bool {
		a.get("/api/v1/snapshot/records?type=note", &listing)
		return len(listing.Records) == 1
	}, time.Minute, 50*time.Millisecond, "the saved note is listed")
	require.Equal(t, entry{ID: listing.Records[0].ID, Type: "note", Title: "Rate limit", Author: "erlich"}, listing.Records[0])
	require.Equal(t, w.cfg.VaultDir(), listing.Vault)
	require.Equal(t, 1, listing.Counts.Note)
	var one struct {
		Record struct {
			Run      string `json:"run"`
			Readable bool   `json:"readable"`
		} `json:"record"`
		Body    string `json:"body"`
		History []struct {
			Author  string `json:"author"`
			Subject string `json:"subject"`
		} `json:"history"`
	}
	eventually.Until(t, func() bool {
		a.get("/api/v1/snapshot/record/"+listing.Records[0].ID, &one)
		return len(one.History) == 1
	}, time.Minute, 50*time.Millisecond, "the note's commit shows in its history")

	require.True(t, one.Record.Readable)
	require.Equal(t, talk.RunID, one.Record.Run)
	require.Equal(t, "The API allows 100 requests a minute.", one.Body)
	require.Equal(t, "erlich", one.History[0].Author)
	require.Equal(t, "note: Rate limit", one.History[0].Subject)
	var found struct {
		Records []entry `json:"records"`
	}
	a.get("/api/v1/snapshot/records?q=REQUESTS+a+minute", &found)
	require.Equal(t, []string{listing.Records[0].ID}, []string{found.Records[0].ID})
}
