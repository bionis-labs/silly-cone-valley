package httpapi_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sharefs"
)

const shareTask = "00000000-0000-4000-9000-000000000007"

type shareDisk struct {
	*sharefs.Store
	sharefs.Folders
}

type sharePlaces struct{ folders []string }

func (sharePlaces) OriginOf(_ context.Context, run domain.RunID) (domain.AskOrigin, error) {
	return domain.AskOrigin{Persona: "dinesh", Run: run, In: domain.AskedInTask, Task: shareTask}, nil
}

func (p sharePlaces) FoldersOf(context.Context, domain.RunID) ([]string, error) {
	return p.folders, nil
}

type shareFileShape struct {
	N     int    `json:"n"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Media string `json:"media"`
	Size  int    `json:"size"`
	Table bool   `json:"table"`
	URL   string `json:"url"`
}

type shareShape struct {
	ID        string           `json:"id"`
	PersonaID string           `json:"persona_id"`
	TaskID    string           `json:"task_id"`
	Title     string           `json:"title"`
	Note      string           `json:"note"`
	RemovedAt *string          `json:"removed_at"`
	Files     []shareFileShape `json:"files"`
}

type sharesShape struct {
	AsOfSeq uint64       `json:"as_of_seq"`
	Shares  []shareShape `json:"shares"`
}

var shareTestPNG = append([]byte("\x89PNG\r\n\x1a\n"), 1, 2, 3)

func (h *harness) plant(t *testing.T, name string, data []byte) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(h.shared, name), data, 0o644))
}

func (h *harness) shareFiles(t *testing.T) shareShape {
	t.Helper()
	h.plant(t, "shot.png", shareTestPNG)
	h.plant(t, "notes.md", []byte("# Notes\n"))
	h.plant(t, "page.html", []byte("<script>alert(1)</script>"))
	h.plant(t, "logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	h.plant(t, "data.bin", []byte{0, 1, 2})
	text, err := h.shares.Share(t.Context(), "run-1", domain.ShareRequest{Title: "Result", Note: "A note", Files: []string{"shot.png", "notes.md", "page.html", "logo.svg", "data.bin"}})
	require.NoError(t, err)
	require.Equal(t, "Shared 5 files with the owner.", text)
	listing := decode[sharesShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/shares", "", nil))
	require.Len(t, listing.Shares, 1)
	return listing.Shares[0]
}

func TestShares_SnapshotListsTheShareWithItsFilesAndTheirAddresses(t *testing.T) {
	h := start(t)
	h.login(t)

	share := h.shareFiles(t)

	require.Equal(t, "dinesh", share.PersonaID)
	require.Equal(t, shareTask, share.TaskID)
	require.Equal(t, "A note", share.Note)
	require.Equal(t, shareFileShape{N: 1, Name: "shot.png", Kind: "image", Media: "image/png", Size: len(shareTestPNG), URL: "/shared/" + share.ID + "/1/shot.png"}, share.Files[0])
	require.Equal(t, []string{"image", "markdown", "html", "svg", "file"}, []string{share.Files[0].Kind, share.Files[1].Kind, share.Files[2].Kind, share.Files[3].Kind, share.Files[4].Kind})
	filtered := decode[sharesShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/shares?persona=erlich", "", nil))
	require.Empty(t, filtered.Shares)
	byTask := decode[sharesShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/shares?task="+shareTask, "", nil))
	require.Len(t, byTask.Shares, 1)
}

func TestShares_ContentRouteSetsTheHeadersOfEachKind(t *testing.T) {
	h := start(t)
	h.login(t)
	share := h.shareFiles(t)
	get := func(file shareFileShape, query string) *http.Response {
		resp := h.do(t, http.MethodGet, file.URL+query, "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, file.Name)
		require.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"), file.Name)
		return resp
	}

	image := get(share.Files[0], "")
	require.Equal(t, "image/png", image.Header.Get("Content-Type"))
	require.Equal(t, "default-src 'none'; img-src 'self'; sandbox", image.Header.Get("Content-Security-Policy"))
	body, err := io.ReadAll(image.Body)
	require.NoError(t, err)
	require.Equal(t, shareTestPNG, body)
	require.Empty(t, image.Header.Get("Content-Disposition"))

	markdown := get(share.Files[1], "")
	require.Equal(t, "text/plain; charset=utf-8", markdown.Header.Get("Content-Type"))
	require.Equal(t, "default-src 'none'; sandbox", markdown.Header.Get("Content-Security-Policy"))

	svg := get(share.Files[3], "")
	require.Equal(t, "image/svg+xml", svg.Header.Get("Content-Type"))
	require.Contains(t, svg.Header.Get("Content-Security-Policy"), "sandbox")
	require.NotContains(t, svg.Header.Get("Content-Security-Policy"), "allow-scripts")

	source := get(share.Files[2], "")
	require.Equal(t, "text/plain; charset=utf-8", source.Header.Get("Content-Type"))
	require.Equal(t, "default-src 'none'; sandbox", source.Header.Get("Content-Security-Policy"))

	frame := get(share.Files[2], "?frame=1")
	require.Equal(t, "text/html; charset=utf-8", frame.Header.Get("Content-Type"))
	policy := frame.Header.Get("Content-Security-Policy")
	require.Equal(t, "sandbox allow-scripts allow-forms allow-popups allow-modals; frame-ancestors 'self'", policy)
	require.NotContains(t, policy, "allow-same-origin")

	download := get(share.Files[4], "")
	require.Equal(t, "application/octet-stream", download.Header.Get("Content-Type"))
	require.Equal(t, `attachment; filename=data.bin`, download.Header.Get("Content-Disposition"))

	forced := get(share.Files[2], "?frame=1&download=1")
	require.Equal(t, "text/plain; charset=utf-8", forced.Header.Get("Content-Type"))
	require.Contains(t, forced.Header.Get("Content-Disposition"), "attachment")
}

func TestShares_ContentRouteNeedsTheSessionAndAnswersNotFoundForAnythingElse(t *testing.T) {
	h := start(t)
	h.login(t)
	share := h.shareFiles(t)
	h.client = &http.Client{}
	for _, path := range []string{share.Files[0].URL, share.Files[0].URL + "?frame=1", "/shared/ref?run=run-1&path=shot.png", "/api/v1/snapshot/shares"} {
		resp := h.do(t, http.MethodGet, path, "", nil)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode, path)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.NotContains(t, string(body), "PNG")
	}

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	h.client = &http.Client{Jar: jar}
	h.login(t)
	for _, path := range []string{
		"/shared/" + share.ID + "/9/shot.png",
		"/shared/" + share.ID + "/1/other.png",
		"/shared/" + share.ID + "/x/shot.png",
		"/shared/00000000-0000-4000-9000-000000000099/1/shot.png",
		"/shared/not-an-id/1/shot.png",
		"/shared/" + share.ID + "/1/..%2F1-shot.png",
	} {
		resp := h.do(t, http.MethodGet, path, "", nil)
		require.Equal(t, http.StatusNotFound, resp.StatusCode, path)
	}
}

func TestShares_ReferenceRouteServesOnlyPicturesFromTheRunsFolders(t *testing.T) {
	h := start(t)
	h.login(t)
	h.plant(t, "shot.png", shareTestPNG)
	h.plant(t, "logo.svg", []byte(`<svg/>`))
	h.plant(t, "notes.md", []byte("# not a picture"))
	outside := filepath.Join(t.TempDir(), "secret.png")
	require.NoError(t, os.WriteFile(outside, shareTestPNG, 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(h.shared, "linked.png")))

	png := h.do(t, http.MethodGet, "/shared/ref?run=run-1&path=shot.png", "", nil)
	require.Equal(t, http.StatusOK, png.StatusCode)
	require.Equal(t, "image/png", png.Header.Get("Content-Type"))
	require.Equal(t, "nosniff", png.Header.Get("X-Content-Type-Options"))
	require.Equal(t, "default-src 'none'; img-src 'self'; sandbox", png.Header.Get("Content-Security-Policy"))
	svg := h.do(t, http.MethodGet, "/shared/ref?run=run-1&path="+filepath.Join(h.shared, "logo.svg"), "", nil)
	require.Equal(t, http.StatusOK, svg.StatusCode)
	require.Equal(t, "image/svg+xml", svg.Header.Get("Content-Type"))

	require.Equal(t, http.StatusNotFound, h.do(t, http.MethodGet, "/shared/ref?run=run-1&path=notes.md", "", nil).StatusCode)
	require.Equal(t, http.StatusNotFound, h.do(t, http.MethodGet, "/shared/ref?run=run-1&path=gone.png", "", nil).StatusCode)
	for _, path := range []string{"linked.png", outside, "../secret.png", ""} {
		resp := h.do(t, http.MethodGet, "/shared/ref?run=run-1&path="+path, "", nil)
		require.Equal(t, http.StatusBadRequest, resp.StatusCode, path)
	}
}

func TestShares_RemoveIsOwnerOnlyIdempotentAndDeletesTheFiles(t *testing.T) {
	h := start(t)
	h.login(t)
	share := h.shareFiles(t)
	body := fmt.Sprintf(`{"type":"share.remove","payload":{"share_id":%q}}`, share.ID)

	first := h.command(t, "rm-1", body)
	require.Equal(t, http.StatusOK, first.StatusCode)
	removed := decode[commandResult[shareShape]](t, first).Result
	require.NotNil(t, removed.RemovedAt)
	again := h.command(t, "rm-2", body)
	require.Equal(t, http.StatusOK, again.StatusCode)

	require.Empty(t, decode[sharesShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/shares", "", nil)).Shares)
	require.Equal(t, http.StatusNotFound, h.do(t, http.MethodGet, share.Files[0].URL, "", nil).StatusCode)
	missing := h.command(t, "rm-3", `{"type":"share.remove","payload":{"share_id":"00000000-0000-4000-9000-000000000099"}}`)
	require.Equal(t, http.StatusNotFound, missing.StatusCode)
	anonymous := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.test", "X-SCV-Client": "1", "Idempotency-Key": "rm-4", "Content-Type": "application/json"})
	require.Equal(t, http.StatusForbidden, anonymous.StatusCode)
}

type savedShape struct {
	Name string `json:"name"`
}

func TestShares_SaveCopiesTheFileIntoDownloadsOnceAndNeverOverwrites(t *testing.T) {
	h := start(t)
	h.login(t)
	share := h.shareFiles(t)
	save := func(key, id string, n int) *http.Response {
		return h.command(t, key, fmt.Sprintf(`{"type":"share.save","payload":{"share_id":%q,"n":%d}}`, id, n))
	}

	first := save("sv-1", share.ID, 1)
	require.Equal(t, http.StatusOK, first.StatusCode)
	require.Equal(t, "shot.png", decode[commandResult[savedShape]](t, first).Result.Name)
	data, err := os.ReadFile(filepath.Join(h.saveDir, "shot.png"))
	require.NoError(t, err)
	require.Equal(t, shareTestPNG, data)

	retry := save("sv-1", share.ID, 1)
	require.Equal(t, http.StatusOK, retry.StatusCode)
	require.Equal(t, "shot.png", decode[commandResult[savedShape]](t, retry).Result.Name)
	second := save("sv-2", share.ID, 1)
	require.Equal(t, http.StatusOK, second.StatusCode)
	require.Equal(t, "shot (1).png", decode[commandResult[savedShape]](t, second).Result.Name)
	entries, err := os.ReadDir(h.saveDir)
	require.NoError(t, err)
	require.Len(t, entries, 2)

	require.Equal(t, http.StatusNotFound, save("sv-3", "00000000-0000-4000-9000-000000000099", 1).StatusCode)
	require.Equal(t, http.StatusNotFound, save("sv-4", share.ID, 9).StatusCode)
	body := fmt.Sprintf(`{"type":"share.save","payload":{"share_id":%q,"n":1}}`, share.ID)
	anonymous := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"Origin": "http://evil.test", "X-SCV-Client": "1", "Idempotency-Key": "sv-5", "Content-Type": "application/json"})
	require.Equal(t, http.StatusForbidden, anonymous.StatusCode)

	require.Equal(t, http.StatusOK, h.command(t, "sv-6", fmt.Sprintf(`{"type":"share.remove","payload":{"share_id":%q}}`, share.ID)).StatusCode)
	require.Equal(t, http.StatusNotFound, save("sv-7", share.ID, 1).StatusCode)
	entries, err = os.ReadDir(h.saveDir)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func TestShares_ARefusedShareIsAnErrorWithTheCountAndStoresNothing(t *testing.T) {
	h := start(t)
	h.plant(t, "big.bin", nil)
	require.NoError(t, os.Truncate(filepath.Join(h.shared, "big.bin"), domain.MaxShareBytes+1))

	_, err := h.shares.Share(t.Context(), "run-1", domain.ShareRequest{Title: "Big", Files: []string{"big.bin"}})

	require.ErrorIs(t, err, domain.ErrInvalid)
	h.login(t)
	require.Empty(t, decode[sharesShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/shares", "", nil)).Shares)
	entries, err := os.ReadDir(filepath.Join(h.shared))
	require.NoError(t, err)
	require.Len(t, entries, 1)
}
