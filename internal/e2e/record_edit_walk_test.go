package e2e_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type editableRecord struct {
	Record struct {
		Title   string `json:"title"`
		Updated string `json:"updated"`
	} `json:"record"`
	Body     string `json:"body"`
	BaseHash string `json:"base_hash"`
	Editable bool   `json:"editable"`
	History  []struct {
		Commit  string `json:"commit"`
		Author  string `json:"author"`
		Subject string `json:"subject"`
	} `json:"history"`
}

type editAnswer struct {
	Result struct {
		BaseHash string `json:"base_hash"`
		Revision *struct {
			Commit string `json:"commit"`
			Author string `json:"author"`
		} `json:"revision"`
	} `json:"result"`
}

func (a *api) editable(id string) editableRecord {
	a.t.Helper()
	var out editableRecord
	a.get("/api/v1/snapshot/record/"+id, &out)
	return out
}

func TestRecordEditWalk_AnOwnerEditIsSavedCommittedAsTheOwnerShownAsAChangeAndAConflictKeepsTheFilesText(t *testing.T) {
	t.Parallel()
	w, a := newAPIWorld(t, "floordemo")
	id := a.writeStandup()
	opened := a.editable(id)
	require.True(t, opened.Editable)
	require.Len(t, opened.BaseHash, 64)
	file := filepath.Join(w.cfg.VaultDir(), filepath.FromSlash(id)+".md")
	before, err := os.ReadFile(file)
	require.NoError(t, err)

	var saved editAnswer
	require.NoError(t, json.Unmarshal(a.ok("record.edit", fmt.Sprintf(`{"id":%q,"base_hash":%q,"title":"Standup, edited","body":"Edited by the owner."}`, id, opened.BaseHash)), &saved))

	after, err := os.ReadFile(file)
	require.NoError(t, err)
	require.NotEqual(t, opened.BaseHash, saved.Result.BaseHash)
	require.Equal(t, hashOfBytes(after), saved.Result.BaseHash)
	require.True(t, strings.HasSuffix(string(after), "---\n\nEdited by the owner.\n"))
	require.Contains(t, string(after), `title: "Standup, edited"`)
	frontMatter := func(b []byte) []string {
		var kept []string
		for _, line := range strings.Split(string(b[:strings.Index(string(b), "---\n\n")]), "\n") {
			if !strings.HasPrefix(line, "title:") && !strings.HasPrefix(line, "updated:") {
				kept = append(kept, line)
			}
		}
		return kept
	}
	require.Equal(t, frontMatter(before), frontMatter(after), "every engine-owned front matter line is as it was")
	log := shell(t, w.cfg.VaultDir(), "git", "log", "-1", "--format=%an|%ae|%s")
	require.Equal(t, "owner|owner@scv.local|owner: edited Standup, edited", log)
	require.Empty(t, shell(t, w.cfg.VaultDir(), "git", "status", "--porcelain"))
	require.NotNil(t, saved.Result.Revision)
	require.Equal(t, "owner", saved.Result.Revision.Author)

	page := a.editable(id)
	require.Equal(t, "Standup, edited", page.Record.Title)
	require.Equal(t, "Edited by the owner.", page.Body)
	require.Equal(t, saved.Result.BaseHash, page.BaseHash)
	require.Equal(t, saved.Result.Revision.Commit, page.History[0].Commit)
	var diff struct {
		Text string `json:"text"`
	}
	a.get("/api/v1/snapshot/record-diff/"+id+"?commit="+page.History[0].Commit, &diff)
	require.Contains(t, diff.Text, `+title: "Standup, edited"`)
	require.Contains(t, diff.Text, "+Edited by the owner.")

	byHand := string(after) + "\nAdded in Obsidian.\n"
	require.NoError(t, os.WriteFile(file, []byte(byHand), 0o644))
	status, body := a.do(http.MethodPost, "/api/v1/commands", fmt.Sprintf(`{"type":"record.edit","payload":{"id":%q,"base_hash":%q,"title":"Mine","body":"Mine."}}`, id, saved.Result.BaseHash), true)
	require.Equal(t, http.StatusConflict, status, string(body))
	var failed struct {
		Error struct {
			Code    string `json:"code"`
			Current struct {
				BaseHash string `json:"base_hash"`
				HasText  bool   `json:"has_text"`
				Body     string `json:"body"`
			} `json:"current"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(body, &failed))
	require.Equal(t, "conflict", failed.Error.Code)
	require.True(t, failed.Error.Current.HasText)
	require.Contains(t, failed.Error.Current.Body, "Added in Obsidian.")
	require.Equal(t, hashOfBytes([]byte(byHand)), failed.Error.Current.BaseHash)
	onDisk, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, byHand, string(onDisk), "the conflict wrote nothing")
	require.Contains(t, shell(t, w.cfg.VaultDir(), "git", "log", "-p", "--", id+".md"), "+Added in Obsidian.", "the conflict put the hand edit in the history before anything could replace it")

	var again editAnswer
	require.NoError(t, json.Unmarshal(a.ok("record.edit", fmt.Sprintf(`{"id":%q,"base_hash":%q,"title":"Mine","body":"Mine."}`, id, failed.Error.Current.BaseHash)), &again))
	require.Equal(t, "Mine.", a.editable(id).Body)
	history := shell(t, w.cfg.VaultDir(), "git", "log", "-p", "--", id+".md")
	require.Contains(t, history, "+Added in Obsidian.", "saving on top of the new base works and the hand edit is still in the history")
	require.Contains(t, history, "-Added in Obsidian.")
	require.Contains(t, history, "owner: edited Mine")
}

func TestRecordEditWalk_AnEngineFieldAnUnknownRecordAndABadHashAreRefused(t *testing.T) {
	t.Parallel()
	_, a := newAPIWorld(t, "floordemo")
	id := a.writeStandup()
	a.refused("record.edit", fmt.Sprintf(`{"id":%q,"base_hash":%q,"title":"T","body":"b","status":"draft"}`, id, strings.Repeat("a", 64)), http.StatusBadRequest, "invalid")
	a.refused("record.edit", fmt.Sprintf(`{"id":%q,"base_hash":%q,"title":"T","body":"b"}`, "research/2026-11-26-none", strings.Repeat("a", 64)), http.StatusNotFound, "not_found")
	a.refused("record.edit", fmt.Sprintf(`{"id":%q,"base_hash":"short","title":"T","body":"b"}`, id), http.StatusBadRequest, "invalid")
}

func hashOfBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
