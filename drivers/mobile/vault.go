package mobile

import "context"

type Vault interface {
	PublicKeyLine(ctx context.Context) (string, error)
	Sign(ctx context.Context, data []byte, reason string) (der []byte, err error)
	Invalidated(ctx context.Context) bool
	Reset(ctx context.Context) error
}

type Navigator interface {
	Navigate(url string, bridges bool) error
}
