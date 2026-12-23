package bridges

import (
	"context"
	"log/slog"
	"path/filepath"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/antigravitycli"
	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
	"github.com/bionis-labs/silly-cone-valley/drivers/codexcli"
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/usecases/cliupdate"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/runtimecheck"
)

type runtimeEntry struct {
	kind     domain.RuntimeKind
	runtime  run.Runtime
	check    *runtimecheck.Service
	provider run.Provider
	source   httpapi.RuntimeSource
}

type runtimeBuilder func(ctx context.Context, cfg config.Config, env run.Environment, logger *slog.Logger) runtimeEntry

var runtimeBuilders = []runtimeBuilder{claudeEntry, codexEntry, antigravityEntry}

func openRuntimes(ctx context.Context, cfg config.Config, env run.Environment, logger *slog.Logger) []runtimeEntry {
	entries := make([]runtimeEntry, 0, len(runtimeBuilders))
	for _, build := range runtimeBuilders {
		entry := build(ctx, cfg, env, logger)
		checked := entry.check.Check(ctx)
		logger.InfoContext(ctx, string(entry.kind)+" checked", "state", string(checked.State()), "version", checked.Found())
		entries = append(entries, entry)
	}
	return entries
}

func claudeEntry(ctx context.Context, cfg config.Config, env run.Environment, logger *slog.Logger) runtimeEntry {
	cli := claudecli.New(claudecli.Options{Binary: claudecli.Locate(cfg.Claude.Binary, cfg.Claude.Explicit, cfg.Claude.Env, cfg.Home), Env: cfg.Claude.Env, WorkspaceRoot: cfg.WorkspacesDir(), PersonaRoot: cfg.PersonaDir(), Login: cfg.Claude.Login, Logger: logger})
	if swept := cli.SweepPrompts(); swept > 0 {
		logger.InfoContext(ctx, "removed session prompt files that earlier engines left in the temporary folder", "count", swept)
	}
	check := runtimecheck.New(cli, env)
	return runtimeEntry{
		kind: domain.RuntimeClaude, runtime: cli, check: check,
		provider: run.Provider{Gate: check, Capabilities: claudecli.Capabilities, Models: run.ClaudeModels(cli)},
		source:   httpapi.RuntimeSource{Check: check},
	}
}

func codexEntry(_ context.Context, cfg config.Config, env run.Environment, logger *slog.Logger) runtimeEntry {
	codex := codexcli.New(codexcli.Options{Binary: cfg.Codex.Binary, Env: cfg.Claude.Login, Home: cfg.CodexDir(), AuthFrom: filepath.Join(cfg.Home, ".codex"), ProbeDir: cfg.CodexDir(), Logger: logger})
	check := runtimecheck.New(codex, env)
	return runtimeEntry{
		kind: domain.RuntimeCodex, runtime: codex, check: check,
		provider: run.Provider{Gate: check, Capabilities: codexcli.Capabilities, Models: run.CodexModels(codex)},
		source: httpapi.RuntimeSource{Check: check, Models: codex, Resolve: func(ctx context.Context, name domain.Model, tier domain.ModelTier) string {
			return run.ResolveCodexModel(ctx, codex, name, tier)
		}},
	}
}

func antigravityEntry(_ context.Context, cfg config.Config, env run.Environment, logger *slog.Logger) runtimeEntry {
	agy := antigravitycli.New(antigravitycli.Options{Binary: cfg.Antigravity.Binary, Env: cfg.Claude.Login, Home: cfg.AntigravityDir(), ProbeDir: cfg.AntigravityDir(), Logger: logger})
	check := runtimecheck.New(agy, env)
	return runtimeEntry{
		kind: domain.RuntimeAntigravity, runtime: agy, check: check,
		provider: run.Provider{Gate: check, Capabilities: antigravitycli.Capabilities, Models: run.AntigravityModels(agy)},
		source: httpapi.RuntimeSource{Check: check, Models: agy, Resolve: func(ctx context.Context, name domain.Model, tier domain.ModelTier) string {
			return run.ResolveAntigravityModel(ctx, agy, name, tier)
		}},
	}
}

func (b *Bridges) installRuntimes(entries []runtimeEntry) {
	b.runtimes = entries
	runtimes := run.Runtimes{}
	for _, entry := range entries {
		runtimes[entry.kind] = entry.runtime
		if entry.kind == domain.RuntimeClaude {
			b.Claude = entry.check
		}
	}
	b.Runtime = runtimes
}

func (b *Bridges) withProviders(service *run.Service) *run.Service {
	for _, entry := range b.runtimes {
		service.WithProvider(entry.kind, entry.provider)
		if source, ok := entry.runtime.(run.UsageSource); ok {
			service.WithUsageSource(source)
		}
	}
	return service
}

func (b *Bridges) runtimeSources() map[domain.RuntimeKind]httpapi.RuntimeSource {
	sources := make(map[domain.RuntimeKind]httpapi.RuntimeSource, len(b.runtimes))
	for _, entry := range b.runtimes {
		source := entry.source
		source.Updated = func() cliupdate.Status { return b.CLIUpdates.Status(entry.kind) }
		sources[entry.kind] = source
	}
	return sources
}

func (b *Bridges) watchRuntimes() {
	for _, entry := range b.runtimes {
		entry.check.Watch()
	}
}

func (b *Bridges) closeRuntimes() {
	for _, entry := range b.runtimes {
		entry.check.Close()
	}
}
