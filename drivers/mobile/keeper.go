package mobile

import (
	"context"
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
	startPage string

	mu      sync.Mutex
	active  domain.HostID
	name    string
	page    string
	wanted  bool
	busy    bool
	running sync.WaitGroup
}

func NewKeeper(lifetime context.Context, connector reconnector, nav Navigator, startPage string) *Keeper {
	return &Keeper{connector: connector, nav: nav, lifetime: lifetime, startPage: startPage}
}

func (k *Keeper) Opened(id domain.HostID, name, page string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.active, k.name, k.page, k.wanted = id, name, page, false
}

func (k *Keeper) Closed() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.active, k.name, k.page, k.wanted = "", "", "", false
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

func (k *Keeper) settle() {
	if !k.wanted || k.busy {
		return
	}
	k.busy = true
	id, name := k.active, k.name
	k.running.Add(1)
	go k.reconnect(id, name)
}

func (k *Keeper) reconnect(id domain.HostID, name string) {
	defer k.running.Done()
	_ = k.nav.Reconnecting(name)
	ctx, cancel := context.WithTimeout(k.lifetime, connectLimit)
	defer cancel()
	page, err := k.connector.Connect(ctx, id)

	k.mu.Lock()
	k.busy = false
	if k.active != id {
		k.mu.Unlock()
		_ = k.nav.Reconnected()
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
		_ = k.nav.Navigate(k.startPage, true)
	case reopen:
		_ = k.nav.Navigate(page, false)
	default:
		_ = k.nav.Reconnected()
	}
}
