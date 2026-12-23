package bridges

import (
	"context"
	"log/slog"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/cliupdater"
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/usecases/cliupdate"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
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

type rosterReader interface {
	Snapshot(ctx context.Context) (roster.Snapshot, error)
}

type quietRuntimes struct {
	personas rosterReader
	activity rosterActivity
	freed    func()
}

func (q quietRuntimes) WhileQuiet(ctx context.Context, kind domain.RuntimeKind, do func()) (bool, error) {
	snapshot, err := q.personas.Snapshot(ctx)
	if err != nil {
		return false, err
	}
	var ids []domain.PersonaID
	for _, p := range snapshot.Personas {
		if p.Runtime() != kind {
			continue
		}
		if working, err := q.activity.Working(ctx, p.ID()); working || err != nil {
			return false, err
		}
		ids = append(ids, p.ID())
	}
	defer q.freed()
	return q.activity.WhileIdle(ctx, ids, func() error { do(); return nil })
}
