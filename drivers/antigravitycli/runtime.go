package antigravitycli

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	handshakeWait = 30 * time.Second
	tokenEnv      = "SCV_MCP_TOKEN"
	gatewayName   = "scv"
)

var ErrCompactUnsupported = errors.New("antigravity keeps its own context and is not compacted by the app")

type Options struct {
	Binary   string
	Env      []string
	Home     string
	ProbeDir string
	Logger   *slog.Logger
}

type Runtime struct {
	binary    string
	env       []string
	home      string
	probeDir  string
	log       *slog.Logger
	sessions  *sessions
	catalogue catalogue
	quotas    quotaReader
}

func New(opts Options) *Runtime {
	return &Runtime{
		binary: cmp.Or(opts.Binary, "agy"), env: opts.Env, home: opts.Home, probeDir: cmp.Or(opts.ProbeDir, "."),
		log: cmp.Or(opts.Logger, slog.New(slog.DiscardHandler)), sessions: &sessions{path: filepath.Join(opts.Home, "sessions.json")},
	}
}

func (r *Runtime) Sweep(context.Context, string, string) (int, error) { return 0, nil }

func (r *Runtime) Compact(context.Context, run.CompactSpec) (run.CompactResult, error) {
	return run.CompactResult{}, ErrCompactUnsupported
}

func (r *Runtime) args(spec run.SessionSpec) []string {
	args := []string{"acp", "--stdio"}
	if !spec.OwnSetup && r.home != "" {
		args = append(args, "--gemini-dir", r.home)
	}
	for _, dir := range spec.AddDirs {
		args = append(args, "--add-dir", dir)
	}
	return args
}

type gatewayConfig struct {
	Servers map[string]struct {
		URL string `json:"url"`
	} `json:"mcpServers"`
}

func gatewayServers(config string, env []string) []map[string]any {
	var parsed gatewayConfig
	if config == "" || json.Unmarshal([]byte(config), &parsed) != nil {
		return []map[string]any{}
	}
	url := parsed.Servers[gatewayName].URL
	if url == "" {
		return []map[string]any{}
	}
	server := map[string]any{"type": "http", "name": gatewayName, "url": url, "headers": []map[string]string{}}
	for _, entry := range env {
		if token, ok := strings.CutPrefix(entry, tokenEnv+"="); ok {
			server["headers"] = []map[string]string{{"name": "Authorization", "value": "Bearer " + token}}
		}
	}
	return []map[string]any{server}
}

func (r *Runtime) Start(ctx context.Context, spec run.SessionSpec) (run.Session, error) {
	switch {
	case spec.ID == "":
		return nil, fmt.Errorf("%w: session id is required", run.ErrStartFailed)
	case spec.Controller == nil:
		return nil, fmt.Errorf("%w: controller is required", run.ErrStartFailed)
	case !filepath.IsAbs(spec.Dir):
		return nil, fmt.Errorf("%w: dir %q is not an absolute path", run.ErrStartFailed, spec.Dir)
	}
	if r.home != "" {
		if err := os.MkdirAll(r.home, 0o700); err != nil {
			return nil, fmt.Errorf("%w: the Antigravity folder: %v", run.ErrStartFailed, err)
		}
	}
	p, err := startProcess(r.binary, r.args(spec), slices.Concat(r.env, spec.Env), spec.Dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", run.ErrStartFailed, err)
	}
	s := newSession(spec, r.log, p)
	s.model = spec.Model
	s.quota = r.quota
	p.pump(s.onLine, s.onExit)
	if err := r.open(ctx, s); err != nil {
		_, _ = s.Stop(ctx, time.Second)
		return nil, err
	}
	return s, nil
}

func (r *Runtime) open(ctx context.Context, s *session) error {
	result, err := s.rpc.request(ctx, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}, "clientInfo": map[string]any{"name": "scv", "version": "0"}}, handshakeWait)
	if err != nil {
		return fmt.Errorf("%w: initialize: %v", run.ErrStartFailed, err)
	}
	var hello struct {
		AgentInfo struct {
			Version string `json:"version"`
		} `json:"agentInfo"`
	}
	_ = json.Unmarshal(result, &hello)
	s.info = run.RuntimeInfo{Version: hello.AgentInfo.Version, FailClosed: true}
	key := cmp.Or(s.spec.Session, s.spec.ID)
	settings := map[string]any{"cwd": s.spec.Dir, "mcpServers": gatewayServers(s.spec.MCPConfig, s.spec.Env)}
	if s.spec.Prompt != "" {
		settings["_meta"] = map[string]any{"antigravity": map[string]any{"systemPrompt": map[string]any{"append": s.spec.Prompt}}}
	}
	method := "session/new"
	if s.spec.Resume {
		known, ok := r.sessions.lookup(key)
		if !ok {
			return fmt.Errorf("%w: this conversation is not known to Antigravity any more", run.ErrStartFailed)
		}
		method, settings["sessionId"] = "session/resume", known
	}
	result, err = s.rpc.request(ctx, method, settings, handshakeWait)
	if err != nil {
		return fmt.Errorf("%w: %s: %v", run.ErrStartFailed, method, err)
	}
	var started struct {
		SessionID string         `json:"sessionId"`
		Models    jsontext.Value `json:"models"`
	}
	if json.Unmarshal(result, &started) != nil {
		return fmt.Errorf("%w: %s answered with something unreadable", run.ErrStartFailed, method)
	}
	s.agy = cmp.Or(started.SessionID, fmt.Sprint(settings["sessionId"]))
	if s.agy == "" || s.agy == "<nil>" {
		return fmt.Errorf("%w: %s answered with no session", run.ErrStartFailed, method)
	}
	if s.spec.Model != "" {
		if _, err := s.rpc.request(ctx, "session/set_model", map[string]any{"sessionId": s.agy, "modelId": s.spec.Model}, handshakeWait); err != nil {
			return fmt.Errorf("%w: the model %s: %v", run.ErrStartFailed, s.spec.Model, err)
		}
	}
	if !s.spec.OwnSetup {
		if _, err := s.rpc.request(ctx, "session/set_mode", map[string]any{"sessionId": s.agy, "modeId": "auto"}, handshakeWait); err != nil {
			r.log.Warn("antigravity: the auto mode could not be set, so every command may ask", "error", err)
		}
	}
	if err := r.sessions.remember(key, s.agy); err != nil {
		r.log.Warn("antigravity: the session of a conversation could not be kept", "error", err)
	}
	return nil
}

func (r *Runtime) output(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, r.binary, args...)
	cmd.Env = r.env
	cmd.SysProcAttr = groupAttrs()
	cmd.Cancel = func() error { killGroup(cmd.Process); return nil }
	cmd.WaitDelay = waitDelay
	return cmd.Output()
}

var Capabilities = run.Capabilities{SkillsByPath: true}
