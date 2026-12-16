package antigravitycli

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	quotaFresh   = 2 * time.Minute
	quotaTimeout = 20 * time.Second
	quotaFamily  = "Gemini Models"
)

type quotaReader struct {
	mu   sync.Mutex
	last time.Time
}

func (r *Runtime) quota(ctx context.Context) []run.Event {
	r.quotas.mu.Lock()
	if time.Since(r.quotas.last) < quotaFresh {
		r.quotas.mu.Unlock()
		return nil
	}
	r.quotas.last = time.Now()
	r.quotas.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, quotaTimeout)
	defer cancel()
	out, err := r.output(ctx, "usage")
	if err != nil {
		r.log.Debug("antigravity: the usage windows could not be read", "error", err)
		return nil
	}
	return quotaWindows(string(out))
}

func quotaWindows(text string) []run.Event {
	var events []run.Event
	for line := range strings.Lines(text) {
		cells := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(cells) < 3 || cells[0] != quotaFamily {
			continue
		}
		name, ok := quotaWindowName(cells[1])
		if !ok {
			continue
		}
		remaining, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(cells[2]), "%"))
		if err != nil || remaining < 0 || remaining > 100 {
			continue
		}
		status := run.Status{Kind: run.StatusWindow, Window: name, Utilization: float64(100-remaining) / 100, Detail: line}
		if len(cells) > 3 {
			if at, err := time.Parse(time.RFC3339, strings.TrimSpace(cells[3])); err == nil {
				status.ResetsAt = at.UTC()
			}
		}
		if remaining == 0 {
			status.Kind, status.Raw = run.StatusUsageLimit, clip(line)
		}
		events = append(events, status)
	}
	return events
}

func quotaWindowName(label string) (string, bool) {
	switch {
	case strings.HasPrefix(label, "Weekly"):
		return "antigravity_weekly", true
	case strings.HasPrefix(label, "Five Hour"):
		return "antigravity_5_hour", true
	}
	return "", false
}
