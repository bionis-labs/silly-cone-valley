package enginerun

import (
	"cmp"
	"context"
	"time"
)

const (
	defaultFollowEvery  = 2 * time.Second
	maxFollowBackoff    = 30 * time.Second
	missesBeforeRestart = 2
)

type verdict int

const (
	stay verdict = iota
	repoint
	restart
)

type watch struct {
	current string
	misses  int
}

func (w *watch) judge(address string, reachable bool) verdict {
	if reachable {
		w.misses = 0
		if address == w.current {
			return stay
		}
		w.current = address
		return repoint
	}
	if w.misses++; w.misses < missesBeforeRestart {
		return stay
	}
	return restart
}

func (w *watch) restarted(address string) (changed bool) {
	changed = address != w.current
	w.misses, w.current = 0, address
	return changed
}

func (l Launcher) Follow(ctx context.Context, current string, show func(url string)) {
	every := cmp.Or(l.FollowEvery, defaultFollowEvery)
	wait := every
	w := &watch{current: current}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		address, reachable := l.adopt(ctx)
		switch w.judge(address, reachable) {
		case repoint:
			show(address)
			wait = every
		case restart:
			wait = l.restart(ctx, w, show, wait, every)
		default:
			wait = every
		}
	}
}

func (l Launcher) restart(ctx context.Context, w *watch, show func(url string), wait, every time.Duration) time.Duration {
	address, err := l.Ensure(ctx)
	if err != nil {
		l.Logger.WarnContext(ctx, "the engine is gone and could not be restarted", "error", err)
		return min(wait*2, maxFollowBackoff)
	}
	if w.restarted(address) {
		show(address)
	}
	return every
}
