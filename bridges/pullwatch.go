package bridges

import (
	"context"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/ghwatch"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullreview"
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

func newPullWatch(cfg config.Config, now func() time.Time, logger *slog.Logger, env pullwatch.Environment, host pullwatch.Host, work pullwatch.Work) *pullwatch.Service {
	return pullwatch.New(prefsfile.NewPullWatch(cfg.PullWatchPath(), cfg.PullFixesPath(), now, logger), ghwatch.New(cfg.Claude.Env, now), host, env).WithWork(work).WithLogger(logger)
}

type pullPolicy struct{ watch *pullwatch.Service }

func (p pullPolicy) settings(ctx context.Context) pullwatch.Settings {
	settings, err := p.watch.Settings(ctx)
	if err != nil {
		return pullwatch.Settings{}
	}
	return settings
}

func (p pullPolicy) ShipPullRequestWork(ctx context.Context) bool { return p.PersonasAct(ctx) }

func (p pullPolicy) DeliveryTarget(ctx context.Context) domain.DeliveryStage {
	return p.watch.DeliveryTarget(ctx)
}

func (p pullPolicy) PersonasAct(ctx context.Context) bool { return p.settings(ctx).PersonasAct }

func (p pullPolicy) HostActs(ctx context.Context) bool { return p.settings(ctx).HostActs }

type pullWorker struct {
	pullPolicy
	goals *goal.Service
	watch *pullwatch.Service
}

func (w pullWorker) SubmitOnPullRequest(ctx context.Context, address, brief string) (goal.GoalView, error) {
	var view goal.GoalView
	err := w.watch.HostFix(ctx, address, func(ctx context.Context) ([]domain.PullCheck, error) {
		return w.goals.Checks(ctx, address)
	}, func(ctx context.Context, checks []domain.PullCheck) (err error) {
		view, err = w.goals.SubmitFix(ctx, address, brief, checks)
		return err
	})
	return view, err
}

func (b *Bridges) startWatches(cfg config.Config, store Store, toolbox *mcpgateway.Toolbox, wiring pushWiring, logger *slog.Logger) {
	b.startPullWatch(cfg, store, toolbox, logger)
	b.wirePush(cfg, wiring, logger)
}

func (b *Bridges) startPullWatch(cfg config.Config, team hostTeam, toolbox *mcpgateway.Toolbox, logger *slog.Logger) {
	b.PullWatch = newPullWatch(cfg, b.Environment.Now, logger, b.Environment, hostTeller{team: team, offer: b.Thread.Offer}, b.Goal).Start()
	policy := pullPolicy{watch: b.PullWatch}
	b.Integrate.WithPushPolicy(policy)
	b.Land.WithDeliveryTargets(policy)
	b.Task.WithPullStates(b.PullWatch)
	b.Comments.WithPullStates(b.PullWatch)
	toolbox.WithPullWork(pullWorker{pullPolicy: policy, goals: b.Goal, watch: b.PullWatch})
	toolbox.WithPullReview(pullreview.New(policy, b.pullHost))
	b.startAmendments(team, toolbox, logger)
	b.closers = append(b.closers, func() error {
		b.PullWatch.Close()
		return nil
	})
}
