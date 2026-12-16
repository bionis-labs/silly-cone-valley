package httpapi_test

import (
	"bufio"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"net/http"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

var update = flag.Bool("update", false, "rewrite testdata/wire_events.json")

const goldenPath = "testdata/wire_events.json"

func TestWire_EveryEventReachesTheClientInTheShapeTheClientDecodes(t *testing.T) {
	h := start(t)
	h.login(t)
	samples := contract.SampleEvents(t)
	var personaEvents, runEvents []domain.Event
	for _, e := range samples {
		if _, ok := domain.RunOf(e); ok {
			runEvents = append(runEvents, e)
		} else {
			personaEvents = append(personaEvents, e)
		}
	}
	require.NoError(t, h.store.Save(t.Context(), domain.Cast()[0], personaEvents...))
	require.NoError(t, h.store.SaveRun(t.Context(), contract.SampleRun(t), runEvents...))
	workEvents := contract.SampleWorkEvents(t)
	set := contract.SampleWorkSet(t)
	require.NoError(t, h.store.SaveProject(t.Context(), set.Project))
	require.NoError(t, h.store.SaveTask(t.Context(), set.Task, workEvents...))
	resp := h.do(t, http.MethodGet, "/api/v1/events?after=15", "", nil)
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)

	frames := make([]jsontext.Value, 0, len(samples)+len(workEvents))
	for _, e := range slices.Concat(personaEvents, runEvents, workEvents) {
		name, data := readEvent(t, sc)
		require.Equal(t, e.EventName(), name)
		frames = append(frames, jsontext.Value(data))
	}

	got, err := json.Marshal(frames, jsontext.WithIndent("  "))
	require.NoError(t, err)
	if *update {
		require.NoError(t, os.WriteFile(goldenPath, append(got, '\n'), 0o644))
	}
	want, err := os.ReadFile(goldenPath)
	require.NoError(t, err, "run: go test ./drivers/httpapi -run Wire -update")
	require.JSONEq(t, string(want), string(got))
}
