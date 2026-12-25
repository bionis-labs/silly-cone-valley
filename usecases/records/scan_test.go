package records_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	recall "github.com/bionis-labs/silly-cone-valley/usecases/history"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

func TestScan_VisitsReadableRecordsOfTheTypesNewestFirstUntilToldToStop(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, decisionInput("decisions/2026-11-01-old", "Old", "first body", morning))
	r.v.plant(t, decisionInput("decisions/2026-11-02-new", "New", "second body", morning.Add(time.Hour)))
	r.v.plant(t, noteInput("personas/dinesh/notes/20261101-090000-n", "Note", "dinesh", "a note", morning.Add(2*time.Hour)))
	r.v.broken["decisions/2026-11-03-broken.md"] = true
	r.start(t)
	scan := func(limit int) (titles, bodies []string, partial bool) {
		partial, err := r.svc.Scan(t.Context(), []domain.RecordType{domain.RecordDecision}, func(e records.Entry, body string) bool {
			titles, bodies = append(titles, e.Title), append(bodies, body)
			return len(titles) < limit
		})
		require.NoError(t, err)
		return titles, bodies, partial
	}

	titles, bodies, partial := scan(10)
	require.Equal(t, []string{"New", "Old"}, titles)
	require.Equal(t, []string{"second body", "first body"}, bodies)
	require.False(t, partial)

	titles, _, partial = scan(1)
	require.Equal(t, []string{"New"}, titles)
	require.True(t, partial)
}

func TestScan_AFailedVaultScanIsAnErrorAndNotAnEmptyVault(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, decisionInput("decisions/2026-11-01-old", "Old", "body", morning))
	r.v.scanErr = errors.New("disk trouble")
	r.start(t)
	visited := 0

	_, err := r.svc.Scan(t.Context(), []domain.RecordType{domain.RecordDecision}, func(records.Entry, string) bool {
		visited++
		return true
	})

	require.ErrorIs(t, err, records.ErrScanFailed)
	require.Zero(t, visited)
	_, err = recall.New(r.svc, nil).Decisions(t.Context(), "", 10)
	require.ErrorIs(t, err, records.ErrScanFailed)
}

func TestScan_HistorySearchLeavesOutAnUnreadableRecord(t *testing.T) {
	r := newRig(t)
	r.v.plant(t, decisionInput("decisions/2026-11-01-good", "secret kept", "body", morning))
	r.v.plant(t, decisionInput("decisions/2026-11-02-spoiled", "secret spoiled", "body", morning))
	r.v.broken["decisions/2026-11-03-broken.md"] = true
	r.v.raw["decisions/2026-11-03-broken.md"] = "secret"
	r.start(t)
	r.v.broken["decisions/2026-11-02-spoiled.md"] = true
	delete(r.v.files, "decisions/2026-11-02-spoiled.md")

	found, err := recall.New(r.svc, nil).Search(t.Context(), "richard", recall.Query{Text: "secret", Kind: recall.KindDecision})

	require.NoError(t, err)
	require.Len(t, found.Hits, 1)
	require.Equal(t, "decisions/2026-11-01-good", found.Hits[0].ID)
}
