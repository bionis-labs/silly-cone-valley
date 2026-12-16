package webfetch_test

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

var allowed = []string{"example.com", "docs.example.com"}

func archives() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /a.tar.gz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-gzip")
		w.Write([]byte{0x1f, 0x8b, 0x08, 0x00, 0xff})
	})
	mux.HandleFunc("GET /big", func(w http.ResponseWriter, _ *http.Request) {
		w.Write(bytes.Repeat([]byte{1}, 1025))
	})
	mux.HandleFunc("GET /gone", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) })
	mux.HandleFunc("GET /to-docs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://docs.example.com/a.tar.gz", http.StatusFound)
	})
	mux.HandleFunc("GET /to-other", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://www.example.com/a.tar.gz", http.StatusFound)
	})
	return mux
}

func TestDownload_ReturnsTheBytesOfAnArchiveWhateverItsContentType(t *testing.T) {
	w := newWorld(t, archives())

	got, err := w.fetcher.Download(t.Context(), address(t, "https://example.com/a.tar.gz"), 1024, allowed)

	require.NoError(t, err)
	require.Equal(t, 200, got.Status)
	require.Equal(t, []byte{0x1f, 0x8b, 0x08, 0x00, 0xff}, got.Data)
	require.Equal(t, []string{public + ":443"}, w.dials())
}

func TestDownload_AHostOutsideTheAllowListIsNeverDialedNotEvenOnTheFirstRequest(t *testing.T) {
	w := newWorld(t, archives())

	_, err := w.fetcher.Download(t.Context(), address(t, "https://www.example.com/a.tar.gz"), 1024, allowed)

	require.ErrorContains(t, err, "not one of the hosts this fetch may use")
	require.Empty(t, w.dials())
	require.Empty(t, w.resolver.lookups())
}

func TestDownload_ARedirectIsFollowedOnlyToAnotherAllowedHost(t *testing.T) {
	w := newWorld(t, archives())

	got, err := w.fetcher.Download(t.Context(), address(t, "https://example.com/to-docs"), 1024, allowed)
	require.NoError(t, err)
	require.Equal(t, address(t, "https://docs.example.com/a.tar.gz"), got.Final)

	_, err = w.fetcher.Download(t.Context(), address(t, "https://example.com/to-other"), 1024, allowed)
	require.ErrorContains(t, err, "led to www.example.com, which is not one of the hosts")
	require.NotContains(t, w.resolver.lookups(), "www.example.com")
}

func TestDownload_ABodyOverTheLimitIsRefusedAndANonSuccessStatusComesBackWithNoData(t *testing.T) {
	w := newWorld(t, archives())

	_, err := w.fetcher.Download(t.Context(), address(t, "https://example.com/big"), 1024, allowed)
	require.ErrorContains(t, err, "larger than 1024 bytes")

	got, err := w.fetcher.Download(t.Context(), address(t, "https://example.com/gone"), 1024, allowed)
	require.NoError(t, err)
	require.Equal(t, 404, got.Status)
	require.Empty(t, got.Data)
}

func TestDownload_KeepsTheSameNetworkGuardsAsAFetch(t *testing.T) {
	w := newWorld(t, archives())
	w.resolver.answers["docs.example.com"] = [][]string{{"10.0.0.7"}}

	_, err := w.fetcher.Download(t.Context(), address(t, "https://docs.example.com/a.tar.gz"), 1024, allowed)

	require.ErrorContains(t, err, "a private address")
	require.Empty(t, w.dials())
}
