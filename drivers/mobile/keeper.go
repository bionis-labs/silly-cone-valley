package mobile

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	reconnectLimit     = 15 * time.Second
	foregroundPatience = 30 * time.Second
)

var reconnectBackoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second}

type reconnector interface {
	Connect(ctx context.Context, id domain.HostID) (string, error)
}

type Keeper struct {
	connector reconnector
	nav       Navigator
	lifetime  context.Context
	startPage string
	backoff   []time.Duration
	patience  time.Duration

	mu           sync.Mutex
	foreground   bool
	patienceFrom time.Time
	generation   uint64
	active       domain.HostID
	name         string
	page         string
	wanted       bool
	busy         bool
	wake         chan struct{}
	running      sync.WaitGroup
}

func NewKeeper(lifetime context.Context, connector reconnector, nav Navigator, startPage string) *Keeper {
	return &Keeper{connector: connector, nav: nav, lifetime: lifetime, startPage: startPage, backoff: reconnectBackoff, patience: foregroundPatience, foreground: true, wake: make(chan struct{}, 1)}
}

func (k *Keeper) Opened(id domain.HostID, name, page string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.active, k.name, k.page, k.wanted = id, name, page, false
	k.restart()
}

func (k *Keeper) Closed() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.active, k.name, k.page, k.wanted = "", "", "", false
	k.restart()
}

func (k *Keeper) Dropped(id domain.HostID) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if id != k.active {
		return
	}
	k.wanted = true
	k.settle()
}

func (k *Keeper) Foreground(on bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.foreground = on
	if on {
		k.patienceFrom = time.Now()
		k.nudge()
	}
}

func (k *Keeper) restart() {
	k.generation++
	k.nudge()
}

func (k *Keeper) nudge() {
	if !k.busy {
		return
	}
	select {
	case k.wake <- struct{}{}:
	default:
	}
}

func (k *Keeper) settle() {
	if !k.wanted || k.busy {
		return
	}
	k.busy = true
	select {
	case <-k.wake:
	default:
	}
	k.patienceFrom = time.Now()
	id, name, generation := k.active, k.name, k.generation
	k.running.Add(1)
	go k.reconnect(id, name, generation)
}

func (k *Keeper) reconnect(id domain.HostID, name string, generation uint64) {
	defer k.running.Done()
	_ = k.nav.Reconnecting(name)
	for attempt := 0; ; attempt++ {
		if attempt > 0 && k.superseded(generation) {
			_ = k.nav.Reconnected()
			return
		}
		ctx, cancel := context.WithTimeout(k.lifetime, reconnectLimit)
		page, err := k.connector.Connect(ctx, id)
		cancel()

		k.mu.Lock()
		if k.generation != generation {
			k.busy = false
			k.mu.Unlock()
			_ = k.nav.Reconnected()
			return
		}
		if err == nil || k.givesUp(err) {
			k.busy, k.wanted = false, false
			reopen := err == nil && page != k.page
			if reopen {
				k.page = page
			}
			k.mu.Unlock()
			switch {
			case err != nil:
				_ = k.nav.Navigate(k.startPage, true)
			case reopen:
				_ = k.nav.Navigate(page, false)
			default:
				_ = k.nav.Reconnected()
			}
			return
		}
		wait := k.backoff[min(attempt, len(k.backoff)-1)]
		k.mu.Unlock()

		select {
		case <-time.After(wait):
		case <-k.wake:
		case <-k.lifetime.Done():
			k.mu.Lock()
			k.busy = false
			k.mu.Unlock()
			return
		}
	}
}

func (k *Keeper) superseded(generation uint64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.generation == generation {
		return false
	}
	k.busy = false
	return true
}

func (k *Keeper) givesUp(err error) bool {
	if errors.Is(err, domain.ErrHostKeyChanged) || errors.Is(err, domain.ErrKeyNotAuthorized) || errors.Is(err, domain.ErrEngineNotRunning) {
		return true
	}
	return k.foreground && time.Since(k.patienceFrom) >= k.patience
}
