package httpapi_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	updatesvc "github.com/bionis-labs/silly-cone-valley/usecases/update"
)

type latestRelease string

func (l latestRelease) Latest(context.Context) (domain.AppVersion, error) {
	return domain.ParseAppVersion(string(l))
}

type instantUpgrade struct{}

func (instantUpgrade) Upgrade(context.Context) error { return nil }

func updateForTests() *updatesvc.Service {
	return updatesvc.New("0.1.14", latestRelease("0.1.15"), instantUpgrade{}, time.Now)
}

type updateStatus struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Phase     string `json:"phase"`
	Failure   string `json:"failure"`
}

func (h *harness) updateSnapshot(t *testing.T) updateStatus {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/update", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[updateStatus](t, resp)
}

func TestUpdate_TheSnapshotNamesTheRunningVersionAndTheNewerRelease(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Equal(t, updateStatus{Current: "0.1.14", Latest: "0.1.15", Available: true, Phase: "idle"}, h.updateSnapshot(t))
}

func TestUpdate_InstallingRunsTheUpgradeAndTheSnapshotThenAsksForARestart(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.command(t, "update-1", `{"type":"update.install","payload":{}}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	eventually.Until(t, func() bool { return h.updateSnapshot(t).Phase == "upgraded" }, 5*time.Second, time.Millisecond)
	require.False(t, h.updateSnapshot(t).Available)
}

func TestUpdate_ItNeedsTheOwnersSession(t *testing.T) {
	h := start(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/update", "", nil)

	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}
