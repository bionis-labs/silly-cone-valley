package audit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/deadline"
)

const scanLimit = 2 * time.Minute

var (
	ErrBusy       = errors.New("audit: a check of the log is already running")
	ErrUnreadable = errors.New("audit: the log could not be read")
	ErrTooSlow    = errors.New("audit: the check stopped before the end of the log")
)

type Reason string

const (
	HashMismatch Reason = "hash_mismatch"
	LinkBroken   Reason = "link_broken"
	SequenceGap  Reason = "sequence_gap"
)

type Break struct {
	Seq    uint64
	Reason Reason
}

type Scan struct {
	Events uint64
	Break  *Break
}

type Chain interface {
	ScanChain(ctx context.Context) (Scan, error)
}

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type Result struct {
	OK          bool
	Events      uint64
	FirstBadSeq uint64
	Reason      Reason
	CheckedAt   time.Time
}

type Service struct {
	chain   Chain
	env     Environment
	running sync.Mutex
}

func New(chain Chain, env Environment) *Service {
	return &Service{chain: chain, env: env}
}

func (s *Service) Verify(ctx context.Context) (Result, error) {
	if !s.running.TryLock() {
		return Result{}, ErrBusy
	}
	defer s.running.Unlock()
	scanCtx, stop := deadline.Within(ctx, s.env.After, scanLimit, ErrTooSlow)
	defer stop()
	scan, err := s.chain.ScanChain(scanCtx)
	if err != nil {
		if errors.Is(context.Cause(scanCtx), ErrTooSlow) {
			return Result{}, ErrTooSlow
		}
		return Result{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	result := Result{OK: scan.Break == nil, Events: scan.Events, CheckedAt: s.env.Now().UTC()}
	if scan.Break != nil {
		result.FirstBadSeq = scan.Break.Seq
		result.Reason = scan.Break.Reason
	}
	return result, nil
}
