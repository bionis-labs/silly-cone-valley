package mobile

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Vault interface {
	PublicKeyLine(ctx context.Context) (string, error)
	Sign(ctx context.Context, data []byte, reason string) (der []byte, err error)
	Invalidated(ctx context.Context) bool
	Window(ctx context.Context) (domain.KeyWindow, error)
	Reset(ctx context.Context, window domain.KeyWindow) error
}

type Navigator interface {
	Navigate(url string, bridges bool) error
}
