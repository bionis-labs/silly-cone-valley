package httpapi_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func (h *harness) upload(t *testing.T, name, body string) *http.Response {
	t.Helper()
	return h.do(t, http.MethodPost, "/api/v1/uploads?name="+name, body, map[string]string{"Origin": h.origin, "X-SCV-Client": "1"})
}

func TestUploads_SaveTheBytesAndAnswerWithThePath(t *testing.T) {
	h := start(t)
	h.login(t)

	first := decode[struct {
		Path string `json:"path"`
	}](t, h.upload(t, "image.png", "pixels"))
	second := decode[struct {
		Path string `json:"path"`
	}](t, h.upload(t, "image.png", "more pixels"))

	require.Equal(t, filepath.Join(h.uploadDir, "image.png"), first.Path)
	require.Equal(t, filepath.Join(h.uploadDir, "image (1).png"), second.Path)
	saved, err := os.ReadFile(first.Path)
	require.NoError(t, err)
	require.Equal(t, "pixels", string(saved))
}

func TestUploads_RefuseAnythingThatIsNotTheAppOrNotAFile(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.upload(t, "a.txt", "x").StatusCode)
	h.login(t)
	require.Equal(t, http.StatusForbidden, h.do(t, http.MethodPost, "/api/v1/uploads?name=a.txt", "x", nil).StatusCode)
	require.Equal(t, http.StatusBadRequest, h.upload(t, "", "x").StatusCode)
	require.Equal(t, http.StatusBadRequest, h.upload(t, "a%00b.txt", "x").StatusCode)
	require.Equal(t, http.StatusBadRequest, h.upload(t, "..", "x").StatusCode)
	entries, err := os.ReadDir(h.uploadDir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestUploads_AFileOverTheLimitIsRefusedAndLeavesNothingBehind(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.upload(t, "big.bin", strings.Repeat("x", 25<<20+1))

	require.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)
	entries, err := os.ReadDir(h.uploadDir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestUploads_ANameWithFoldersIsKeptInsideTheUploadFolder(t *testing.T) {
	h := start(t)
	h.login(t)

	got := decode[struct {
		Path string `json:"path"`
	}](t, h.upload(t, "..%2F..%2Fescape.txt", "x"))

	require.Equal(t, filepath.Join(h.uploadDir, "escape.txt"), got.Path)
}
