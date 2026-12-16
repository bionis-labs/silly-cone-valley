package codexcli

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const handshakeWait = 30 * time.Second

var ErrCompactUnsupported = errors.New("codex keeps its own context and is not compacted by the app")

type Options struct {
	Binary   string
	Env      []string
	Home     string
	AuthFrom string
	ProbeDir string
	Logger   *slog.Logger
}

type Runtime struct {
	binary    string
	env       []string
	home      string
	authFrom  string
	probeDir  string
	log       *slog.Logger
	threads   *threads
	catalogue catalogue
}

func New(opts Options) *Runtime {
	return &Runtime{
		binary: cmp.Or(opts.Binary, "codex"), env: opts.Env, home: opts.Home, authFrom: opts.AuthFrom, probeDir: cmp.Or(opts.ProbeDir, "."),
		log: cmp.Or(opts.Logger, slog.New(slog.DiscardHandler)), threads: &threads{path: filepath.Join(opts.Home, "threads.json")},
	}
}

func (r *Runtime) Probe(ctx context.Context) (run.RuntimeInfo, error) {
	cmd := exec.CommandContext(ctx, r.binary, "--version")
	cmd.Env = r.env
	out, err := cmd.Output()
	if err != nil {
		return run.RuntimeInfo{}, fmt.Errorf("%w: %v", run.ErrStartFailed, err)
	}
	return run.RuntimeInfo{Version: strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(out)), "codex-cli")), FailClosed: true}, nil
}

func (r *Runtime) Sweep(context.Context, string, string) (int, error) { return 0, nil }

func (r *Runtime) Compact(context.Context, run.CompactSpec) (run.CompactResult, error) {
	return run.CompactResult{}, ErrCompactUnsupported
}

func tomlString(value string) string {
	body, _ := json.Marshal(value)
	return string(body)
}

func tomlList(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = tomlString(value)
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

type gatewayConfig struct {
	Servers map[string]struct {
		URL string `json:"url"`
	} `json:"mcpServers"`
}

func gatewayURL(config string) string {
	var parsed gatewayConfig
	if config == "" || json.Unmarshal([]byte(config), &parsed) != nil {
		return ""
	}
	return parsed.Servers["scv"].URL
}

const tokenEnv = "SCV_MCP_TOKEN"

func sessionArgs(spec run.SessionSpec) []string {
	args := []string{"app-server"}
	if url := gatewayURL(spec.MCPConfig); url != "" {
		args = append(args, "-c", "mcp_servers.scv.url="+tomlString(url), "-c", "mcp_servers.scv.bearer_token_env_var="+tomlString(tokenEnv))
	}
	if roots := slices.Concat(spec.AddDirs); len(roots) > 0 {
		args = append(args, "-c", "sandbox_workspace_write.writable_roots="+tomlList(roots))
	}
	return args
}

func (r *Runtime) environment(spec run.SessionSpec) []string {
	env := slices.Concat(r.env, spec.Env)
	if !spec.OwnSetup && r.home != "" {
		env = append(env, "CODEX_HOME="+r.home)
	}
	return env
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
		if err := prepareHome(r.home, r.authFrom); err != nil {
			return nil, fmt.Errorf("%w: the Codex folder: %v", run.ErrStartFailed, err)
		}
	}
	p, err := startProcess(r.binary, sessionArgs(spec), r.environment(spec), spec.Dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", run.ErrStartFailed, err)
	}
	s := newSession(spec, r.log, p)
	s.model = spec.Model
	p.pump(s.onLine, s.onExit)
	if err := r.open(ctx, s); err != nil {
		_, _ = s.Stop(ctx, time.Second)
		return nil, err
	}
	return s, nil
}

func (r *Runtime) open(ctx context.Context, s *session) error {
	result, err := s.rpc.request(ctx, "initialize", map[string]any{"clientInfo": map[string]any{"name": "scv", "version": "0"}}, handshakeWait)
	if err != nil {
		return fmt.Errorf("%w: initialize: %v", run.ErrStartFailed, err)
	}
	var hello struct {
		UserAgent string `json:"userAgent"`
	}
	_ = json.Unmarshal(result, &hello)
	s.info = run.RuntimeInfo{Version: hello.UserAgent, FailClosed: true}
	if err := s.rpc.notify("initialized"); err != nil {
		return fmt.Errorf("%w: %v", run.ErrStartFailed, err)
	}
	key := cmp.Or(s.spec.Session, s.spec.ID)
	settings := map[string]any{"cwd": s.spec.Dir, "approvalPolicy": "on-request", "sandbox": "danger-full-access"}
	if s.spec.Model != "" {
		settings["model"] = s.spec.Model
	}
	if s.spec.Prompt != "" {
		settings["developerInstructions"] = s.spec.Prompt
	}
	method := "thread/start"
	if s.spec.Resume {
		known, ok := r.threads.lookup(key)
		if !ok {
			return fmt.Errorf("%w: this conversation is not known to Codex any more", run.ErrStartFailed)
		}
		method, settings["threadId"] = "thread/resume", known
	}
	result, err = s.rpc.request(ctx, method, settings, handshakeWait)
	if err != nil {
		return fmt.Errorf("%w: %s: %v", run.ErrStartFailed, method, err)
	}
	var started struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if json.Unmarshal(result, &started) != nil || started.Thread.ID == "" {
		return fmt.Errorf("%w: %s answered with no thread", run.ErrStartFailed, method)
	}
	s.thread = started.Thread.ID
	if err := r.threads.remember(key, s.thread); err != nil {
		r.log.Warn("codex: the thread of a session could not be kept", "error", err)
	}
	return nil
}

var Capabilities = run.Capabilities{SkillsByPath: true}
