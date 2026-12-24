//go:build unix

package signalfile_test

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestMeasure_RefusesAPipeWithoutWaitingForAWriter(t *testing.T) {
	f := newFixture(t)
	pipe := filepath.Join(f.signals, "pipe.jsonl")
	require.NoError(t, syscall.Mkfifo(pipe, 0o600))

	_, err := f.reader.Measure(t.Context(), pipe, []domain.ScheduleRule{count("", 0)}, now)

	require.ErrorContains(t, err, "path: pipe.jsonl is not a file")
}
