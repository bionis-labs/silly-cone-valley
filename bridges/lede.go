package bridges

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

const (
	ledeStopGrace   = 10 * time.Second
	ledeHistoryRead = 1000
)

type hostRoster interface {
	Snapshot(ctx context.Context) (roster.Snapshot, error)
}

type hostLede struct {
	runs       *run.Service
	roster     hostRoster
	workspaces run.Workspaces
	env        run.Environment
	settings   func() domain.LiveSettings
	log        *slog.Logger
	mu         sync.Mutex
	closing    bool
	waiting    map[domain.RunID]chan struct{}
	live       map[domain.RunID]struct{}
}

func newHostLede(runs *run.Service, personas hostRoster, workspaces run.Workspaces, env run.Environment, settings func() domain.LiveSettings, log *slog.Logger) *hostLede {
	return &hostLede{
		runs: runs, roster: personas, workspaces: workspaces, env: env, settings: settings, log: log,
		waiting: map[domain.RunID]chan struct{}{}, live: map[domain.RunID]struct{}{},
	}
}

func (l *hostLede) Ask(ctx context.Context, req standup.LedeRequest) (standup.LedeAnswer, error) {
	host, err := l.host(ctx)
	if err != nil {
		return standup.LedeAnswer{}, err
	}
	if err := l.runs.CanStart(host.ID()); err != nil {
		return standup.LedeAnswer{}, notNow(err)
	}
	id, err := domain.ParseRunID(l.env.NewID())
	if err != nil {
		return standup.LedeAnswer{}, err
	}
	dir, err := l.workspaces.Create(ctx, standup.LedeScratch+id.String())
	if err != nil {
		return standup.LedeAnswer{}, err
	}
	settled := l.watch(id)
	defer l.forget(id)
	_, err = l.runs.StartIn(ctx, run.StartInRequest{
		RunID: id.String(), PersonaID: host.ID().String(), Workspace: dir, Detached: true,
		Prompt: standup.BuildLedePrompt(req, l.env.NewID()),
		Task:   run.TaskRun{Model: l.settings().Models.Fast.Model, ModelPinned: true, Tools: []string{}},
	})
	if err != nil {
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			l.log.Warn("standup: the folder of a lede run that did not start could not be removed", "folder", dir, "error", rmErr)
		}
		return standup.LedeAnswer{}, notNow(err)
	}
	defer l.stop(id)
	if !l.hold(id) {
		return standup.LedeAnswer{}, fmt.Errorf("%w: the engine is shutting down", standup.ErrNoLede)
	}
	defer l.release(id)
	select {
	case <-settled:
	case <-ctx.Done():
		return standup.LedeAnswer{}, context.Cause(ctx)
	}
	text, err := l.answerOf(ctx, id)
	return standup.LedeAnswer{By: host.ID().String(), Name: host.Name().String(), Text: text}, err
}

func notNow(err error) error {
	if errors.Is(err, run.ErrLanePaused) || errors.Is(err, run.ErrRunBusy) || errors.Is(err, run.ErrPersonaBusy) || errors.Is(err, run.ErrShuttingDown) {
		return fmt.Errorf("%w: %v", standup.ErrNoLede, err)
	}
	return err
}

func (l *hostLede) host(ctx context.Context) (domain.Persona, error) {
	snap, err := l.roster.Snapshot(ctx)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("read the roster: %w", err)
	}
	for _, p := range snap.Personas {
		if p.Role() == domain.RoleHost {
			return p, nil
		}
	}
	return domain.Persona{}, fmt.Errorf("%w: no persona has the role host", standup.ErrNoLede)
}

func (l *hostLede) answerOf(ctx context.Context, id domain.RunID) (string, error) {
	detail, err := l.runs.Detail(ctx, id.String(), 0, ledeHistoryRead)
	if err != nil {
		return "", err
	}
	var blocks []string
	for _, e := range detail.Events {
		if said, ok := e.Event.(domain.RunMessage); ok && said.Role == domain.RoleAssistant {
			if text := strings.TrimSpace(said.Text); text != "" {
				blocks = append(blocks, text)
			}
		}
	}
	if len(blocks) == 0 {
		return "", errors.New("the host's run ended without an answer")
	}
	return strings.Join(blocks, "\n"), nil
}

func (l *hostLede) stop(id domain.RunID) {
	ctx, cancel := context.WithTimeout(context.Background(), ledeStopGrace)
	defer cancel()
	err := l.runs.Stop(ctx, id.String())
	if err != nil && !errors.Is(err, domain.ErrConflict) && !errors.Is(err, domain.ErrNotFound) {
		l.log.Warn("standup: the host's lede run could not be stopped", "run", id.String(), "error", err)
	}
}

func (l *hostLede) hold(id domain.RunID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return false
	}
	l.live[id] = struct{}{}
	return true
}

func (l *hostLede) release(id domain.RunID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.live, id)
}

func (l *hostLede) shutDown() {
	l.mu.Lock()
	l.closing = true
	ids := make([]domain.RunID, 0, len(l.live))
	for id := range l.live {
		ids = append(ids, id)
	}
	l.mu.Unlock()
	for _, id := range ids {
		l.stop(id)
	}
}

func (l *hostLede) endLeftovers(ctx context.Context) error {
	return endLeftoverRuns(ctx, l.runs, standup.LedeScratch)
}

func endLeftoverRuns(ctx context.Context, runs *run.Service, prefix string) error {
	desk, err := runs.Snapshot(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range desk.Runs {
		if r.State == string(domain.RunStateEnded) || !strings.HasPrefix(filepath.Base(r.Workspace), prefix) {
			continue
		}
		if err := runs.Stop(ctx, r.ID); err != nil && !errors.Is(err, domain.ErrConflict) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (l *hostLede) watch(id domain.RunID) <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	settled := make(chan struct{})
	l.waiting[id] = settled
	return settled
}

func (l *hostLede) forget(id domain.RunID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.waiting, id)
}

func (l *hostLede) settle(id domain.RunID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if settled, ok := l.waiting[id]; ok {
		close(settled)
		delete(l.waiting, id)
	}
}

func (l *hostLede) TurnCompleted(id domain.RunID) { l.settle(id) }

func (l *hostLede) RunEnded(id domain.RunID, _ domain.Outcome) { l.settle(id) }

func (l *hostLede) RunInterrupted(id domain.RunID, _ domain.InterruptReason) { l.settle(id) }
