package httpapi

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/cliupdate"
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

func TestRuntimeNow_SaysWhenTheCLILastLookedForAnUpdateAndWhyItFailed(t *testing.T) {
	status := cliupdate.Status{}
	checked := runtimecheck.New(&ctxProbe{}, never{})
	t.Cleanup(checked.Close)
	s := &Server{opts: Options{Runtimes: map[domain.RuntimeKind]RuntimeSource{domain.RuntimeClaude: {
		Check:   checked,
		Updated: func() cliupdate.Status { return status },
	}}}}

	before, _ := s.runtimeNow(domain.RuntimeClaude)
	require.Nil(t, before.UpdatedAt)
	require.Empty(t, before.UpdateFailure)

	status = cliupdate.Status{At: time.Date(2026, 12, 23, 9, 1, 0, 0, time.UTC), Failure: "No network"}
	failed, _ := s.runtimeNow(domain.RuntimeClaude)
	require.Equal(t, "2026-12-23T09:01:00Z", *failed.UpdatedAt)
	require.Equal(t, "No network", failed.UpdateFailure)
}
