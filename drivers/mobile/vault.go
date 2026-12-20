package mobile

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Vault interface {
	PublicKeyLine(ctx context.Context) (string, error)
	Sign(ctx context.Context, data []byte) (der []byte, err error)
	LockWindow(ctx context.Context) (domain.LockWindow, error)
	SetLockWindow(ctx context.Context, window domain.LockWindow) error
	Reset(ctx context.Context) error
}

type RemoteChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Navigator interface {
	Navigate(url string, bridges bool) error
	Remotes(choices []RemoteChoice, current string) error
	Reconnecting(name string) error
	Reconnected() error
}
