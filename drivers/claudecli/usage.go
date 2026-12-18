package claudecli

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	usageTimeout = 30 * time.Second
	usageGlimpse = 400
)

var (
	usageLine    = regexp.MustCompile(`^Current (session|week)(?: \(([^)]+)\))?: (\d+(?:\.\d+)?)% used · resets (.+?) \(([^)]+)\)$`)
	resetLayouts = []string{"Jan 2 at 3pm", "Jan 2 at 3:04pm", "3pm", "3:04pm"}
)

type usageAnswer struct {
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
}

func (r *Runtime) UsageWindows(ctx context.Context) ([]run.Status, error) {
	ctx, cancel := context.WithTimeout(ctx, usageTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.binary, "-p", "/usage", "--output-format", "json")
	cmd.Dir, cmd.Env = r.probeDir, r.usageEnvironment()
	cmd.SysProcAttr = groupAttrs()
	cmd.Cancel = func() error { killGroup(cmd.Process); return nil }
	cmd.WaitDelay = inspectWaitDelay
	out, runErr := cmd.Output()
	var answer usageAnswer
	if json.Unmarshal(out, &answer) != nil || answer.IsError {
		return nil, fmt.Errorf("claude: the usage panel gave no answer: %w", runErr)
	}
	return windowsOf(answer.Result, time.Now())
}

func (r *Runtime) usageEnvironment() []string {
	return slices.DeleteFunc(r.environment(nil), func(entry string) bool { return entry == nonessentialTrafficOff })
}

func windowsOf(panel string, now time.Time) ([]run.Status, error) {
	windows := parseUsage(panel, now)
	if len(windows) > 0 {
		return windows, nil
	}
	head := strings.Join(strings.Split(strings.TrimSpace(panel), "\n"), " | ")
	return nil, fmt.Errorf("claude: the usage panel held no window, it began %q", truncate(head, usageGlimpse))
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

func parseUsage(panel string, now time.Time) []run.Status {
	var windows []run.Status
	for line := range strings.SplitSeq(panel, "\n") {
		m := usageLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		percent, err := strconv.ParseFloat(m[3], 64)
		if err != nil {
			continue
		}
		zone, err := time.LoadLocation(m[5])
		if err != nil {
			zone = time.Local
		}
		windows = append(windows, run.Status{Kind: run.StatusWindow, Window: usageWindowKind(m[1], m[2]), Utilization: percent / 100, ResetsAt: usageReset(m[4], now.In(zone))})
	}
	return windows
}

func usageWindowKind(span, scope string) string {
	if span == "session" {
		return "five_hour"
	}
	if scope == "" || scope == "all models" {
		return "seven_day"
	}
	return "seven_day_" + strings.ReplaceAll(strings.ToLower(scope), " ", "_")
}

func usageReset(text string, now time.Time) time.Time {
	for _, layout := range resetLayouts {
		at, err := time.ParseInLocation(layout, text, now.Location())
		if err != nil {
			continue
		}
		if strings.HasPrefix(layout, "Jan") {
			at = time.Date(now.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())
			if at.Before(now.AddDate(0, 0, -1)) {
				return at.AddDate(1, 0, 0)
			}
			return at
		}
		at = time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())
		if at.Before(now) {
			return at.AddDate(0, 0, 1)
		}
		return at
	}
	return time.Time{}
}
