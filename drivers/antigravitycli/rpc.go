package antigravitycli

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"sync"
	"time"
)

type message struct {
	ID     jsontext.Value `json:"id,omitzero"`
	Method string         `json:"method,omitzero"`
	Params jsontext.Value `json:"params,omitzero"`
	Result jsontext.Value `json:"result,omitzero"`
	Error  *rpcError      `json:"error,omitzero"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("antigravity: %s (%d)", e.Message, e.Code) }

type call struct {
	result jsontext.Value
	err    error
}

type rpc struct {
	p       *process
	mu      sync.Mutex
	next    int
	pending map[string]chan call
}

func newRPC(p *process) *rpc { return &rpc{p: p, pending: map[string]chan call{}} }

func (c *rpc) request(ctx context.Context, method string, params any, wait time.Duration) (jsontext.Value, error) {
	answer, err := c.send(method, params)
	if err != nil {
		return nil, err
	}
	return answer(ctx, wait)
}

func (c *rpc) send(method string, params any) (func(context.Context, time.Duration) (jsontext.Value, error), error) {
	c.mu.Lock()
	c.next++
	id := c.next
	answer := make(chan call, 1)
	key := fmt.Sprint(id)
	c.pending[key] = answer
	c.mu.Unlock()
	forget := func() {
		c.mu.Lock()
		delete(c.pending, key)
		c.mu.Unlock()
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err == nil {
		err = c.p.writeLine(body)
	}
	if err != nil {
		forget()
		return nil, err
	}
	return func(ctx context.Context, wait time.Duration) (jsontext.Value, error) {
		defer forget()
		var timeout <-chan time.Time
		if wait > 0 {
			timeout = time.After(wait)
		}
		select {
		case a := <-answer:
			return a.result, a.err
		case <-timeout:
			return nil, fmt.Errorf("antigravity: %s timed out", method)
		case <-c.p.done:
			return nil, errors.New("antigravity: the process ended")
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}, nil
}

func (c *rpc) notify(method string, params any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	if err != nil {
		return err
	}
	return c.p.writeLine(body)
}

func (c *rpc) respond(id jsontext.Value, result any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	if err != nil {
		return err
	}
	return c.p.writeLine(body)
}

func (c *rpc) refuse(id jsontext.Value, text string) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32601, "message": text}})
	if err != nil {
		return err
	}
	return c.p.writeLine(body)
}

func (c *rpc) resolve(m message) {
	c.mu.Lock()
	answer, ok := c.pending[string(m.ID)]
	c.mu.Unlock()
	if !ok {
		return
	}
	if m.Error != nil {
		answer <- call{err: m.Error}
		return
	}
	answer <- call{result: m.Result}
}
