package claudecli

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const usagePanel = "You are currently using your subscription to power your Claude Code usage\n\nCurrent session: 12% used · resets 7pm (America/Santiago)\nCurrent week (all models): 28% used · resets Dec 20 at 4pm (America/Santiago)\nCurrent week (Fable): 0% used · resets Dec 20 at 4:30pm (America/Santiago)\n\nWhat's contributing to your usage?\nLast 24h · 3100 requests · 15 sessions\n  83%  Start fresh when you switch tasks · run /clear\n"

func TestParseUsage_ReadsTheWindowsFromThePanel(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip("no time zone database")
	}
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, santiago)
	got := parseUsage(usagePanel, now)
	want := []run.Status{
		{Kind: run.StatusWindow, Window: "five_hour", Utilization: 0.12, ResetsAt: time.Date(2026, 12, 16, 19, 0, 0, 0, santiago)},
		{Kind: run.StatusWindow, Window: "seven_day", Utilization: 0.28, ResetsAt: time.Date(2026, 12, 20, 16, 0, 0, 0, santiago)},
		{Kind: run.StatusWindow, Window: "seven_day_fable", Utilization: 0, ResetsAt: time.Date(2026, 12, 20, 16, 30, 0, 0, santiago)},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d windows, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Kind != want[i].Kind || got[i].Window != want[i].Window || got[i].Utilization != want[i].Utilization || !got[i].ResetsAt.Equal(want[i].ResetsAt) {
			t.Errorf("window %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseUsage_AWeekResetEarlyInJanuaryBelongsToNextYear(t *testing.T) {
	utc := time.UTC
	got := parseUsage("Current week (all models): 90% used · resets Jan 2 at 9am (UTC)", time.Date(2026, 12, 30, 0, 0, 0, 0, utc))
	if len(got) != 1 || !got[0].ResetsAt.Equal(time.Date(2027, 1, 2, 9, 0, 0, 0, utc)) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseUsage_APanelWithoutWindowsGivesNothing(t *testing.T) {
	if got := parseUsage("Usage is not available for this account", time.Now()); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestWindowsOf_APanelWithoutWindowsIsAnErrorThatSaysHowItBegan(t *testing.T) {
	_, err := windowsOf("Estimated cost:        $0.0000\nTotal duration (API):  0s", time.Now())
	if err == nil || !strings.Contains(err.Error(), "Estimated cost:        $0.0000 | Total duration (API):  0s") {
		t.Fatalf("got %v", err)
	}
	got, err := windowsOf("Current week (all models): 37% used · resets Dec 20 at 4pm (America/Santiago)", time.Now())
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestWindowsOf_ALongPanelIsCutAfterItsOpeningLines(t *testing.T) {
	panel := "You are currently using your subscription to power your Claude Code usage\n\n" + strings.Repeat("Last 24h · requests\n", 100)

	_, err := windowsOf(panel, time.Now())

	if err == nil || !strings.Contains(err.Error(), "You are currently using your subscription to power your Claude Code usage |  | Last 24h") || len(err.Error()) > 600 {
		t.Fatalf("got %v", err)
	}
}

func TestUsageEnvironment_AllowsTheTrafficThatFetchesTheWindows(t *testing.T) {
	r := &Runtime{env: []string{"HOME=/home/owner"}}

	got := r.usageEnvironment()

	if slices.Contains(got, nonessentialTrafficOff) || !slices.Contains(got, "HOME=/home/owner") || !slices.Contains(got, "TERM=dumb") {
		t.Fatalf("got %v", got)
	}
	if !slices.Contains(r.environment(nil), nonessentialTrafficOff) {
		t.Fatalf("runs lost the flag: %v", r.environment(nil))
	}
}
