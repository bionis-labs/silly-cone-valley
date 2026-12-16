package codexcli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type item struct {
	Type             string         `json:"type"`
	ID               string         `json:"id"`
	Text             string         `json:"text"`
	Phase            string         `json:"phase"`
	Server           string         `json:"server"`
	Tool             string         `json:"tool"`
	Arguments        jsontext.Value `json:"arguments"`
	Status           string         `json:"status"`
	Command          string         `json:"command"`
	ExitCode         *int           `json:"exitCode"`
	AggregatedOutput string         `json:"aggregatedOutput"`
	Changes          []fileChange   `json:"changes"`
}

type fileChange struct {
	Path string `json:"path"`
}

func (it item) isTool() bool {
	return it.Type == "commandExecution" || it.Type == "mcpToolCall" || it.Type == "fileChange"
}

func (it item) failed() bool {
	switch it.Status {
	case "failed", "declined", "rejected", "error":
		return true
	}
	return it.ExitCode != nil && *it.ExitCode != 0
}

func (it item) request() (string, []byte) {
	switch it.Type {
	case "commandExecution":
		return commandRequest(it.Command)
	case "mcpToolCall":
		input := []byte(it.Arguments)
		if len(input) == 0 {
			input = []byte("{}")
		}
		return "mcp__" + it.Server + "__" + it.Tool, input
	}
	path := ""
	if len(it.Changes) > 0 {
		path = it.Changes[0].Path
	}
	return pathRequest(path)
}

func commandRequest(command string) (string, []byte) {
	input, _ := json.Marshal(map[string]string{"command": unwrapShell(command)})
	return "Bash", input
}

func pathRequest(path string) (string, []byte) {
	input, _ := json.Marshal(map[string]string{"file_path": path})
	return "Edit", input
}

func unwrapShell(command string) string {
	for _, flag := range []string{" -lc ", " -c "} {
		head, rest, found := strings.Cut(command, flag)
		if !found || strings.ContainsAny(head, " \t") && !strings.HasPrefix(head, "/") {
			continue
		}
		rest = strings.TrimSpace(rest)
		if len(rest) >= 2 && (rest[0] == '\'' || rest[0] == '"') && rest[len(rest)-1] == rest[0] {
			return rest[1 : len(rest)-1]
		}
		return rest
	}
	return command
}

type turnInfo struct {
	ID     string         `json:"id"`
	Status string         `json:"status"`
	Error  jsontext.Value `json:"error"`
}

type tokens struct {
	Input     int `json:"inputTokens"`
	Cached    int `json:"cachedInputTokens"`
	CacheWrit int `json:"cacheWriteInputTokens"`
	Output    int `json:"outputTokens"`
}

type usageParams struct {
	TokenUsage struct {
		Last tokens `json:"last"`
	} `json:"tokenUsage"`
}

type windowInfo struct {
	UsedPercent float64 `json:"usedPercent"`
	WindowMins  int     `json:"windowDurationMins"`
	ResetsAt    int64   `json:"resetsAt"`
}

type limitParams struct {
	RateLimits struct {
		Primary     *windowInfo    `json:"primary"`
		ReachedType jsontext.Value `json:"rateLimitReachedType"`
	} `json:"rateLimits"`
}

func windowName(minutes int) string {
	switch {
	case minutes <= 0:
		return "codex"
	case minutes%1440 == 0:
		return fmt.Sprintf("codex_%d_day", minutes/1440)
	case minutes%60 == 0:
		return fmt.Sprintf("codex_%d_hour", minutes/60)
	}
	return fmt.Sprintf("codex_%d_min", minutes)
}

func limitStatus(raw jsontext.Value) []run.Event {
	var p limitParams
	if json.Unmarshal(raw, &p) != nil || p.RateLimits.Primary == nil {
		return nil
	}
	w := p.RateLimits.Primary
	status := run.Status{Kind: run.StatusWindow, Window: windowName(w.WindowMins), Utilization: w.UsedPercent / 100, Detail: fmt.Sprintf("%s %.2f", windowName(w.WindowMins), w.UsedPercent/100)}
	if w.ResetsAt > 0 {
		status.ResetsAt = time.Unix(w.ResetsAt, 0).UTC()
	}
	reached := len(p.RateLimits.ReachedType) > 0 && string(p.RateLimits.ReachedType) != "null"
	if reached || w.UsedPercent >= 100 {
		status.Kind, status.Raw = run.StatusUsageLimit, clip(string(raw))
	}
	return []run.Event{status}
}

func clip(raw string) string {
	const most = 2048
	if len(raw) > most {
		return raw[:most]
	}
	return raw
}

func errorText(raw jsontext.Value) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var shaped struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &shaped) == nil && shaped.Message != "" {
		return shaped.Message
	}
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		return plain
	}
	return string(raw)
}

func errorInfo(raw jsontext.Value) string {
	var shaped struct {
		Info string `json:"codexErrorInfo"`
	}
	if json.Unmarshal(raw, &shaped) != nil {
		return ""
	}
	return shaped.Info
}

var limitInfos = []string{"usageLimitExceeded", "sessionBudgetExceeded", "apiKeySpendLimitExceeded", "projectSpendLimitExceeded", "organizationSpendLimitExceeded"}

var authMarkers = []string{"not logged in", "log in", "unauthorized", "401", "token expired", "sign in"}
var limitMarkers = []string{"usage limit", "rate limit", "limit reached", "quota", "out of credits", "429"}

func failureStatus(text, info string) []run.Event {
	switch {
	case slices.Contains(limitInfos, info):
		return []run.Event{run.Status{Kind: run.StatusUsageLimit, Detail: text, Raw: clip(text)}}
	case info == "unauthorized":
		return []run.Event{run.Status{Kind: run.StatusAuthFailed, Detail: text}}
	}
	lower := strings.ToLower(text)
	for _, marker := range authMarkers {
		if strings.Contains(lower, marker) {
			return []run.Event{run.Status{Kind: run.StatusAuthFailed, Detail: text}}
		}
	}
	for _, marker := range limitMarkers {
		if strings.Contains(lower, marker) {
			return []run.Event{run.Status{Kind: run.StatusUsageLimit, Detail: text, Raw: clip(text)}}
		}
	}
	return nil
}
