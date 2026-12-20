//go:build !android

package mobile

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type FakeMode int

const (
	FakeSigns FakeMode = iota
	FakeCancels
	FakeInvalidates
)

type FakeVault struct {
	mu     sync.Mutex
	key    *ecdsa.PrivateKey
	mode   FakeMode
	window domain.KeyWindow
}

var _ Vault = (*FakeVault)(nil)

func NewFakeVault() *FakeVault { return &FakeVault{window: domain.DefaultKeyWindow} }

func (v *FakeVault) SetMode(mode FakeMode) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.mode = mode
}

func (v *FakeVault) PublicKeyLine(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	key, err := v.current()
	if err != nil {
		return "", err
	}
	return pairingLine(&key.PublicKey)
}

func (v *FakeVault) Sign(ctx context.Context, data []byte, _ string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	switch v.mode {
	case FakeCancels:
		return nil, domain.ErrUserCancelled
	case FakeInvalidates:
		return nil, domain.ErrKeyInvalidated
	}
	key, err := v.current()
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	return ecdsa.SignASN1(rand.Reader, key, digest[:])
}

func (v *FakeVault) Invalidated(context.Context) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.mode == FakeInvalidates
}

func (v *FakeVault) Window(ctx context.Context) (domain.KeyWindow, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.window, nil
}

func (v *FakeVault) Reset(ctx context.Context, window domain.KeyWindow) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	v.key, v.mode, v.window = key, FakeSigns, window
	return nil
}

func (v *FakeVault) current() (*ecdsa.PrivateKey, error) {
	if v.key == nil {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		v.key = key
	}
	return v.key, nil
}
