package mobile

import (
	"context"
	"errors"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type reconnector interface {
	Connect(ctx context.Context, id domain.HostID) (string, error)
}

type Keeper struct {
	connector reconnector
	nav       Navigator
	lifetime  context.Context
	dropPage  func(domain.HostID) string

	mu         sync.Mutex
	foreground bool
	active     domain.HostID
	page       string
	wanted     bool
	busy       bool
	running    sync.WaitGroup
}

func NewKeeper(lifetime context.Context, connector reconnector, nav Navigator, dropPage func(domain.HostID) string) *Keeper {
	return &Keeper{connector: connector, nav: nav, lifetime: lifetime, dropPage: dropPage, foreground: true}
}

func (k *Keeper) Opened(id domain.HostID, page string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.active, k.page, k.wanted = id, page, false
}

func (k *Keeper) Closed() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.active, k.page, k.wanted = "", "", false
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
	k.settle()
}

func (k *Keeper) settle() {
	if !k.wanted || !k.foreground || k.busy {
		return
	}
	k.busy = true
	id := k.active
	k.running.Add(1)
	go k.reconnect(id)
}

func (k *Keeper) reconnect(id domain.HostID) {
	defer k.running.Done()
	ctx, cancel := context.WithTimeout(k.lifetime, connectLimit)
	defer cancel()
	page, err := k.connector.Connect(ctx, id)

	k.mu.Lock()
	k.busy = false
	if k.active != id {
		k.mu.Unlock()
		return
	}
	if errors.Is(err, domain.ErrPromptInterrupted) && !k.foreground {
		k.mu.Unlock()
		return
	}
	k.wanted = false
	reopen := err == nil && page != k.page
	if reopen {
		k.page = page
	}
	k.mu.Unlock()

	switch {
	case err != nil:
		_ = k.nav.Navigate(k.dropPage(id), true)
	case reopen:
		_ = k.nav.Navigate(page, false)
	}
}
