package records_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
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
