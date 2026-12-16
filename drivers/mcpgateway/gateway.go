package mcpgateway

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxBody         = 1 << 20
	defaultProtocol = "2025-06-18"
	serverName      = "scv"
)

var supportedProtocols = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

type Tool struct {
	Name        string
	Description string
	InputSchema jsontext.Value
	Call        func(ctx context.Context, args jsontext.Value) (Result, error)
}

type Result struct {
	Text    string
	IsError bool
}

type Gateway struct {
	mu     sync.RWMutex
	tokens map[string]map[string]Tool
	log    *slog.Logger
}

func New() *Gateway {
	return &Gateway{tokens: map[string]map[string]Tool{}, log: slog.New(slog.DiscardHandler)}
}

func (g *Gateway) WithLogger(log *slog.Logger) *Gateway {
	g.log = log
	return g
}

func (g *Gateway) Issue(tools []Tool) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("mcpgateway: generate a run token: %w", err)
	}
	token := hex.EncodeToString(raw)
	g.Replace(token, tools)
	return token, nil
}

func (g *Gateway) Replace(token string, tools []Tool) {
	set := make(map[string]Tool, len(tools))
	for _, t := range tools {
		set[t.Name] = t
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokens[token] = set
}

func (g *Gateway) Revoke(token string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.tokens, token)
}

func (g *Gateway) toolsFor(presented string) (map[string]Tool, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	for token, set := range g.tokens {
		if subtle.ConstantTimeCompare([]byte(token), []byte(presented)) == 1 {
			return set, true
		}
	}
	return nil, false
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", g.serveMCP)
	return mux
}

func Config(port int) string {
	cfg := map[string]any{"mcpServers": map[string]any{"scv": map[string]any{
		"type": "http", "url": fmt.Sprintf("http://127.0.0.1:%d/mcp", port), "headers": map[string]string{"Authorization": "Bearer ${" + TokenEnv + "}"}, "alwaysLoad": true,
	}}}
	data, _ := json.Marshal(cfg, json.Deterministic(true))
	return string(data)
}

const TokenEnv = "SCV_MCP_TOKEN"

func Serve(ctx context.Context, ln net.Listener, g *Gateway) error {
	if addr, ok := ln.Addr().(*net.TCPAddr); !ok || !addr.IP.IsLoopback() {
		return fmt.Errorf("mcpgateway: refusing to serve on %s: only loopback is allowed", ln.Addr())
	}
	srv := &http.Server{Handler: g.Handler(), ReadHeaderTimeout: 5 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	errc := make(chan error, 1)
	var serving sync.WaitGroup
	defer serving.Wait()
	serving.Go(func() { errc <- srv.Serve(ln) })
	select {
	case err := <-errc:
		return fmt.Errorf("mcpgateway: serve: %w", err)
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("mcpgateway: shutdown: %w", err)
	}
	return nil
}

func bearer(r *http.Request) string {
	value := r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(value, "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimSpace(token)
}
