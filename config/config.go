package config

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

const appFolder = "scv"

const homeFolder = ".scv"

type Claude struct {
	Binary   string
	Explicit bool
	Env      []string
	Login    []string
}

type Codex struct {
	Binary string
}

type Antigravity struct {
	Binary string
}

type Models struct {
	Host     string
	Builder  string
	Reviewer string
	Fast     string
	Deep     string
}

type Windows struct {
	Host     int
	Builder  int
	Reviewer int
}

const MinWindow = 100000

type Standup struct {
	Off       bool
	NoLede    bool
	At        int
	Quiet     bool
	QuietFrom int
	QuietTo   int
}

type Team string

const (
	TeamHost Team = "host"
	TeamFull Team = "full"
)

type Port struct {
	Number   int
	Remember bool
}

const (
	minPort = 1024
	maxPort = 65535
)

type Config struct {
	LogLevel       slog.Level
	Port           Port
	Team           Team
	Root           string
	Home           string
	Claude         Claude
	Codex          Codex
	Antigravity    Antigravity
	Models         Models
	Windows        Windows
	BuilderMemory  bool
	BuilderCompact bool
	ReviewerMemory bool
	ResearchMemory bool
	Breakers       bool
	Chrome         bool
	CLIUpdates     bool
	SkillUpdates   bool
	DefaultRuntime string
	Standup        Standup
	MaxLive        int
	Set            map[string]bool
}

var claudeEnvKeys = []string{
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "LANG", "LC_ALL", "LC_CTYPE", "TZ", "TMPDIR",
	"CLAUDE_CONFIG_DIR", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS",
}

func (c Config) RunDir() string { return filepath.Join(c.Root, "run") }

func (c Config) LogsDir() string { return filepath.Join(c.Root, "logs") }

func (c Config) WorkspacesDir() string { return filepath.Join(c.Root, "ws") }

func (c Config) VaultDir() string { return filepath.Join(c.Root, "vault") }

func (c Config) SharedDir() string { return filepath.Join(c.Root, "shared") }

func (c Config) UploadsDir() string { return filepath.Join(c.Root, "uploads") }

func (c Config) SignalsDir() string { return filepath.Join(c.Root, "signals") }

func (c Config) SignalCopiesDir() string { return filepath.Join(c.Root, "signal-copies") }

func (c Config) AlwaysBluePath() string { return filepath.Join(c.Root, "always-blue.json") }

func (c Config) SkillsDir() string { return filepath.Join(c.Root, "skills") }

func (c Config) NotificationsPath() string { return filepath.Join(c.Root, "notifications.json") }

func (c Config) AppearancePath() string { return filepath.Join(c.Root, "appearance.json") }

func (c Config) WeatherPath() string { return filepath.Join(c.Root, "weather.json") }

func (c Config) PullWatchPath() string { return filepath.Join(c.Root, "github-watch.json") }

func (c Config) PullFixesPath() string { return filepath.Join(c.Root, "github-fixes.json") }

func (c Config) PushDir() string { return filepath.Join(c.Root, "push") }

func (c Config) SettingsPath() string { return filepath.Join(c.Root, "settings.json") }

func (c Config) SkillRunsDir() string { return filepath.Join(c.SkillsDir(), "runs") }

func (c Config) OwnerSkillsDir() string {
	for _, entry := range c.Claude.Login {
		if dir, ok := strings.CutPrefix(entry, "CLAUDE_CONFIG_DIR="); ok && dir != "" {
			return filepath.Join(dir, "skills")
		}
	}
	return filepath.Join(c.Home, ".claude", "skills")
}

func (c Config) CodexDir() string { return filepath.Join(c.Root, "codex") }

func (c Config) AntigravityDir() string { return filepath.Join(c.Root, "antigravity") }

func (c Config) PersonaDir() string { return filepath.Join(c.Root, "persona") }

func (c Config) WithLoginEnvironment(environ []string) Config {
	c.Claude.Login = loginEnvironment(environ, c.Root)
	return c
}

func (c Config) WithLoginPath(path string) Config {
	if path == "" {
		return c
	}
	if len(c.Claude.Login) > 0 {
		c.Claude.Login = append(withoutPath(c.Claude.Login), "PATH="+path)
	}
	if hasPath(c.Claude.Env) {
		c.Claude.Env = append(withoutPath(c.Claude.Env), "PATH="+path)
	}
	return c
}

func hasPath(env []string) bool {
	return slices.ContainsFunc(env, func(entry string) bool { return strings.HasPrefix(entry, "PATH=") })
}

func withoutPath(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(entry string) bool { return strings.HasPrefix(entry, "PATH=") })
}

var loginDropped = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"}

func loginEnvironment(environ []string, root string) []string {
	var kept []string
	for _, entry := range environ {
		name, value, ok := strings.Cut(entry, "=")
		switch {
		case !ok, strings.HasPrefix(name, "SCV_"), slices.Contains(loginDropped, name), holds(root, value):
		default:
			kept = append(kept, entry)
		}
	}
	return kept
}

func holds(root, value string) bool {
	return root != "" && (value == root || strings.HasPrefix(value, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator)))
}

func (c Config) DatabasePath() string {
	return filepath.Join(c.Root, "engine", appFolder+".db")
}

const (
	defaultClaudeBinary  = "claude"
	defaultBuilderWindow = 200000
	defaultStandupAt     = 9 * 60
)

func Defaults(root, home string) Config {
	return Config{
		Root:           root,
		Home:           home,
		Claude:         Claude{Binary: defaultClaudeBinary},
		Codex:          Codex{Binary: "codex"},
		Antigravity:    Antigravity{Binary: "agy"},
		Models:         Models{Host: "opus", Builder: "sonnet", Reviewer: "opus", Fast: "haiku", Deep: "opus"},
		Windows:        Windows{Builder: defaultBuilderWindow},
		BuilderMemory:  true,
		BuilderCompact: true,
		ReviewerMemory: true,
		Breakers:       true,
		CLIUpdates:     true,
		SkillUpdates:   true,
		DefaultRuntime: "claude",
		Team:           TeamHost,
		Port:           Port{Remember: true},
		Standup:        Standup{At: defaultStandupAt},
	}
}

func Load(lookup func(string) string) (Config, error) {
	var errs []error
	cfg := Defaults("", "")
	cfg.Set = map[string]bool{}
	getenv := func(key string) string {
		value := lookup(key)
		if value != "" && strings.HasPrefix(key, "SCV_") {
			cfg.Set[key] = true
		}
		return value
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(cmp.Or(getenv("SCV_LOG_LEVEL"), "info"))); err != nil {
		errs = append(errs, fmt.Errorf("SCV_LOG_LEVEL: %w", err))
	}

	root, err := resolveRoot(getenv, runtime.GOOS)
	if err != nil {
		errs = append(errs, err)
	} else {
		root = withLinksResolved(root)
	}
	cfg.Root = root
	cfg.Home = cmp.Or(getenv("HOME"), getenv("USERPROFILE"))
	if cfg.Home == "" {
		errs = append(errs, errors.New("HOME and USERPROFILE are not set, and without a home folder the secret locations cannot be denied"))
	}
	claude, err := loadClaude(getenv)
	if err != nil {
		errs = append(errs, err)
	}
	cfg.Claude = claude
	cfg.Codex = Codex{Binary: cmp.Or(getenv("SCV_CODEX_BIN"), "codex")}
	cfg.Antigravity = Antigravity{Binary: cmp.Or(getenv("SCV_ANTIGRAVITY_BIN"), "agy")}
	cfg.Models = Models{
		Host:     cmp.Or(getenv("SCV_MODEL_HOST"), cfg.Models.Host),
		Builder:  cmp.Or(getenv("SCV_MODEL_BUILDER"), cfg.Models.Builder),
		Reviewer: cmp.Or(getenv("SCV_MODEL_REVIEWER"), cfg.Models.Reviewer),
		Fast:     cmp.Or(getenv("SCV_MODEL_FAST"), cfg.Models.Fast),
		Deep:     cmp.Or(getenv("SCV_MODEL_DEEP"), cfg.Models.Deep),
	}
	cfg.Windows = Windows{
		Host:     window(getenv, "SCV_WINDOW_HOST", cfg.Windows.Host, &errs),
		Builder:  window(getenv, "SCV_WINDOW_BUILDER", cfg.Windows.Builder, &errs),
		Reviewer: window(getenv, "SCV_WINDOW_REVIEWER", cfg.Windows.Reviewer, &errs),
	}
	cfg.BuilderMemory = onOff(getenv, "SCV_BUILDER_MEMORY", cfg.BuilderMemory, &errs)
	cfg.ReviewerMemory = onOff(getenv, "SCV_REVIEWER_MEMORY", cfg.ReviewerMemory, &errs)
	cfg.ResearchMemory = onOff(getenv, "SCV_RESEARCH_MEMORY", cfg.ResearchMemory, &errs)
	cfg.BuilderCompact = onOff(getenv, "SCV_BUILDER_COMPACT", cfg.BuilderCompact, &errs)
	cfg.Breakers = onOff(getenv, "SCV_BREAKERS", cfg.Breakers, &errs)
	cfg.Chrome = onOff(getenv, "SCV_CHROME", cfg.Chrome, &errs)
	cfg.CLIUpdates = onOff(getenv, "SCV_CLI_UPDATES", cfg.CLIUpdates, &errs)
	cfg.SkillUpdates = onOff(getenv, "SCV_SKILL_UPDATES", cfg.SkillUpdates, &errs)
	cfg.Standup = loadStandup(getenv, &errs)
	cfg.Team = loadTeam(getenv, &errs)
	cfg.DefaultRuntime = loadDefaultRuntime(getenv, &errs)
	cfg.Port = loadPort(getenv, &errs)
	cfg.MaxLive = loadMaxLive(getenv, &errs)

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

func loadPort(getenv func(string) string, errs *[]error) Port {
	raw := getenv("SCV_PORT")
	if raw == "" {
		return Port{Remember: true}
	}
	number, err := strconv.Atoi(raw)
	if err != nil || number != 0 && (number < minPort || number > maxPort) {
		*errs = append(*errs, fmt.Errorf("SCV_PORT: %q is not 0 (a random port) or a port from %d to %d", raw, minPort, maxPort))
		return Port{Remember: true}
	}
	return Port{Number: number}
}

func loadMaxLive(getenv func(string) string, errs *[]error) int {
	raw := getenv("SCV_MAX_LIVE")
	if raw == "" {
		return 0
	}
	runs, err := strconv.Atoi(raw)
	if err != nil || runs < 0 {
		*errs = append(*errs, fmt.Errorf("SCV_MAX_LIVE: %q is not 0 (no limit) or a number of runs", raw))
		return 0
	}
	return runs
}

func loadTeam(getenv func(string) string, errs *[]error) Team {
	switch raw := getenv("SCV_TEAM"); Team(raw) {
	case "", TeamHost:
		return TeamHost
	case TeamFull:
		return TeamFull
	default:
		*errs = append(*errs, fmt.Errorf("SCV_TEAM: %q is not host or full", raw))
		return TeamHost
	}
}

var RuntimeNames = []string{"claude", "codex", "antigravity"}

func loadDefaultRuntime(getenv func(string) string, errs *[]error) string {
	raw := getenv("SCV_DEFAULT_RUNTIME")
	if raw == "" {
		return RuntimeNames[0]
	}
	if !slices.Contains(RuntimeNames, raw) {
		*errs = append(*errs, fmt.Errorf("SCV_DEFAULT_RUNTIME: %q is not %s", raw, strings.Join(RuntimeNames, ", ")))
		return RuntimeNames[0]
	}
	return raw
}

func loadClaude(getenv func(string) string) (Claude, error) {
	claude := Claude{Binary: cmp.Or(getenv("SCV_CLAUDE_BIN"), defaultClaudeBinary), Explicit: getenv("SCV_CLAUDE_BIN") != ""}
	var err error
	if strings.ContainsRune(claude.Binary, filepath.Separator) && !filepath.IsAbs(claude.Binary) {
		err = fmt.Errorf("SCV_CLAUDE_BIN: %q must be a bare name or an absolute path", claude.Binary)
	}
	for _, key := range claudeEnvKeys {
		if value := getenv(key); value != "" {
			claude.Env = append(claude.Env, key+"="+value)
		}
	}
	return claude, err
}

func resolveRoot(getenv func(string) string, goos string) (string, error) {
	if root := getenv("SCV_ROOT"); root != "" {
		if !filepath.IsAbs(root) {
			return "", fmt.Errorf("SCV_ROOT: %q must be an absolute path", root)
		}
		return root, nil
	}
	switch goos {
	case "darwin":
		if home := getenv("HOME"); home != "" {
			return filepath.Join(home, homeFolder), nil
		}
		return "", errors.New("HOME is not set and SCV_ROOT is empty")
	case "windows":
		if base := getenv("LOCALAPPDATA"); base != "" {
			return filepath.Join(base, appFolder), nil
		}
		return "", errors.New("LOCALAPPDATA is not set and SCV_ROOT is empty")
	default:
		if base := getenv("XDG_DATA_HOME"); base != "" {
			return filepath.Join(base, appFolder), nil
		}
		if home := getenv("HOME"); home != "" {
			return filepath.Join(home, homeFolder), nil
		}
		return "", errors.New("neither XDG_DATA_HOME nor HOME is set and SCV_ROOT is empty")
	}
}

func (c Config) GitScratchDir() string { return filepath.Join(c.Root, "gitscratch") }

func (c Config) FolderListsDir() string { return filepath.Join(c.Root, "folder-lists") }

func window(getenv func(string) string, key string, fallback int, errs *[]error) int {
	raw := getenv(key)
	if raw == "" {
		return fallback
	}
	tokens, err := strconv.Atoi(raw)
	if err != nil || tokens != 0 && tokens < MinWindow {
		*errs = append(*errs, fmt.Errorf("%s: %q is not 0 (the CLI's own window) or a token count of at least %d", key, raw, MinWindow))
		return fallback
	}
	return tokens
}

func onOff(getenv func(string) string, key string, fallback bool, errs *[]error) bool {
	switch value := getenv(key); value {
	case "":
		return fallback
	case "on":
		return true
	case "off":
		return false
	default:
		*errs = append(*errs, fmt.Errorf("%s: %q is not on or off", key, value))
		return fallback
	}
}

func loadStandup(getenv func(string) string, errs *[]error) Standup {
	standup := Standup{At: defaultStandupAt}
	switch raw := getenv("SCV_STANDUP_AT"); raw {
	case "":
	case "off":
		standup.Off = true
	default:
		at, ok := timeOfDay(raw)
		if !ok {
			*errs = append(*errs, fmt.Errorf("SCV_STANDUP_AT: %q is not HH:MM (00:00 to 23:59) or off", raw))
		} else {
			standup.At = at
		}
	}
	switch raw := getenv("SCV_STANDUP_LEDE"); raw {
	case "", "on":
	case "off":
		standup.NoLede = true
	default:
		*errs = append(*errs, fmt.Errorf("SCV_STANDUP_LEDE: %q is not on or off", raw))
	}
	if raw := getenv("SCV_QUIET_HOURS"); raw != "" {
		from, to, ok := quietHours(raw)
		if !ok {
			*errs = append(*errs, fmt.Errorf("SCV_QUIET_HOURS: %q is not HH:MM-HH:MM with two different times", raw))
		} else {
			standup.Quiet, standup.QuietFrom, standup.QuietTo = true, from, to
		}
	}
	return standup
}

func quietHours(raw string) (from, to int, ok bool) {
	start, end, found := strings.Cut(raw, "-")
	if !found {
		return 0, 0, false
	}
	from, fromOK := timeOfDay(start)
	to, toOK := timeOfDay(end)
	return from, to, fromOK && toOK && from != to
}

func timeOfDay(raw string) (minutes int, ok bool) {
	if len(raw) != len("HH:MM") || raw[2] != ':' {
		return 0, false
	}
	for _, i := range []int{0, 1, 3, 4} {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	hour, minute := int(raw[0]-'0')*10+int(raw[1]-'0'), int(raw[3]-'0')*10+int(raw[4]-'0')
	return hour*60 + minute, hour < 24 && minute < 60
}
