package httpapi_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const diffRoute = "/api/v1/snapshot/record-diff/"

type diffShape struct {
	Commit    string `json:"commit"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

func TestRecordDiff_ARevisionOfARecordComesBackAsTheDiffOfThatFileWithTheTruncatedFlag(t *testing.T) {
	h := start(t)
	h.login(t)

	for id, truncated := range map[string]bool{
		"decisions/2026-11-27-add-a-rate-limit":            false,
		"personas/dinesh/notes/20261127-093000-rate-limit": false,
		"research/2026-11-26-compare-libraries":            true,
	} {
		resp := h.do(t, http.MethodGet, diffRoute+id+"?commit="+recordsCommit, "", nil)

		require.Equal(t, http.StatusOK, resp.StatusCode, id)
		require.Equal(t, "no-store", resp.Header.Get("Cache-Control"), id)
		require.Contains(t, resp.Header.Get("Content-Type"), "application/json", id)
		got := decode[diffShape](t, resp)
		require.Equal(t, diffShape{Commit: recordsCommit, Text: "diff --git a/" + id + ".md b/" + id + ".md\n", Truncated: truncated}, got, id)
	}
}

func TestRecordDiff_NeedsTheSessionAndTheHostGuardAndRefusesEveryMethodButGet(t *testing.T) {
	h := start(t)
	path := diffRoute + "standups/2026-11-27?commit=" + recordsCommit

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, path, "", nil).StatusCode)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.base+path, nil)
	require.NoError(t, err)
	req.Host = "evil.example"
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	h.login(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		require.Equal(t, http.StatusMethodNotAllowed, h.do(t, method, path, "", map[string]string{"Origin": h.origin, "X-SCV-Client": "1"}).StatusCode, method)
	}
	require.Equal(t, http.StatusOK, h.do(t, http.MethodGet, path, "", nil).StatusCode)
}

func TestRecordDiff_ACommitThatIsNotAHashIsInvalidWithItsFieldNamedAndNeverReachesTheVault(t *testing.T) {
	h := start(t)
	h.login(t)
	reads := len(h.vault.readPaths())
	id := "standups/2026-11-27"

	for name, query := range map[string]string{
		"missing": "", "empty": "?commit=", "a branch": "?commit=main", "an option": "?commit=--output%3D/tmp/x", "short": "?commit=" + recordsCommit[:10],
		"capitals": "?commit=" + strings.ToUpper(recordsCommit), "a revision expression": "?commit=" + recordsCommit + "%5E", "a path": "?commit=" + recordsCommit + "%3AREADME.md",
	} {
		resp := h.do(t, http.MethodGet, diffRoute+id+query, "", nil)

		require.Equal(t, http.StatusBadRequest, resp.StatusCode, name)
		got := decode[errorShape](t, resp)
		require.Equal(t, "invalid", got.Error.Code, name)
		require.Equal(t, "commit", got.Error.Field, name)
	}
	require.Len(t, h.vault.readPaths(), reads)
}

func TestRecordDiff_ABadIDIsInvalidAndAnUnknownRecordOrRevisionIsNotFound(t *testing.T) {
	h := start(t)
	h.login(t)

	for name, id := range map[string]string{"a capital": "Decisions/x", "dots": "personas/../x", "the file name": "decisions/2026-11-27-broken.md", "an encoded climb": "personas%2F..%2F..%2Fetc%2Fpasswd", "a backslash": `decisions\x`} {
		resp := h.do(t, http.MethodGet, diffRoute+id+"?commit="+recordsCommit, "", nil)

		require.Equal(t, http.StatusBadRequest, resp.StatusCode, name)
		require.Equal(t, "id", decode[errorShape](t, resp).Error.Field, name)
	}
	for _, id := range []string{"decisions/2026-11-27-nope", "standups/2099-01-01"} {
		require.Equal(t, "not_found", h.code(t, h.do(t, http.MethodGet, diffRoute+id+"?commit="+recordsCommit, "", nil), http.StatusNotFound), id)
	}
	unknown := h.do(t, http.MethodGet, diffRoute+"standups/2026-11-27?commit="+strings.Repeat("0", 40), "", nil)
	require.Equal(t, "not_found", h.code(t, unknown, http.StatusNotFound), "a hash the record's own log does not hold")
}

func TestRecordDiff_TheHelloNamesTheSnapshot(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	require.True(t, slices.Contains(got, "snapshot.record_diff"))
}
