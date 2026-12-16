package run_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type windowsSource []run.Status

func (w windowsSource) UsageWindows(context.Context) ([]run.Status, error) { return w, nil }

func TestUsage_TheUsageSourceFillsTheWindowsAndAReportWithoutANumberKeepsTheNumberItFound(t *testing.T) {
	r, _, session := limitedRig(t)
	soon := r.env.at().Add(time.Hour)
	r.svc.WithUsageSource(windowsSource{{Kind: run.StatusWindow, Window: "seven_day", Utilization: 0.28, ResetsAt: soon}})
	eventually.Until(t, func() bool {
		usage, err := r.svc.Usage(t.Context(), time.Time{})
		return err == nil && len(usage.Windows) == 1
	}, 5*time.Second, 5*time.Millisecond)

	session.emit(run.Status{Kind: run.StatusWindow, Window: "seven_day", NoUtilization: true, ResetsAt: soon}, run.Status{Kind: run.StatusWindow, Window: "five_hour", NoUtilization: true, ResetsAt: soon})
	eventually.Until(t, func() bool {
		usage, err := r.svc.Usage(t.Context(), time.Time{})
		return err == nil && len(usage.Windows) == 2
	}, 5*time.Second, 5*time.Millisecond)

	usage, err := r.svc.Usage(t.Context(), time.Time{})
	require.NoError(t, err)
	week := usage.Windows[1]
	require.Equal(t, "seven_day", week.Kind)
	require.False(t, week.NoUtilization)
	require.InDelta(t, 0.28, week.Utilization, 1e-9)
	require.True(t, usage.Windows[0].NoUtilization, "a window nobody gave a number for stays unnumbered")
}
