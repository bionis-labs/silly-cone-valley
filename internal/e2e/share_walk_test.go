package e2e_test

import (
	"fmt"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type walkedShareFile struct {
	N     int    `json:"n"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Size  int    `json:"size"`
	URL   string `json:"url"`
	Pair  int    `json:"pair"`
	Side  string `json:"side"`
	Label string `json:"label"`
}

type walkedShare struct {
	ID        string            `json:"id"`
	PersonaID string            `json:"persona_id"`
	RunID     string            `json:"run_id"`
	TaskID    string            `json:"task_id"`
	Title     string            `json:"title"`
	Files     []walkedShareFile `json:"files"`
}

type walkedShares struct {
	Shares []walkedShare `json:"shares"`
}

func (f *floor) awaitShares(t *testing.T, query string, count int) []walkedShare {
	t.Helper()
	a := serveAPI(t, f.taskWorld)
	var listed walkedShares
	eventually.Until(t, func() bool {
		a.get("/api/v1/snapshot/shares"+query, &listed)
		return len(listed.Shares) >= count
	}, 2*time.Minute, 50*time.Millisecond, "%d shares are listed for %q", count, query)
	return listed.Shares
}

func TestShareWalk_APersonaSharesFourFilesInItsConversationAndTheOwnerReadsThemRemovesThemAndTheFilesGo(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	a := serveAPI(t, f.taskWorld)
	sent, err := f.b.Thread.Send(t.Context(), "dinesh", "fake:share go")
	require.NoError(t, err)

	listed := f.awaitShares(t, "?persona=dinesh", 1)
	share := listed[0]

	require.Equal(t, "Results", share.Title)
	require.Equal(t, sent.RunID, share.RunID)
	require.Empty(t, share.TaskID)
	require.Len(t, share.Files, 4)
	require.Equal(t, []string{"image", "markdown", "html", "file"}, []string{share.Files[0].Kind, share.Files[1].Kind, share.Files[2].Kind, share.Files[3].Kind})
	eventually.Until(t, func() bool {
		texts, _ := f.runTexts(t, sent.RunID)
		return hasText(texts, "Shared 4 files with the owner.")
	}, time.Minute, 20*time.Millisecond, "the tool answers at once with the count")
	var thread struct {
		Items []struct {
			Kind  string       `json:"kind"`
			Seq   uint64       `json:"seq"`
			Share *walkedShare `json:"share"`
		} `json:"items"`
	}
	a.get("/api/v1/snapshot/thread/dinesh", &thread)
	var cards int
	for _, item := range thread.Items {
		if item.Kind == "share" {
			cards++
			require.Equal(t, share.ID, item.Share.ID)
			require.NotZero(t, item.Seq)
		}
	}
	require.Equal(t, 1, cards, "the thread has one share card")
	for _, file := range share.Files {
		status, body := a.do(http.MethodGet, file.URL, "", false)
		require.Equal(t, http.StatusOK, status, file.Name)
		require.Len(t, body, file.Size, file.Name)
	}
	status, _ := a.do(http.MethodGet, share.Files[2].URL+"?frame=1", "", false)
	require.Equal(t, http.StatusOK, status)
	folder := filepath.Join(f.cfg.SharedDir(), share.ID)
	require.DirExists(t, folder)
	info, err := os.Stat(filepath.Join(folder, "1-shot.png"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o444), info.Mode().Perm())

	a.ok("share.remove", fmt.Sprintf(`{"share_id":%q}`, share.ID))

	require.NoDirExists(t, folder)
	status, _ = a.do(http.MethodGet, share.Files[0].URL, "", false)
	require.Equal(t, http.StatusNotFound, status)
	var after walkedShares
	a.get("/api/v1/snapshot/shares?persona=dinesh", &after)
	require.Empty(t, after.Shares)
	require.Equal(t, 1, f.eventsNamed(t, "share.added"))
	require.Equal(t, 1, f.eventsNamed(t, "share.removed"))
}

func TestShareWalk_ATaskRunSharesFilesFromItsWorktreeAndTheShareNamesTheTask(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")
	a := serveAPI(t, f.taskWorld)

	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, "fake:share go"))

	share := f.awaitShares(t, "?task="+f.tasks["x"].String(), 1)[0]
	require.Equal(t, first.Run, share.RunID)
	require.Equal(t, f.tasks["x"].String(), share.TaskID)
	status, picture := a.do(http.MethodGet, "/shared/ref?run="+first.Run+"&path=shot.png", "", false)
	require.Equal(t, http.StatusOK, status, "a picture in the run's folder is served by path while the folder lives")
	require.NotEmpty(t, picture)
	status, _ = a.do(http.MethodGet, "/shared/ref?run="+first.Run+"&path=notes.md", "", false)
	require.Equal(t, http.StatusNotFound, status)
	status, _ = a.do(http.MethodGet, "/shared/ref?run="+first.Run+"&path="+f.source+"/README.md", "", false)
	require.Equal(t, http.StatusBadRequest, status, "the owner's own checkout is not one of the run's folders")

	listing, err := f.b.Shares.List(t.Context(), "", f.tasks["x"].String())
	require.NoError(t, err)
	require.Len(t, listing.Shares, 1)
	content, err := f.b.Shares.Content(t.Context(), share.ID, "1", "shot.png")
	require.NoError(t, err)
	require.NoError(t, content.Body.Close())
}

func TestShareWalk_ATaskRunSharesABeforeAndAfterPairAndHalfAPairIsRefused(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")
	a := serveAPI(t, f.taskWorld)

	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, "fake:sharepair go"))

	eventually.Until(t, func() bool {
		texts, _ := f.runTexts(t, first.Run)
		said := strings.Join(texts, "\n")
		return strings.Contains(said, "Shared 1 before and after pair with the owner.") && strings.Contains(said, "has no after picture")
	}, 2*time.Minute, 20*time.Millisecond, "both calls are answered")
	var listed walkedShares
	a.get("/api/v1/snapshot/shares?task="+f.tasks["x"].String(), &listed)
	require.Len(t, listed.Shares, 1, "half a pair shares nothing")
	files := listed.Shares[0].Files
	require.Len(t, files, 2)
	for i, shade := range []uint8{40, 210} {
		side := []string{"before", "after"}[i]
		require.Equal(t, []any{1, side, "Settings, dark", "image"}, []any{files[i].Pair, files[i].Side, files[i].Label, files[i].Kind})
		status, body := a.do(http.MethodGet, files[i].URL, "", false)
		require.Equal(t, http.StatusOK, status, side)
		picture, err := png.Decode(strings.NewReader(string(body)))
		require.NoError(t, err, side)
		require.Equal(t, color.Gray{Y: shade}, color.GrayModel.Convert(picture.At(0, 0)), side)
	}
	require.Equal(t, 1, f.eventsNamed(t, "share.added"))
}
