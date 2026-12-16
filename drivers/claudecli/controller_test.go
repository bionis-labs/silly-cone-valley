package claudecli_test

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type scriptedController struct {
	mu          sync.Mutex
	verdict     run.Verdict
	hold        time.Duration
	allow       bool
	decided     []string
	approved    []string
	decideDelay time.Duration
	ignoreCtx   bool
	panics      bool
	entered     atomic.Int32
	released    atomic.Int32
	cause       error
}

func newController() *scriptedController {
	return &scriptedController{verdict: run.VerdictAllow, allow: true}
}

func (c *scriptedController) Decide(ctx context.Context, req run.ToolRequest) (run.Decision, error) {
	if c.panics {
		panic("the policy store blew up")
	}
	if c.decideDelay > 0 && c.ignoreCtx {
		time.Sleep(c.decideDelay)
	} else if c.decideDelay > 0 {
		select {
		case <-time.After(c.decideDelay):
		case <-ctx.Done():
			return run.Decision{}, context.Cause(ctx)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.decided = append(c.decided, req.Tool)
	return run.Decision{Verdict: c.verdict, Reason: "test policy"}, nil
}

func (c *scriptedController) Approve(ctx context.Context, req run.ToolRequest) (run.Approval, error) {
	c.entered.Add(1)
	defer c.released.Add(1)
	select {
	case <-time.After(c.hold):
	case <-ctx.Done():
		c.mu.Lock()
		c.cause = context.Cause(ctx)
		c.mu.Unlock()
		return run.Approval{}, context.Cause(ctx)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.approved = append(c.approved, req.Tool)
	return run.Approval{Allow: c.allow, Message: "not allowed by the test"}, nil
}

func (c *scriptedController) releaseCause() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cause
}

func (c *scriptedController) snapshot() (decided, approved []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.decided...), append([]string(nil), c.approved...)
}
