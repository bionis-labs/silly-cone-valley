package claudecli

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os/exec"
	"sync"
	"time"
)

const (
	modelProbeTimeout = 30 * time.Second
	modelProbeFresh   = 10 * time.Minute
)

type modelAnswer struct {
	ok bool
	at time.Time
}

type modelCache struct {
	mu      sync.Mutex
	answers map[string]modelAnswer
}

type probeResult struct {
	IsError   bool `json:"is_error"`
	APIStatus int  `json:"api_error_status"`
}

func modelCheckArgs(model string) []string {
	return []string{"-p", "--model", model, "--output-format", "json", "--tools", "", "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence", "--no-chrome", "reply ok"}
}

func (r *Runtime) ModelAvailable(ctx context.Context, model string) (bool, error) {
	r.models.mu.Lock()
	defer r.models.mu.Unlock()
	if a, ok := r.models.answers[model]; ok && time.Since(a.at) < modelProbeFresh {
		return a.ok, nil
	}
	ctx, cancel := context.WithTimeout(ctx, modelProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.binary, modelCheckArgs(model)...)
	cmd.Dir, cmd.Env = r.probeDir, r.environment(nil)
	cmd.SysProcAttr = groupAttrs()
	cmd.Cancel = func() error { killGroup(cmd.Process); return nil }
	cmd.WaitDelay = inspectWaitDelay
	out, runErr := cmd.Output()
	var result probeResult
	if json.Unmarshal(out, &result) != nil {
		return false, fmt.Errorf("claude: the model check for %s gave no answer: %w", model, runErr)
	}
	if result.IsError && result.APIStatus != 404 {
		return false, fmt.Errorf("claude: the model check for %s was inconclusive (status %d)", model, result.APIStatus)
	}
	if r.models.answers == nil {
		r.models.answers = map[string]modelAnswer{}
	}
	r.models.answers[model] = modelAnswer{ok: !result.IsError, at: time.Now()}
	return !result.IsError, nil
}
