package antigravitycli

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	versionTimeout = 5 * time.Second
	probeTimeout   = 25 * time.Second
	modelsFresh    = 10 * time.Minute
)

func (r *Runtime) Inspect(ctx context.Context) domain.RuntimeProbe {
	probe := domain.RuntimeProbe{Kind: domain.RuntimeAntigravity, Binary: r.binary}
	versionCtx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	version, err := r.output(versionCtx, "--version")
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		probe.Missing = true
		return probe
	}
	if err != nil {
		return probe
	}
	probe.VersionOutput = strings.TrimSpace(string(version))
	probe.SignIn = domain.SignedIn
	if _, err := r.fetchModels(ctx); err != nil {
		var refused *rpcError
		if errors.As(err, &refused) {
			probe.SignIn = domain.SignedOut
		}
	}
	return probe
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
	models, err := r.fetchModels(ctx)
	if err != nil {
		return nil, err
	}
	r.catalogue.models, r.catalogue.at, r.catalogue.fetched = models, time.Now(), true
	return models, nil
}

func (r *Runtime) fetchModels(ctx context.Context) ([]run.ModelInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if r.home != "" {
		if err := os.MkdirAll(r.home, 0o700); err != nil {
			return nil, err
		}
	}
	args := []string{"acp", "--stdio"}
	if r.home != "" {
		args = append(args, "--gemini-dir", r.home)
	}
	p, err := startProcess(r.binary, args, r.env, r.probeDir)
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
	if _, err := c.request(ctx, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, handshakeWait); err != nil {
		return nil, err
	}
	result, err := c.request(ctx, "session/new", map[string]any{"cwd": r.probeDir, "mcpServers": []any{}}, handshakeWait)
	if err != nil {
		return nil, err
	}
	var started struct {
		Models struct {
			Current   string `json:"currentModelId"`
			Available []struct {
				ID   string `json:"modelId"`
				Name string `json:"name"`
			} `json:"availableModels"`
		} `json:"models"`
	}
	if err := json.Unmarshal(result, &started); err != nil {
		return nil, err
	}
	models := make([]run.ModelInfo, 0, len(started.Models.Available))
	for _, m := range started.Models.Available {
		models = append(models, run.ModelInfo{ID: m.ID, Name: m.Name, Default: m.ID == started.Models.Current})
	}
	return models, nil
}
