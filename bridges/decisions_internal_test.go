package bridges

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

func closedRecords(t *testing.T) *records.Service {
	t.Helper()
	vault, err := vaultfs.Open(filepath.Join(t.TempDir(), "vault"), vaultfs.Git{PathEnv: os.Getenv("PATH"), Scratch: filepath.Join(t.TempDir(), "scratch")})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	svc := records.New(vault, vault, atTime{time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)})
	svc.Close()
	return svc
}

func TestGoalDecisions_ACatchUpThatTheClosedRecordsServiceDeclinesStillOpensTheCaughtUpChannel(t *testing.T) {
	d := newGoalDecisions(nil, closedRecords(t), slog.New(slog.DiscardHandler))

	d.catchUp()

	select {
	case <-d.caught:
	case <-time.After(5 * time.Second):
		t.Fatal("the caught-up channel never opens when the service declines the catch-up")
	}
}

func TestGoalDecisions_StartingTheCatchUpTwiceNeverClosesTheChannelTwice(t *testing.T) {
	d := newGoalDecisions(nil, closedRecords(t), slog.New(slog.DiscardHandler))

	require.NotPanics(t, func() {
		d.catchUp()
		d.catchUp()
	})
	select {
	case <-d.caught:
	default:
		t.Fatal("the channel is not closed")
	}
}
