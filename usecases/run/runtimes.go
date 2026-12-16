package run

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Runtimes map[domain.RuntimeKind]Runtime

func (r Runtimes) Start(ctx context.Context, spec SessionSpec) (Session, error) {
	kind := spec.Kind
	if kind == "" {
		kind = domain.RuntimeClaude
	}
	runtime, ok := r[kind]
	if !ok {
		return nil, fmt.Errorf("%w: no runtime is set up for %s", ErrStartFailed, kind)
	}
	return runtime.Start(ctx, spec)
}

func (r Runtimes) Sweep(ctx context.Context, dir, session string) (int, error) {
	var swept int
	var failed error
	for _, runtime := range r {
		n, err := runtime.Sweep(ctx, dir, session)
		swept += n
		failed = errors.Join(failed, err)
	}
	return swept, failed
}

func (r Runtimes) Compact(ctx context.Context, spec CompactSpec) (CompactResult, error) {
	runtime, ok := r[cmp.Or(spec.Kind, domain.RuntimeClaude)]
	if !ok {
		return CompactResult{}, fmt.Errorf("%w: no runtime is set up for %s", ErrStartFailed, spec.Kind)
	}
	return runtime.Compact(ctx, spec)
}
