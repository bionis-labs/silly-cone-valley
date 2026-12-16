package shellnotify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/enginehttp"
)

const (
	defaultTick       = time.Second
	defaultRefreshGap = 2 * time.Second
	defaultStale      = 30 * time.Second
	defaultFirstRetry = time.Second
	defaultLastRetry  = 30 * time.Second
	steadyAfter       = 30 * time.Second
	decideTimeout     = 20 * time.Second
)

type Shell interface {
	Focused() bool
	Post(notice domain.Notice) error
	OnDecision(decide func(card string, action domain.NoticeAction))
}

type Watcher struct {
	Find       func(ctx context.Context) (string, error)
	Shell      Shell
	Log        *slog.Logger
	Now        func() time.Time
	Tick       time.Duration
	RefreshGap time.Duration
	Stale      time.Duration
	FirstRetry time.Duration
	LastRetry  time.Duration
	Steady     time.Duration

	mu      sync.Mutex
	address string
	c       *client
	running context.Context
}

func (w *Watcher) Run(ctx context.Context) {
	w.mu.Lock()
	w.running = ctx
	w.mu.Unlock()
	w.Shell.OnDecision(w.decide)
	model := domain.NewNotifier()
	firstRetry, lastRetry, steady := orDefault(w.FirstRetry, defaultFirstRetry), orDefault(w.LastRetry, defaultLastRetry), orDefault(w.Steady, steadyAfter)
	retry := firstRetry
	differentBuild := false
	for ctx.Err() == nil {
		began := time.Now()
		err := w.session(ctx, model)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, enginehttp.ErrResync) {
			w.logger().InfoContext(ctx, "shellnotify: the engine asked the watcher to start from fresh snapshots")
			select {
			case <-ctx.Done():
				return
			case <-time.After(firstRetry):
			}
			continue
		}
		if time.Since(began) >= steady {
			retry = firstRetry
		}
		if refused, ok := errors.AsType[*enginehttp.StatusError](err); ok && refused.Code == http.StatusNotFound {
			if !differentBuild {
				w.logger().WarnContext(ctx, "shellnotify: the engine does not know "+refused.Path+", so this shell and that engine come from different builds and no notification can be posted until they match")
			}
			differentBuild, retry = true, lastRetry
			select {
			case <-ctx.Done():
				return
			case <-time.After(retry):
			}
			continue
		}
		differentBuild = false
		w.logger().WarnContext(ctx, "shellnotify: the notification watcher lost the engine, it will try again", "error", err, "in", retry)
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
		retry = min(retry*2, lastRetry)
	}
}

func (w *Watcher) logger() *slog.Logger {
	if w.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return w.Log
}

func orDefault(value, fallback time.Duration) time.Duration {
	if value > 0 {
		return value
	}
	return fallback
}

func (w *Watcher) connect(ctx context.Context) (*client, error) {
	address, err := w.Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("find the engine: %w", err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.c != nil && address == w.address {
		return w.c, nil
	}
	c, err := dial(ctx, address)
	if err != nil {
		return nil, err
	}
	w.address, w.c = address, c
	return c, nil
}

func (w *Watcher) forget(err error) {
	if errors.Is(err, enginehttp.ErrUnauthenticated) {
		w.mu.Lock()
		w.c = nil
		w.mu.Unlock()
	}
}

func (w *Watcher) decide(card string, action domain.NoticeAction) {
	id, err := domain.ParseApprovalID(card)
	if err != nil {
		w.logger().Warn("shellnotify: a notification button named a request this shell cannot read", "error", err)
		return
	}
	w.mu.Lock()
	parent := w.running
	w.mu.Unlock()
	if parent == nil {
		return
	}
	ctx, cancel := context.WithTimeout(parent, decideTimeout)
	defer cancel()
	for attempt := range 2 {
		var c *client
		if c, err = w.connect(ctx); err == nil {
			err = c.decide(ctx, id, action)
		}
		w.forget(err)
		if !errors.Is(err, enginehttp.ErrUnauthenticated) || attempt == 1 {
			break
		}
	}
	if err != nil {
		w.logger().Warn("shellnotify: the engine did not take the answer from a notification", "action", string(action), "error", err)
	}
}

func (w *Watcher) session(ctx context.Context, model *domain.Notifier) (err error) {
	defer func() { w.forget(err) }()
	c, err := w.connect(ctx)
	if err != nil {
		return err
	}
	needs, after, err := c.needs(ctx)
	if err != nil {
		return err
	}
	prefs, err := c.Prefs(ctx)
	if err != nil {
		return err
	}
	streamed, stop := context.WithCancel(ctx)
	defer stop()
	changed := make(chan struct{}, 1)
	ended := make(chan error, 1)
	go func() {
		ended <- c.stream(streamed, after, func() {
			select {
			case changed <- struct{}{}:
			default:
			}
		})
	}()
	tick, refreshGap, stale := orDefault(w.Tick, defaultTick), orDefault(w.RefreshGap, defaultRefreshGap), orDefault(w.Stale, defaultStale)
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	refreshed := w.Now()
	dirty := false
	for {
		w.step(model, needs, prefs)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-ended:
			return err
		case <-changed:
			dirty = true
		case <-ticker.C:
			if prefs, err = c.Prefs(ctx); err != nil {
				return err
			}
		}
		if now := w.Now(); (dirty && now.Sub(refreshed) >= refreshGap) || now.Sub(refreshed) >= stale {
			if needs, _, err = c.needs(ctx); err != nil {
				return err
			}
			refreshed, dirty = now, false
		}
	}
}

func (w *Watcher) step(model *domain.Notifier, needs []domain.Need, prefs domain.NotifyPrefs) {
	notice, post := model.Step(w.Now(), needs, prefs, w.Shell.Focused())
	if !post {
		return
	}
	if err := w.Shell.Post(notice); err != nil {
		w.logger().Warn("shellnotify: a notification was not posted", "error", err)
	}
}
