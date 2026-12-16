package mcpgateway_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
)

func echoTool(name string, seen *[]string) mcpgateway.Tool {
	return mcpgateway.Tool{
		Name: name, Description: "says what it was given",
		InputSchema: jsontext.Value(`{"type":"object","properties":{"text":{"type":"string"}}}`),
		Call: func(_ context.Context, args jsontext.Value) (mcpgateway.Result, error) {
			*seen = append(*seen, string(args))
			return mcpgateway.Result{Text: "got " + string(args)}, nil
		},
	}
}

type rpc struct {
	t      *testing.T
	server *httptest.Server
}

func newRPC(t *testing.T, g *mcpgateway.Gateway) rpc {
	t.Helper()
	server := httptest.NewServer(g.Handler())
	t.Cleanup(server.Close)
	return rpc{t: t, server: server}
}

func (c rpc) post(token, body string) (int, map[string]any) {
	c.t.Helper()
	req, err := http.NewRequestWithContext(c.t.Context(), http.MethodPost, c.server.URL+"/mcp", strings.NewReader(body))
	require.NoError(c.t, err)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(c.t, err)
	var out map[string]any
	if len(data) > 0 && resp.Header.Get("Content-Type") == "application/json" {
		require.NoError(c.t, json.Unmarshal(data, &out), string(data))
	}
	return resp.StatusCode, out
}

func TestInitialize_EchoesAProtocolItSupportsAndFallsBackOtherwise(t *testing.T) {
	g := mcpgateway.New()
	token, err := g.Issue(nil)
	require.NoError(t, err)
	c := newRPC(t, g)

	_, known := c.post(token, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	_, unknown := c.post(token, `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)

	require.Equal(t, "2025-03-26", known["result"].(map[string]any)["protocolVersion"])
	require.Equal(t, "2025-06-18", unknown["result"].(map[string]any)["protocolVersion"])
	require.Contains(t, known["result"].(map[string]any)["capabilities"], "tools")
}

func TestTools_ListedByNameAndCalledWithTheirArguments(t *testing.T) {
	var seen []string
	g := mcpgateway.New()
	token, err := g.Issue([]mcpgateway.Tool{echoTool("work_note", &seen), echoTool("work_block", &seen)})
	require.NoError(t, err)
	c := newRPC(t, g)

	_, listed := c.post(token, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	_, called := c.post(token, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"work_note","arguments":{"text":"hi"}}}`)

	tools := listed["result"].(map[string]any)["tools"].([]any)
	require.Equal(t, "work_block", tools[0].(map[string]any)["name"])
	require.Equal(t, "work_note", tools[1].(map[string]any)["name"])
	require.Equal(t, []string{`{"text":"hi"}`}, seen)
	content := called["result"].(map[string]any)["content"].([]any)[0].(map[string]any)
	require.Equal(t, `got {"text":"hi"}`, content["text"])
	require.Equal(t, false, called["result"].(map[string]any)["isError"])
}

func TestAuth_NoTokenOrAWrongOneIsRefusedAndARevokedOneStopsWorking(t *testing.T) {
	g := mcpgateway.New()
	token, err := g.Issue(nil)
	require.NoError(t, err)
	c := newRPC(t, g)
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`

	noToken, _ := c.post("", body)
	wrong, _ := c.post("not-the-token", body)
	ok, _ := c.post(token, body)
	g.Revoke(token)
	revoked, _ := c.post(token, body)

	require.Equal(t, http.StatusUnauthorized, noToken)
	require.Equal(t, http.StatusUnauthorized, wrong)
	require.Equal(t, http.StatusOK, ok)
	require.Equal(t, http.StatusUnauthorized, revoked)
}

func TestTokens_OneRunCannotSeeOrCallAnotherRunsTools(t *testing.T) {
	var seenA, seenB []string
	g := mcpgateway.New()
	a, err := g.Issue([]mcpgateway.Tool{echoTool("secret_a", &seenA)})
	require.NoError(t, err)
	b, err := g.Issue([]mcpgateway.Tool{echoTool("secret_b", &seenB)})
	require.NoError(t, err)
	c := newRPC(t, g)

	_, listed := c.post(b, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	_, called := c.post(b, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"secret_a"}}`)

	require.Len(t, listed["result"].(map[string]any)["tools"], 1)
	require.Contains(t, called["error"].(map[string]any)["message"], "unknown tool secret_a")
	require.Empty(t, seenA)
	_, _ = c.post(a, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"secret_a"}}`)
	require.Equal(t, []string{`{}`}, seenA)
}

func TestProtocol_NotificationsAreAcceptedAndBadInputGetsAJSONRPCError(t *testing.T) {
	g := mcpgateway.New()
	token, err := g.Issue(nil)
	require.NoError(t, err)
	c := newRPC(t, g)

	status, _ := c.post(token, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	_, garbage := c.post(token, `not json`)
	_, unknown := c.post(token, `{"jsonrpc":"2.0","id":4,"method":"resources/list"}`)
	_, nameless := c.post(token, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{}}`)

	require.Equal(t, http.StatusAccepted, status)
	require.EqualValues(t, -32700, garbage["error"].(map[string]any)["code"])
	require.EqualValues(t, -32601, unknown["error"].(map[string]any)["code"])
	require.EqualValues(t, -32602, nameless["error"].(map[string]any)["code"])
}

func TestHandler_OnlyPostIsServed(t *testing.T) {
	g := mcpgateway.New()
	token, err := g.Issue(nil)
	require.NoError(t, err)
	c := newRPC(t, g)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.server.URL+"/mcp", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)

	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
}

func TestServe_RefusesAListenerThatIsNotLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	require.NoError(t, err)
	t.Cleanup(func() { ln.Close() })

	err = mcpgateway.Serve(t.Context(), ln, mcpgateway.New())

	require.ErrorContains(t, err, "only loopback")
}

func TestServe_StopsWhenItsContextEnds(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- mcpgateway.Serve(ctx, ln, mcpgateway.New()) }()

	cancel()

	require.NoError(t, <-done)
}

func TestConfig_PointsTheCliAtTheLoopbackPortKeepsTheTokenOutOfTheFileAndLoadsTheToolsUpFront(t *testing.T) {
	cfg := mcpgateway.Config(5123)

	require.Contains(t, cfg, `"url":"http://127.0.0.1:5123/mcp"`)
	require.Contains(t, cfg, `"Authorization":"Bearer ${SCV_MCP_TOKEN}"`)
	require.Contains(t, cfg, `"alwaysLoad":true`)
}
