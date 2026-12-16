package httpapi

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/runtimecheck"
)

type ctxProbe struct{ ctxErr error }

func (p *ctxProbe) Inspect(ctx context.Context) domain.RuntimeProbe {
	p.ctxErr = ctx.Err()
	return domain.RuntimeProbe{Binary: "/usr/bin/claude", VersionOutput: "2.1.332", SignIn: domain.SignedIn}
}

type never struct{}

func (never) After(time.Duration) <-chan time.Time { return nil }

func TestCheckClaude_AnAbortedRequestDoesNotCancelTheLookNorStoreAFalseAnswer(t *testing.T) {
	probe := &ctxProbe{}
	svc := runtimecheck.New(probe, never{})
	t.Cleanup(svc.Close)
	s := &Server{opts: Options{Runtimes: map[domain.RuntimeKind]RuntimeSource{domain.RuntimeClaude: {Check: svc}}}}
	aborted, cancel := context.WithCancel(t.Context())
	cancel()

	got, err := s.checkRuntime(aborted, runtimeCheckPayload{})

	require.NoError(t, err)
	require.NoError(t, probe.ctxErr, "the look ran on a context the abort did not cancel")
	require.Equal(t, "ok", got.(runtimeDTO).State)
	now, _ := s.runtimeNow(domain.RuntimeClaude)
	require.Equal(t, "ok", now.State)
}
