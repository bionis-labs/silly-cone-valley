package bridges

import (
	"context"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/ghwatch"
	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

type hostTeam interface {
	Snapshot(ctx context.Context) (roster.Snapshot, error)
}

type hostTeller struct {
	team  hostTeam
	offer func(ctx context.Context, id domain.PersonaID, text string) (domain.RunID, bool, error)
}

func (h hostTeller) Tell(ctx context.Context, text string) (bool, error) {
	team, err := h.team.Snapshot(ctx)
	if err != nil {
		return false, err
	}
	for _, p := range team.Personas {
		if p.Role() == domain.RoleHost && !p.Dismissed() {
			_, delivered, err := h.offer(ctx, p.ID(), text)
			return delivered, err
		}
	}
	return false, nil
}

func newPullWatch(cfg config.Config, now func() time.Time, logger *slog.Logger, env pullwatch.Environment, host pullwatch.Host) *pullwatch.Service {
	return pullwatch.New(prefsfile.NewPullWatch(cfg.PullWatchPath(), now, logger), ghwatch.New(cfg.Claude.Env, now), host, env).WithLogger(logger)
}

func (b *Bridges) startPullWatch(cfg config.Config, team hostTeam, logger *slog.Logger) {
	b.PullWatch = newPullWatch(cfg, b.Environment.Now, logger, b.Environment, hostTeller{team: team, offer: b.Thread.Offer}).Start()
	b.closers = append(b.closers, func() error {
		b.PullWatch.Close()
		return nil
	})
}
