package codexcli

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	inspectTimeout = 5 * time.Second
	modelsTimeout  = 20 * time.Second
	modelsFresh    = 10 * time.Minute
)

func (r *Runtime) Inspect(ctx context.Context) domain.RuntimeProbe {
	ctx, cancel := context.WithTimeout(ctx, inspectTimeout)
	defer cancel()
	probe := domain.RuntimeProbe{Kind: domain.RuntimeCodex, Binary: r.binary}
	version, err := r.output(ctx, "--version")
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		probe.Missing = true
		return probe
	}
	if err != nil {
		return probe
	}
	probe.VersionOutput = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(version)), "codex-cli"))
	probe.SignIn = domain.SignedIn
	if _, err := r.output(ctx, "login", "status"); err != nil {
		probe.SignIn = domain.SignedOut
	}
	return probe
}

func (r *Runtime) output(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, r.binary, args...)
	cmd.Env = r.env
	cmd.SysProcAttr = groupAttrs()
	cmd.Cancel = func() error { killGroup(cmd.Process); return nil }
	cmd.WaitDelay = waitDelay
	return cmd.Output()
}

type catalogue struct {
	mu      sync.Mutex
	at      time.Time
	models  []run.ModelInfo
	fetched bool
}

func (r *Runtime) Models(ctx context.Context) ([]run.ModelInfo, error) {
	r.catalogue.mu.Lock()
	defer r.catalogue.mu.Unlock()
	if r.catalogue.fetched && time.Since(r.catalogue.at) < modelsFresh {
		return r.catalogue.models, nil
	}
	ctx, cancel := context.WithTimeout(ctx, modelsTimeout)
	defer cancel()
	p, err := startProcess(r.binary, []string{"app-server"}, r.env, r.probeDir)
	if err != nil {
		return nil, err
	}
	c := newRPC(p)
	p.pump(func(raw []byte) {
		var m message
		if json.Unmarshal(raw, &m) == nil && m.Method == "" && len(m.ID) > 0 {
			c.resolve(m)
		}
	}, func(run.ExitInfo) {})
	defer func() {
		p.closeStdin()
		select {
		case <-p.done:
		case <-time.After(escalateGrace):
			p.kill()
		}
	}()
	if _, err := c.request(ctx, "initialize", map[string]any{"clientInfo": map[string]any{"name": "scv", "version": "0"}}, handshakeWait); err != nil {
		return nil, err
	}
	if err := c.notify("initialized"); err != nil {
		return nil, err
	}
	result, err := c.request(ctx, "model/list", map[string]any{}, handshakeWait)
	if err != nil {
		return nil, err
	}
	var listed struct {
		Data []struct {
			Model       string `json:"model"`
			DisplayName string `json:"displayName"`
			Description string `json:"description"`
			Hidden      bool   `json:"hidden"`
			IsDefault   bool   `json:"isDefault"`
			Default     string `json:"defaultReasoningEffort"`
			Efforts     []struct {
				Effort string `json:"reasoningEffort"`
			} `json:"supportedReasoningEfforts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(result, &listed); err != nil {
		return nil, fmt.Errorf("codex: the model list: %w", err)
	}
	models := make([]run.ModelInfo, 0, len(listed.Data))
	for _, m := range listed.Data {
		if m.Hidden || m.Model == "" {
			continue
		}
		info := run.ModelInfo{ID: m.Model, Name: m.DisplayName, Description: m.Description, Default: m.IsDefault, DefaultEffort: m.Default}
		for _, e := range m.Efforts {
			info.Efforts = append(info.Efforts, e.Effort)
		}
		models = append(models, info)
	}
	r.catalogue.models, r.catalogue.at, r.catalogue.fetched = models, time.Now(), true
	return models, nil
}
