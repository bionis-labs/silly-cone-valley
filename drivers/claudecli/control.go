package claudecli

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type control struct {
	p       *process
	nextID  atomic.Int64
	pending sync.Map
}

func (c *control) request(ctx context.Context, body map[string]any, timeout time.Duration) (reply, error) {
	id := fmt.Sprintf("req_%d", c.nextID.Add(1))
	ch := make(chan reply, 1)
	c.pending.Store(id, ch)
	defer c.pending.Delete(id)
	if err := c.p.writeLine(map[string]any{"type": "control_request", "request_id": id, "request": body}); err != nil {
		return reply{}, err
	}
	select {
	case r := <-ch:
		if r.Subtype == "error" {
			return r, errors.New(r.Error)
		}
		return r, nil
	case <-time.After(timeout):
		return reply{}, fmt.Errorf("control %v: no answer in %s", body["subtype"], timeout)
	case <-c.p.done:
		return reply{}, fmt.Errorf("control %v: process exited: %s", body["subtype"], c.p.stderr.String())
	case <-ctx.Done():
		return reply{}, context.Cause(ctx)
	}
}

func (c *control) resolve(l line) {
	var r reply
	if json.Unmarshal(l.Response, &r) != nil {
		return
	}
	if ch, ok := c.pending.Load(r.RequestID); ok {
		select {
		case ch.(chan reply) <- r:
		default:
		}
	}
}

func (c *control) answer(requestID string, result any, failure error) error {
	body := map[string]any{"subtype": "success", "request_id": requestID, "response": result}
	if failure != nil {
		body = map[string]any{"subtype": "error", "request_id": requestID, "error": failure.Error()}
	}
	return c.p.writeLine(map[string]any{"type": "control_response", "response": body})
}
