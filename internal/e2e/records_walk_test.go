package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type decisionEntry struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Item   string `json:"item"`
}

type decisionListing struct {
	Records []decisionEntry `json:"records"`
	Counts  struct {
		Decision int `json:"decision"`
	} `json:"counts"`
}

func (w *taskWorld) decisions(t *testing.T, a *api, want int) decisionListing {
	t.Helper()
	var listing decisionListing
	eventually.Until(t, func() bool {
		a.get("/api/v1/snapshot/records?type=decision", &listing)
		return len(listing.Records) == want
	}, time.Minute, 50*time.Millisecond, "the vault lists %d decisions", want)
	return listing
}

func TestRecordsWalk_AnApprovedPlanIsOneDecisionOfTheGoalWithOneCommitByTheHost(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	a := serveAPI(t, w)
	submitted := w.submitGoal(t)
	w.awaitGoal(t, submitted.ID, "proposed")

	approved, err := w.b.Goal.Approve(t.Context(), submitted.ID)
	require.NoError(t, err)

	listing := w.decisions(t, a, 1)
	require.Equal(t, 1, listing.Counts.Decision)
	entry := listing.Records[0]
	require.Equal(t, "decision", entry.Type)
	require.Equal(t, submitted.ID, entry.Item)
	require.Equal(t, "erlich", entry.Author)
	require.Equal(t, "Plan approved: "+hostBrief, entry.Title)
	var one struct {
		Record struct {
			DecidedBy string `json:"decided_by"`
			Readable  bool   `json:"readable"`
		} `json:"record"`
		Body    string `json:"body"`
		History []struct {
			Author  string `json:"author"`
			Subject string `json:"subject"`
		} `json:"history"`
	}
	eventually.Until(t, func() bool {
		a.get("/api/v1/snapshot/record/"+entry.ID, &one)
		return len(one.History) == 1
	}, time.Minute, 50*time.Millisecond, "the decision's commit shows in its history")
	require.True(t, one.Record.Readable)
	require.Equal(t, "owner", one.Record.DecidedBy)
	require.Equal(t, "erlich", one.History[0].Author)
	require.Equal(t, "decision: Plan approved: "+hostBrief, one.History[0].Subject)
	require.Contains(t, one.Body, "> "+hostBrief)
	for _, key := range hostPlanKeys {
		require.Contains(t, one.Body, "- "+key+": "+hostPlanTitles[key]+".")
	}
	for _, p := range approved.Plan.Items {
		require.Contains(t, one.Body, "task "+p.Task)
	}
	commit := shell(t, w.cfg.VaultDir(), "git", "log", "--format=%an%n%s%n%(trailers:only,unfold)", "--", entry.ID+".md")
	require.Equal(t, 1, strings.Count(commit, "Silly-Cone-Valley-Persona:"))
	require.Contains(t, commit, "Silly-Cone-Valley-Persona: erlich")
	require.Contains(t, commit, "Silly-Cone-Valley-Item: "+submitted.ID)
	require.Contains(t, commit, "Silly-Cone-Valley-Run: none")
	require.Empty(t, shell(t, w.cfg.VaultDir(), "git", "status", "--porcelain"))
}

func (w *taskWorld) approvedAndCancelled(t *testing.T) decisionEntry {
	t.Helper()
	submitted := w.submitGoal(t)
	w.awaitGoal(t, submitted.ID, "proposed")
	_, err := w.b.Goal.Approve(t.Context(), submitted.ID)
	require.NoError(t, err)
	_, err = w.b.Goal.Cancel(t.Context(), submitted.ID)
	require.NoError(t, err)
	return w.decisions(t, serveAPI(t, w), 1).Records[0]
}

func (w *taskWorld) whileStopped(t *testing.T, change func()) {
	t.Helper()
	require.NoError(t, w.b.Drain(t.Context()))
	require.NoError(t, w.b.Close())
	change()
	w.open(t)
	select {
	case <-w.b.DecisionsCaughtUp():
	case <-time.After(time.Minute):
		t.Fatal("the catch-up of decisions never finished")
	}
}

func (w *taskWorld) decisionFiles(t *testing.T, folder string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(w.cfg.VaultDir(), folder, "*.md"))
	require.NoError(t, err)
	return files
}

func TestRecordsWalk_ADecisionTheOwnerDeletedStaysGoneAtEveryLaterStart(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	first := w.approvedAndCancelled(t)
	file := filepath.Join(w.cfg.VaultDir(), filepath.FromSlash(first.ID)+".md")

	w.whileStopped(t, func() { require.NoError(t, os.Remove(file)) })
	require.Equal(t, 0, w.decisions(t, serveAPI(t, w), 0).Counts.Decision)
	require.Empty(t, w.decisionFiles(t, "decisions"))
	w.whileStopped(t, func() {})

	require.Empty(t, w.decisionFiles(t, "decisions"))
	require.Equal(t, 0, w.decisions(t, serveAPI(t, w), 0).Counts.Decision)
}

func TestRecordsWalk_ADecisionTheOwnerMovedOutOfTheDecisionsFolderIsNotWrittenAgain(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	first := w.approvedAndCancelled(t)
	file := filepath.Join(w.cfg.VaultDir(), filepath.FromSlash(first.ID)+".md")
	archive := filepath.Join(w.cfg.VaultDir(), "archive")

	w.whileStopped(t, func() {
		require.NoError(t, os.MkdirAll(archive, 0o700))
		require.NoError(t, os.Rename(file, filepath.Join(archive, filepath.Base(file))))
	})
	w.whileStopped(t, func() {})

	require.Empty(t, w.decisionFiles(t, "decisions"))
	require.Len(t, w.decisionFiles(t, "archive"), 1)
	require.Equal(t, 0, w.decisions(t, serveAPI(t, w), 0).Counts.Decision)
}

func TestRecordsWalk_ADecisionWhoseWriteNeverLandedIsWrittenAtStartOnceFromTheHistoryAndNotAgainAtTheNextStart(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	first := w.approvedAndCancelled(t)
	vault := w.cfg.VaultDir()
	require.Equal(t, "2", shell(t, vault, "git", "rev-list", "--count", "HEAD"))

	w.whileStopped(t, func() { shell(t, vault, "git", "reset", "--quiet", "--hard", "HEAD~1") })

	listing := w.decisions(t, serveAPI(t, w), 1)
	require.Equal(t, first, listing.Records[0], "the missing decision is written again with the same id, goal and author")
	var one struct {
		Body string `json:"body"`
	}
	serveAPI(t, w).get("/api/v1/snapshot/record/"+first.ID, &one)
	require.Contains(t, one.Body, "This decision was written at start from the goal's history; erlich is the host now.")
	require.NotContains(t, one.Body, "proposed it")

	w.whileStopped(t, func() {})

	require.Len(t, w.decisionFiles(t, "decisions"), 1)
	require.Equal(t, 1, w.decisions(t, serveAPI(t, w), 1).Counts.Decision)
	require.Equal(t, "2", shell(t, vault, "git", "rev-list", "--count", "HEAD"))
}
