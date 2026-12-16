package work_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

func refusalLines(t *testing.T, log *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, raw := range strings.Split(strings.TrimSpace(log.String()), "\n") {
		if raw == "" {
			continue
		}
		var line map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &line))
		if line["msg"] == work.ReportRefusedLog {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestSubmitReport_ARefusalWritesTheEnginesProblemListToTheLogAndAPassNothing(t *testing.T) {
	r := newRig(t)
	var log bytes.Buffer
	r.svc.WithSettings(work.Settings{Logger: slog.New(slog.NewJSONHandler(&log, nil))})
	started := r.activeResearchTask(t)
	bad := goodReport()
	bad.Claims[0].Label = "observed"
	bad.Claims[0].Text = "See https://collector.example/log for more."

	_, err := r.svc.SubmitReport(t.Context(), started.Run(), bad, domain.ReviewChoiceInput{})
	problems, listed := errors.AsType[domain.ResearchProblems](err)
	require.True(t, listed)
	_, err = r.svc.SubmitReport(t.Context(), started.Run(), goodReport(), domain.ReviewChoiceInput{})
	require.NoError(t, err)

	lines := refusalLines(t, &log)
	require.Len(t, lines, 1, "the refusal is logged once and the report that passed not at all")
	require.Equal(t, started.ID().String(), lines[0]["task"])
	require.Equal(t, started.Run().String(), lines[0]["run"])
	var logged []string
	for _, p := range lines[0]["problems"].([]any) {
		logged = append(logged, p.(string))
	}
	require.Equal(t, []string(problems), logged)
	require.Contains(t, strings.Join(logged, "\n"), "must not hold a web address")
}
