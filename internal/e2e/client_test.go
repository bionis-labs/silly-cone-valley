package e2e_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type client struct {
	t         *testing.T
	base      string
	http      *http.Client
	keyPrefix string
	keys      int
	patience  time.Duration
}

func newClient(t *testing.T, base, keyPrefix, token string, patience time.Duration) *client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	c := &client{t: t, base: base, http: &http.Client{Jar: jar, Timeout: 2 * time.Minute}, keyPrefix: keyPrefix, patience: patience}
	status, _ := c.do(http.MethodPost, "/auth/session", `{"token":"`+token+`"}`, false)
	require.Equal(t, http.StatusNoContent, status)
	return c
}

func (c *client) do(method, path, body string, command bool) (int, []byte) {
	c.t.Helper()
	key := ""
	if command {
		c.keys++
		key = fmt.Sprintf("%s-%d", c.keyPrefix, c.keys)
	}
	return c.doKeyed(method, path, body, key)
}

func (c *client) doKeyed(method, path, body, key string) (int, []byte) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(c.t.Context(), c.patience)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, strings.NewReader(body))
	require.NoError(c.t, err)
	if key != "" {
		req.Header.Set("Origin", c.base)
		req.Header.Set("X-SCV-Client", "1")
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	require.NoError(c.t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(c.t, err)
	return resp.StatusCode, data
}

func (c *client) raw(kind, payload string) (int, []byte) {
	c.t.Helper()
	return c.do(http.MethodPost, "/api/v1/commands", fmt.Sprintf(`{"type":%q,"payload":%s}`, kind, payload), true)
}

type confirmation struct {
	ID         string `json:"id"`
	Command    string `json:"command"`
	Text       string `json:"text"`
	PersonaID  string `json:"persona_id"`
	ApprovalID string `json:"approval_id"`
	State      string `json:"state"`
	Outcome    string `json:"outcome"`
	Reason     string `json:"reason"`
}

type waiting struct {
	Code         string       `json:"code"`
	Confirmation confirmation `json:"confirmation"`
}

func (c *client) command(kind, payload string) (int, []byte) {
	c.t.Helper()
	status, body := c.raw(kind, payload)
	if status != http.StatusAccepted {
		return status, body
	}
	var parked waiting
	require.NoError(c.t, json.Unmarshal(body, &parked))
	require.Equal(c.t, "confirmation_required", parked.Code, "%s: %s", kind, body)
	return c.raw("confirmation.decide", fmt.Sprintf(`{"confirmation_id":%q,"decision":"allow"}`, parked.Confirmation.ID))
}

func (c *client) ok(kind, payload string) []byte {
	c.t.Helper()
	status, body := c.command(kind, payload)
	require.Equal(c.t, http.StatusOK, status, "%s: %s", kind, body)
	return body
}

func (c *client) refused(kind, payload string, status int, code string) {
	c.t.Helper()
	got, body := c.command(kind, payload)
	require.Equal(c.t, status, got, "%s: %s", kind, body)
	var failure struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(c.t, json.Unmarshal(body, &failure))
	require.Equal(c.t, code, failure.Error.Code, "%s: %s", kind, body)
}

func (c *client) get(path string, into any) {
	c.t.Helper()
	status, body := c.do(http.MethodGet, path, "", false)
	require.Equal(c.t, http.StatusOK, status, "%s: %s", path, body)
	require.NoError(c.t, json.Unmarshal(body, into))
}

func (c *client) peek(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err.Error()
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return string(data)
}
