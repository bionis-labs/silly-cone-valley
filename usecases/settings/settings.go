package settings

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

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

type Standup struct {
	Off       bool
	NoLede    bool
	At        int
	Quiet     bool
	QuietFrom int
	QuietTo   int
}

type Facts struct {
	Models         Models
	Windows        Windows
	BuilderMemory  bool
	ReviewerMemory bool
	ResearchMemory bool
	BuilderCompact bool
	Breakers       bool
	Chrome         bool
	CLIUpdates     bool
	SkillUpdates   bool
	DefaultRuntime string
	Standup        Standup
	Team           string
	LogLevel       string
	MaxLive        int
	Set            map[string]bool
}

type Source string

const (
	FromSettings    Source = "settings"
	FromEnvironment Source = "environment"
	FromDefault     Source = "default"
)

type Entry struct {
	Group    string
	Key      string
	Label    string
	Value    string
	Variable string
	Source   Source
	Editable bool
	Input    string
}

type Store interface {
	Load(ctx context.Context) (domain.LiveOverrides, bool, error)
	Save(ctx context.Context, overrides domain.LiveOverrides) error
}

type Log interface {
	AppendSettingsChanged(ctx context.Context, change domain.SettingsChanged) error
}

var ErrNoStore = errors.New("settings: this engine keeps no settings file")

type Service struct {
	facts     Facts
	base      domain.LiveSettings
	store     Store
	log       Log
	now       func() time.Time
	logger    *slog.Logger
	saving    sync.Mutex
	mu        sync.RWMutex
	overrides domain.LiveOverrides
	changed   []func(domain.LiveKey)
}

func New(facts Facts, store Store) *Service {
	return &Service{facts: facts, base: baseOf(facts), store: store, logger: slog.New(slog.DiscardHandler)}
}

func (s *Service) WithLog(log Log, now func() time.Time) *Service {
	s.log, s.now = log, now
	return s
}

func (s *Service) WithLogger(logger *slog.Logger) *Service {
	s.logger = logger
	return s
}

func baseOf(f Facts) domain.LiveSettings {
	setting := func(model, variable string) domain.ModelSetting {
		return domain.ModelSetting{Model: model, Explicit: f.Set[variable]}
	}
	return domain.LiveSettings{
		Models: domain.ModelTable{
			Host:     setting(f.Models.Host, "SCV_MODEL_HOST"),
			Builder:  setting(f.Models.Builder, "SCV_MODEL_BUILDER"),
			Reviewer: setting(f.Models.Reviewer, "SCV_MODEL_REVIEWER"),
			Fast:     setting(f.Models.Fast, "SCV_MODEL_FAST"),
			Deep:     setting(f.Models.Deep, "SCV_MODEL_DEEP"),
		},
		MaxLive:      f.MaxLive,
		NoBreakers:   !f.Breakers,
		Chrome:       f.Chrome,
		CLIUpdates:   f.CLIUpdates,
		SkillUpdates: f.SkillUpdates,

		DefaultRuntime: runtimeOf(f.DefaultRuntime),
	}
}

func (s *Service) Load(ctx context.Context) error {
	if s.store == nil {
		return nil
	}
	overrides, found, err := s.store.Load(ctx)
	if err != nil {
		return fmt.Errorf("settings: read: %w", err)
	}
	if !found {
		return nil
	}
	s.mu.Lock()
	s.overrides = overrides
	s.mu.Unlock()
	if shadowed := s.shadowed(overrides); len(shadowed) > 0 {
		s.logger.Warn("settings: values saved in Settings win over variables that are also set", "variables", shadowed)
	}
	return nil
}

func (s *Service) shadowed(overrides domain.LiveOverrides) []string {
	var variables []string
	for _, e := range entries(s.facts, s.base) {
		if _, saved := overrides.Value(domain.LiveKey(e.Key)); saved && s.facts.Set[e.Variable] {
			variables = append(variables, e.Variable)
		}
	}
	return variables
}

func (s *Service) OnChange(notify func(domain.LiveKey)) {
	s.saving.Lock()
	defer s.saving.Unlock()
	s.changed = append(s.changed, notify)
}

func (s *Service) Live() domain.LiveSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.overrides.Apply(s.base)
}

func (s *Service) Set(ctx context.Context, key string, value *string) ([]Entry, error) {
	parsed, err := domain.ParseLiveKey(key)
	if err != nil {
		return nil, err
	}
	s.saving.Lock()
	s.mu.RLock()
	next, changes, err := s.overrides.Change(parsed, value, s.stamp())
	s.mu.RUnlock()
	if err == nil && s.store == nil {
		err = ErrNoStore
	}
	if err == nil && len(changes) > 0 {
		err = s.store.Save(ctx, next)
	}
	if err != nil {
		s.saving.Unlock()
		return nil, err
	}
	if len(changes) == 0 {
		s.saving.Unlock()
		return s.Entries(), nil
	}
	s.mu.Lock()
	s.overrides = next
	s.mu.Unlock()
	s.record(ctx, changes)
	notify := s.changed
	s.saving.Unlock()
	for _, f := range notify {
		f(parsed)
	}
	return s.Entries(), nil
}

func (s *Service) stamp() time.Time {
	if s.now == nil {
		return time.Time{}
	}
	return s.now()
}

func (s *Service) record(ctx context.Context, changes []domain.SettingsChanged) {
	if s.log == nil {
		return
	}
	for _, change := range changes {
		if err := s.log.AppendSettingsChanged(context.WithoutCancel(ctx), change); err != nil {
			s.logger.ErrorContext(ctx, "settings: the change is saved and in effect but could not be written to the event log", "key", string(change.Key), "error", err)
		}
	}
}

func (s *Service) Entries() []Entry {
	s.mu.RLock()
	overrides := s.overrides
	s.mu.RUnlock()
	live := overrides.Apply(s.base)
	out := entries(s.facts, live)
	for i, e := range out {
		switch _, overridden := overrides.Value(domain.LiveKey(e.Key)); {
		case overridden:
			out[i].Source = FromSettings
		case s.facts.Set[e.Variable]:
			out[i].Source = FromEnvironment
		default:
			out[i].Source = FromDefault
		}
		if input, editable := inputOf(domain.LiveKey(e.Key), live); editable {
			out[i].Editable, out[i].Input = true, input
		}
	}
	return out
}

func inputOf(key domain.LiveKey, live domain.LiveSettings) (string, bool) {
	switch key {
	case domain.LiveModelFast:
		return live.Models.Fast.Model, true
	case domain.LiveModelDeep:
		return live.Models.Deep.Model, true
	case domain.LiveMaxLive:
		return strconv.Itoa(live.MaxLive), true
	case domain.LiveBreakers:
		return onOff(!live.NoBreakers), true
	case domain.LiveChrome:
		return onOff(live.Chrome), true
	case domain.LiveCLIUpdates:
		return onOff(live.CLIUpdates), true
	case domain.LiveSkillUpdates:
		return onOff(live.SkillUpdates), true
	case domain.LiveDefaultRuntime:
		return string(live.DefaultRuntime), true
	}
	return "", false
}

func entries(f Facts, live domain.LiveSettings) []Entry {
	return []Entry{
		{Group: "Models", Key: "model_host", Label: "Host model", Value: f.Models.Host, Variable: "SCV_MODEL_HOST"},
		{Group: "Models", Key: "model_builder", Label: "Builder model", Value: f.Models.Builder, Variable: "SCV_MODEL_BUILDER"},
		{Group: "Models", Key: "model_reviewer", Label: "Reviewer model", Value: f.Models.Reviewer, Variable: "SCV_MODEL_REVIEWER"},
		{Group: "Models", Key: "model_fast", Label: "Fast model", Value: live.Models.Fast.Model, Variable: "SCV_MODEL_FAST"},
		{Group: "Models", Key: "model_deep", Label: "Deep model", Value: live.Models.Deep.Model, Variable: "SCV_MODEL_DEEP"},
		{Group: "Context windows", Key: "window_host", Label: "Host window", Value: window(f.Windows.Host), Variable: "SCV_WINDOW_HOST"},
		{Group: "Context windows", Key: "window_builder", Label: "Builder window", Value: window(f.Windows.Builder), Variable: "SCV_WINDOW_BUILDER"},
		{Group: "Context windows", Key: "window_reviewer", Label: "Reviewer window", Value: window(f.Windows.Reviewer), Variable: "SCV_WINDOW_REVIEWER"},
		{Group: "Memory", Key: "memory_builder", Label: "Builder memory", Value: onOff(f.BuilderMemory), Variable: "SCV_BUILDER_MEMORY"},
		{Group: "Memory", Key: "memory_reviewer", Label: "Reviewer memory", Value: onOff(f.ReviewerMemory), Variable: "SCV_REVIEWER_MEMORY"},
		{Group: "Memory", Key: "memory_research", Label: "Research memory", Value: onOff(f.ResearchMemory), Variable: "SCV_RESEARCH_MEMORY"},
		{Group: "Memory", Key: "compact_builder", Label: "Builder compaction", Value: onOff(f.BuilderCompact), Variable: "SCV_BUILDER_COMPACT"},
		{Group: "Safety", Key: "breakers", Label: "Circuit breakers", Value: onOff(!live.NoBreakers), Variable: "SCV_BREAKERS"},
		{Group: "Browser", Key: "chrome", Label: "Use my Chrome", Value: onOff(live.Chrome), Variable: "SCV_CHROME"},
		{Group: "Updates", Key: "cli_updates", Label: "Update CLIs automatically", Value: onOff(live.CLIUpdates), Variable: "SCV_CLI_UPDATES"},
		{Group: "Updates", Key: "skill_updates", Label: "Update skills automatically", Value: onOff(live.SkillUpdates), Variable: "SCV_SKILL_UPDATES"},
		{Group: "Standup", Key: "standup_at", Label: "Standup time", Value: standupAt(f.Standup), Variable: "SCV_STANDUP_AT"},
		{Group: "Standup", Key: "quiet_hours", Label: "Quiet hours", Value: quietHours(f.Standup), Variable: "SCV_QUIET_HOURS"},
		{Group: "Standup", Key: "standup_lede", Label: "Host lede", Value: onOff(!f.Standup.NoLede), Variable: "SCV_STANDUP_LEDE"},
		{Group: "Runs", Key: "max_live", Label: "Live runs at once", Value: maxLive(live.MaxLive), Variable: "SCV_MAX_LIVE"},
		{Group: "Team", Key: "team", Label: "Starting team", Value: f.Team, Variable: "SCV_TEAM"},
		{Group: "Team", Key: "default_runtime", Label: "Default agent", Value: string(live.DefaultRuntime), Variable: "SCV_DEFAULT_RUNTIME"},
		{Group: "Logging", Key: "log_level", Label: "Log level", Value: strings.ToLower(f.LogLevel), Variable: "SCV_LOG_LEVEL"},
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func maxLive(runs int) string {
	if runs == 0 {
		return "no limit"
	}
	return fmt.Sprint(runs)
}

func window(tokens int) string {
	if tokens == 0 {
		return "The CLI's own window"
	}
	return fmt.Sprintf("%d tokens", tokens)
}

func clock(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }

func standupAt(s Standup) string {
	if s.Off {
		return "off"
	}
	return clock(s.At)
}

func quietHours(s Standup) string {
	if !s.Quiet {
		return "none"
	}
	return clock(s.QuietFrom) + "-" + clock(s.QuietTo)
}

func runtimeOf(name string) domain.RuntimeKind {
	kind, err := domain.ParseRuntimeKind(name)
	if err != nil {
		return domain.RuntimeClaude
	}
	return kind
}
