package bridges

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/fcm"
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/drivers/pushfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/push"
)

type pushWiring struct {
	endpoints fcm.Endpoints
	every     time.Duration
}

func WithPushEndpoints(endpoints fcm.Endpoints) Option {
	return func(o *options) { o.push.endpoints = endpoints }
}

func WithPushInterval(every time.Duration) Option {
	return func(o *options) { o.push.every = every }
}

type keySender struct {
	store     push.Store
	endpoints fcm.Endpoints

	mu      sync.Mutex
	account domain.ServiceAccount
	sender  *fcm.Sender
}

func (k *keySender) Send(ctx context.Context, message domain.PushMessage) error {
	account, found, err := k.store.ReadServiceAccount(ctx)
	if err != nil {
		return err
	}
	if !found {
		return errors.New("push: there is no service account key")
	}
	k.mu.Lock()
	if k.sender == nil || account != k.account {
		k.account, k.sender = account, fcm.New(account, nil, k.endpoints)
	}
	sender := k.sender
	k.mu.Unlock()
	return sender.Send(ctx, message)
}

func (b *Bridges) wirePush(cfg config.Config, wiring pushWiring, logger *slog.Logger) {
	store := pushfile.New(cfg.PushDir(), b.Environment.Now, logger)
	var needs func(context.Context) ([]domain.Need, error)
	b.Push = push.New(push.Deps{
		Needs:  func(ctx context.Context) ([]domain.Need, error) { return needs(ctx) },
		Prefs:  b.NotifyPrefs,
		Paired: b.Phones,
		Store:  store,
		Files:  store,
		Sender: &keySender{store: store, endpoints: wiring.endpoints},
		Now:    b.Environment.Now,
		After:  b.Environment.After,
		Log:    logger,
		Every:  wiring.every,
	})
	options := b.HTTPOptions(nil, "", logger)
	needs, b.allNeeds = httpapi.NeedsOf(options), httpapi.UnfilteredNeedsOf(options)
}

func (b *Bridges) startPush() {
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.Push.Run(ctx)
	}()
	b.closers = append(b.closers, func() error {
		stop()
		<-done
		return nil
	})
}
