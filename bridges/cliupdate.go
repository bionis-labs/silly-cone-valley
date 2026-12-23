package bridges

import (
	"context"
	"log/slog"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/cliupdater"
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/usecases/cliupdate"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var pinnedBy = map[domain.RuntimeKind]string{
	domain.RuntimeClaude:      "SCV_CLAUDE_BIN",
	domain.RuntimeCodex:       "SCV_CODEX_BIN",
	domain.RuntimeAntigravity: "SCV_ANTIGRAVITY_BIN",
}

func (b *Bridges) newCLIUpdates(cfg config.Config, quiet cliupdate.Quiet, logger *slog.Logger) *cliupdate.Service {
	on := func() bool { return b.Settings.Live().CLIUpdates }
	return cliupdate.New(updatable(httpapi.Version, cfg.Set, b.runtimes), cliupdater.New(cfg.Claude.Login, cfg.Root), quiet, b.Environment).WithSwitch(on).WithLogger(logger)
}

func updatable(version string, set map[string]bool, entries []runtimeEntry) []cliupdate.CLI {
	if _, err := domain.ParseAppVersion(version); err != nil {
		return nil
	}
	var clis []cliupdate.CLI
	for _, entry := range entries {
		if !set[pinnedBy[entry.kind]] {
			clis = append(clis, cliupdate.CLI{Kind: entry.kind, Runtime: entry.check, SafeWhileRunning: entry.kind == domain.RuntimeClaude})
		}
	}
	return clis
}

type quietRuntimes struct {
	runs  *run.Service
	freed func()
}

func (q quietRuntimes) WhileQuiet(ctx context.Context, kind domain.RuntimeKind, do func()) (bool, error) {
	var idle []string
	for _, id := range q.runs.LiveOn(kind) {
		live, held, err := q.runs.LiveOf(ctx, id)
		if err != nil {
			return false, err
		}
		if held && !isIdleChat(live) {
			return false, nil
		}
		if held {
			idle = append(idle, live.ID)
		}
	}
	for _, id := range idle {
		if err := q.runs.Stop(ctx, id); err != nil {
			return false, err
		}
	}
	held := q.runs.WhileUnused(kind, do)
	if held && ctx.Err() == nil {
		q.freed()
	}
	return held, nil
}
