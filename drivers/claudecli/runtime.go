package claudecli

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	handshakeTimeout = 30 * time.Second
	probeExitWait    = 10 * time.Second
)

type Options struct {
	Binary         string
	Env            []string
	ProbeDir       string
	WorkspaceRoot  string
	PersonaRoot    string
	Login          []string
	Logger         *slog.Logger
	InitWait       time.Duration
	CancelDeadline time.Duration
	PolicyWait     time.Duration
	SweepGrace     time.Duration
	InspectTimeout time.Duration
	MaxLineBytes   int
}

type Runtime struct {
	binary         string
	env            []string
	probeDir       string
	workspaceRoot  string
	personaRoot    string
	login          []string
	claims         *claims
	log            *slog.Logger
	initWait       time.Duration
	cancelDeadline time.Duration
	policyWait     time.Duration
	sweepGrace     time.Duration
	inspectTimeout time.Duration
	maxLineBytes   int
	models         modelCache
	warnMu         sync.Mutex
	lastWarning    string
}

func (r *Runtime) MaxLineBytes() int { return r.maxLineBytes }

func New(opts Options) *Runtime {
	return &Runtime{
		binary:        cmp.Or(opts.Binary, "claude"),
		env:           opts.Env,
		probeDir:      cmp.Or(opts.ProbeDir, os.TempDir()),
		workspaceRoot: opts.WorkspaceRoot,
		personaRoot:   opts.PersonaRoot,
		login:         opts.Login,
		claims:        newClaims(),
		log:           cmp.Or(opts.Logger, slog.New(slog.DiscardHandler)),

		initWait:       cmp.Or(opts.InitWait, defaultInitWait),
		cancelDeadline: cmp.Or(opts.CancelDeadline, defaultCancelDeadline),
		policyWait:     cmp.Or(opts.PolicyWait, run.PolicyWait),
		sweepGrace:     cmp.Or(opts.SweepGrace, defaultSweepGrace),
		inspectTimeout: cmp.Or(opts.InspectTimeout, defaultInspectTimeout),
		maxLineBytes:   cmp.Or(opts.MaxLineBytes, DefaultMaxLineBytes),
	}
}

func baseArgs() []string {
	return []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio", "--permission-mode", "default",
		"--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands",
		"--system-prompt-snapshot", "off", "--no-chrome",
	}
}

func regularBaseArgs() []string {
	return []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio",
		"--system-prompt-snapshot", "off",
	}
}

func sessionArgs(spec run.SessionSpec, promptFile string) []string {
	if spec.Regular {
		return regularSessionArgs(spec, promptFile)
	}
	args := append(baseArgs(), "--model", spec.Model, "--tools", strings.Join(spec.Tools, ","))
	if spec.MCPConfig != "" {
		args = append(args, "--mcp-config", spec.MCPConfig)
	}
	if spec.Autocompact > 0 {
		args = append(args, "--autocompact", strconv.Itoa(spec.Autocompact))
	}
	if len(spec.Agents) > 0 {
		args = append(args, "--agents", agentsJSON(spec.Agents))
	}
	return withSession(args, spec)
}

func regularSessionArgs(spec run.SessionSpec, promptFile string) []string {
	args := append(regularBaseArgs(), "--model", spec.Model, "--disallowedTools", strings.Join(domain.SessionToolsOff(), ","))
	if !spec.OwnSetup {
		args = append(args, "--permission-mode", plainPermissionMode)
	}
	if spec.Chrome {
		args = append(args, "--chrome")
	} else {
		args = append(args, "--no-chrome")
	}
	if settings := launchSettings(spec); settings != "" {
		args = append(args, "--settings", settings)
	}
	if promptFile != "" {
		args = append(args, "--append-system-prompt-file", promptFile)
	}
	for _, dir := range spec.AddDirs {
		args = append(args, "--add-dir", dir)
	}
	if spec.MCPConfig != "" {
		args = append(args, "--mcp-config", spec.MCPConfig)
	}
	if spec.Autocompact > 0 {
		args = append(args, "--autocompact", strconv.Itoa(spec.Autocompact))
	}
	if len(spec.Agents) > 0 {
		args = append(args, "--agents", agentsJSON(spec.Agents))
	}
	return withSession(args, spec)
}

type settingsFile struct {
	DisableAllHooks  bool              `json:"disableAllHooks,omitzero"`
	Permissions      *permissionRules  `json:"permissions,omitzero"`
	ClaudeMdExcludes []string          `json:"claudeMdExcludes,omitzero"`
	SkillOverrides   map[string]string `json:"skillOverrides,omitzero"`
}

type permissionRules struct {
	Allow []string `json:"allow"`
}

func launchSettings(spec run.SessionSpec) string {
	settings := settingsFile{DisableAllHooks: !spec.OwnSetup, ClaudeMdExcludes: spec.Excludes}
	if len(spec.Allowed) > 0 {
		settings.Permissions = &permissionRules{Allow: spec.Allowed}
	}
	if len(spec.HiddenSkills) > 0 {
		settings.SkillOverrides = make(map[string]string, len(spec.HiddenSkills))
		for _, name := range spec.HiddenSkills {
			settings.SkillOverrides[name] = "off"
		}
	}
	if !settings.DisableAllHooks && settings.Permissions == nil && len(settings.ClaudeMdExcludes) == 0 && settings.SkillOverrides == nil {
		return ""
	}
	body, _ := json.Marshal(settings)
	return string(body)
}

const plainPermissionMode = "auto"

var plainSetupEnv = []string{"CLAUDE_CODE_DISABLE_CLAUDE_MDS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1"}

const (
	promptPrefix = "scv-prompt-"
	promptSuffix = ".md"
	stalePrompt  = 24 * time.Hour
)

func writePrompt(prompt string) (string, error) {
	if prompt == "" {
		return "", nil
	}
	f, err := os.CreateTemp("", promptPrefix+"*"+promptSuffix)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(prompt)
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func removePrompt(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}

func (r *Runtime) SweepPrompts() int { return sweepPrompts(os.TempDir(), time.Now()) }

func sweepPrompts(dir string, now time.Time) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	swept := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, promptPrefix) || !strings.HasSuffix(name, promptSuffix) || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Mode().Perm() != 0o600 || now.Sub(info.ModTime()) < stalePrompt {
			continue
		}
		if os.Remove(filepath.Join(dir, name)) == nil {
			swept++
		}
	}
	return swept
}

func withSession(args []string, spec run.SessionSpec) []string {
	session := cmp.Or(spec.Session, spec.ID)
	if spec.Resume {
		return append(args, "--resume", session)
	}
	return append(args, "--session-id", session)
}

func hookRegistration() map[string]any {
	return map[string]any{"PreToolUse": []any{map[string]any{"matcher": "*", "hookCallbackIds": []string{"policy"}, "onFailure": "block"}}}
}

func handshake(ctx context.Context, c *control) (run.RuntimeInfo, error) {
	r, err := c.request(ctx, map[string]any{"subtype": "initialize", "hooks": hookRegistration()}, handshakeTimeout)
	if err != nil {
		return run.RuntimeInfo{}, fmt.Errorf("%w: initialize: %v", run.ErrStartFailed, err)
	}
	var resp initResponse
	if err := json.Unmarshal(r.Response, &resp); err != nil {
		return run.RuntimeInfo{}, fmt.Errorf("%w: initialize answer: %v", run.ErrStartFailed, err)
	}
	if resp.PermissionMode == "plan" {
		if _, err := c.request(ctx, map[string]any{"subtype": "set_permission_mode", "mode": "default"}, handshakeTimeout); err != nil {
			return run.RuntimeInfo{}, fmt.Errorf("%w: the session started in plan mode and could not leave it: %v", run.ErrStartFailed, err)
		}
	}
	failClosed := resp.FailClosed && resp.HooksApplied != nil && *resp.HooksApplied
	return run.RuntimeInfo{Version: resp.Version, Capabilities: resp.Capabilities, FailClosed: failClosed}, nil
}

func (r *Runtime) environment(extra []string) []string { return buildEnv(r.env, extra) }

func (r *Runtime) loginEnvironment(extra []string) []string {
	base := r.login
	if len(base) == 0 {
		base = r.env
	}
	return slices.Concat(base, extra)
}

func (r *Runtime) sessionEnvironment(spec run.SessionSpec) []string {
	switch {
	case spec.Regular && spec.OwnSetup:
		return r.loginEnvironment(spec.Env)
	case spec.Regular:
		return r.loginEnvironment(slices.Concat(spec.Env, plainSetupEnv))
	}
	return r.environment(spec.Env)
}

func (r *Runtime) Probe(ctx context.Context) (run.RuntimeInfo, error) {
	p, err := startProcess(r.binary, baseArgs(), r.environment(nil), r.probeDir)
	if err != nil {
		return run.RuntimeInfo{}, fmt.Errorf("%w: %v", run.ErrStartFailed, err)
	}
	c := &control{p: p}
	p.pump(r.maxLineBytes, func(raw []byte) { routeResponse(c, raw) }, func() {}, func(run.ExitInfo) {})
	info, err := handshake(ctx, c)
	p.closeStdin()
	select {
	case <-p.done:
	case <-time.After(probeExitWait):
		p.kill()
	}
	return info, err
}

func routeResponse(c *control, raw []byte) {
	var l line
	if json.Unmarshal(raw, &l) == nil && l.Type == "control_response" {
		c.resolve(l)
	}
}

func (r *Runtime) validate(spec run.SessionSpec) error {
	switch {
	case spec.ID == "":
		return errors.New("session id is required")
	case spec.Controller == nil:
		return errors.New("controller is required")
	}
	if spec.Regular {
		return r.launchableRegular(spec.Dir, spec.InPlace)
	}
	return r.launchable(spec.Dir)
}

func (r *Runtime) launchableRegular(dir string, inPlace bool) error {
	switch {
	case r.personaRoot == "":
		return errors.New("the persona folder root is not configured")
	case strings.ContainsRune(r.binary, filepath.Separator) && !filepath.IsAbs(r.binary):
		return fmt.Errorf("binary %q must be a bare name or an absolute path", r.binary)
	case inPlace && !filepath.IsAbs(dir):
		return fmt.Errorf("dir %q of a folder root is not an absolute path", dir)
	case !inPlace && !strictlyInside(r.personaRoot, dir) && !domain.IsEngineWorktree(dir):
		return fmt.Errorf("dir %q is neither below the persona folder root %q nor a worktree the app made", dir, r.personaRoot)
	}
	return nil
}

func (r *Runtime) launchable(dir string) error {
	switch {
	case r.workspaceRoot == "":
		return errors.New("the workspace root is not configured")
	case strings.ContainsRune(r.binary, filepath.Separator) && !filepath.IsAbs(r.binary):
		return fmt.Errorf("binary %q must be a bare name or an absolute path", r.binary)
	case !strictlyInside(r.workspaceRoot, dir):
		return fmt.Errorf("dir %q is not below the workspace root %q", dir, r.workspaceRoot)
	}
	return nil
}

func strictlyInside(root, dir string) bool {
	if !filepath.IsAbs(root) || !filepath.IsAbs(dir) {
		return false
	}
	resolvedRoot, resolvedDir := realPath(root), realPath(dir)
	return resolvedDir != resolvedRoot && within(resolvedRoot, resolvedDir)
}

func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

func (r *Runtime) Start(ctx context.Context, spec run.SessionSpec) (run.Session, error) {
	if err := r.validate(spec); err != nil {
		return nil, fmt.Errorf("%w: %v", run.ErrStartFailed, err)
	}
	spec.Dir = realPath(spec.Dir)
	mine, ok := r.claims.acquire(spec.Dir, spec.InPlace)
	if !ok {
		return nil, fmt.Errorf("%w: another live session already uses %s or a folder inside or around it", run.ErrStartFailed, spec.Dir)
	}
	promptFile, err := writePrompt(spec.Prompt)
	if err != nil {
		r.claims.release(mine)
		return nil, fmt.Errorf("%w: the session's prompt: %v", run.ErrStartFailed, err)
	}
	p, err := startProcess(r.binary, sessionArgs(spec, promptFile), r.sessionEnvironment(spec), spec.Dir)
	if err != nil {
		r.claims.release(mine)
		removePrompt(promptFile)
		return nil, fmt.Errorf("%w: %v", run.ErrStartFailed, err)
	}
	s := newSession(spec, r.log, p, r.claims, mine)
	s.promptFile = promptFile
	s.initWait, s.cancelDeadline, s.policyWait, s.sweepGrace, s.maxLineBytes = r.initWait, r.cancelDeadline, r.policyWait, r.sweepGrace, r.maxLineBytes
	p.pump(r.maxLineBytes, s.onLine, s.onOversize, s.onExit)
	info, err := handshake(ctx, s.ctl)
	if err == nil && !info.FailClosed {
		err = run.ErrUnsafeRuntime
	}
	if err != nil {
		_, _ = s.Stop(ctx, time.Second)
		return nil, err
	}
	s.info = info
	return s, nil
}

func (r *Runtime) Sweep(ctx context.Context, dir, session string) (int, error) {
	if !strictlyInside(r.workspaceRoot, dir) && !strictlyInside(r.personaRoot, dir) && !domain.IsEngineWorktree(dir) {
		if session == "" || !filepath.IsAbs(dir) {
			return 0, nil
		}
		return sweepDir(ctx, dir, r.sweepGrace, func(pid int) bool { return carriesSession(pid, session) }), nil
	}
	resolved := realPath(dir)
	if r.claims.busy(resolved, nil) {
		return 0, fmt.Errorf("refusing to sweep %q: a live session uses it", dir)
	}
	var only func(int) bool
	if strictlyInside(r.personaRoot, dir) || domain.IsEngineWorktree(dir) {
		only = launchedByTheEngine
	}
	return sweepDir(ctx, resolved, r.sweepGrace, only), nil
}

func onlyForSession(spec run.SessionSpec) func(int) bool {
	if spec.Regular || domain.IsEngineWorktree(spec.Dir) {
		return launchedByTheEngine
	}
	return nil
}

func agentsJSON(agents []run.AgentSpec) string {
	defined := make(map[string]any, len(agents))
	for _, a := range agents {
		definition := map[string]any{"description": a.Description, "prompt": a.Prompt, "tools": a.Tools}
		if a.Model != "" {
			definition["model"] = a.Model
		}
		defined[a.Name] = definition
	}
	body, _ := json.Marshal(defined)
	return string(body)
}

var Capabilities = run.Capabilities{Subagents: true, Compaction: true}
