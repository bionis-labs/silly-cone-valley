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

type FakeVault struct {
	mu     sync.Mutex
	key    *ecdsa.PrivateKey
	window domain.LockWindow
}

var _ Vault = (*FakeVault)(nil)

func NewFakeVault() *FakeVault { return &FakeVault{window: domain.DefaultLockWindow} }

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

func (v *FakeVault) Sign(ctx context.Context, data []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	key, err := v.current()
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	return ecdsa.SignASN1(rand.Reader, key, digest[:])
}

func (v *FakeVault) LockWindow(ctx context.Context) (domain.LockWindow, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.window, nil
}

func (v *FakeVault) SetLockWindow(ctx context.Context, window domain.LockWindow) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.window = window
	return nil
}

func (v *FakeVault) Reset(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	v.key = key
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
