package enginehttp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	MaxSnapshotBytes = 4 << 20
	MaxLineBytes     = 1 << 20
	RequestTimeout   = 15 * time.Second
)

var (
	ErrResync          = errors.New("enginehttp: the engine asked for a fresh start")
	ErrUnauthenticated = errors.New("enginehttp: the engine no longer knows this session")
)

type StatusError struct {
	Path   string
	Code   int
	Status string
}

func (e *StatusError) Error() string {
	return "enginehttp: " + e.Path + " answered " + e.Status
}

type Client struct {
	Base    string
	Origin  string
	HTTP    *http.Client
	Timeout time.Duration
}

func Dial(ctx context.Context, address string) (*Client, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "http" || parsed.Hostname() != "127.0.0.1" {
		return nil, errors.New("enginehttp: the engine address is not one on this computer")
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != parsed.Port() {
		return nil, errors.New("enginehttp: the engine address has no plain port")
	}
	fragment, err := url.ParseQuery(parsed.Fragment)
	if err != nil || fragment.Get("t") == "" {
		return nil, errors.New("enginehttp: the address carries no launch token")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("enginehttp: cookie jar: %w", err)
	}
	c := &Client{
		Base:    "http://127.0.0.1:" + parsed.Port(),
		Origin:  "127.0.0.1:" + parsed.Port(),
		HTTP:    &http.Client{Jar: jar},
		Timeout: RequestTimeout,
	}
	body, err := json.Marshal(struct {
		Token string `json:"token"`
	}{fragment.Get("t")})
	if err != nil {
		return nil, fmt.Errorf("enginehttp: encode the token: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/auth/session", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("enginehttp: build the session request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, errors.New("enginehttp: could not open a session with the engine")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return nil, fmt.Errorf("enginehttp: the engine refused a session: %s", response.Status)
	}
	return c, nil
}

func (c *Client) Get(ctx context.Context, path string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return fmt.Errorf("enginehttp: build the request for %s: %w", path, err)
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("enginehttp: read %s: %w", path, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		return ErrUnauthenticated
	}
	if response.StatusCode != http.StatusOK {
		return &StatusError{Path: path, Code: response.StatusCode, Status: response.Status}
	}
	return json.UnmarshalRead(io.LimitReader(response.Body, MaxSnapshotBytes), into)
}

func (c *Client) Command(ctx context.Context, key, kind string, payload any) error {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	body, err := json.Marshal(struct {
		Type    string `json:"type"`
		Payload any    `json:"payload"`
	}{kind, payload})
	if err != nil {
		return fmt.Errorf("enginehttp: encode %s: %w", kind, err)
	}
	const path = "/api/v1/commands"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("enginehttp: build the request for %s: %w", kind, err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", c.Base)
	request.Header.Set("X-SCV-Client", "1")
	request.Header.Set("Idempotency-Key", key)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("enginehttp: send %s: %w", kind, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		return ErrUnauthenticated
	}
	if response.StatusCode != http.StatusOK {
		return &StatusError{Path: path, Code: response.StatusCode, Status: response.Status}
	}
	return nil
}

func (c *Client) Prefs(ctx context.Context) (domain.NotifyPrefs, error) {
	var wire struct {
		Disabled []string `json:"disabled"`
		Quiet    string   `json:"quiet"`
	}
	if err := c.Get(ctx, "/api/v1/snapshot/notify", &wire); err != nil {
		return domain.NotifyPrefs{}, err
	}
	known := make([]string, 0, len(wire.Disabled))
	for _, kind := range wire.Disabled {
		if _, err := domain.ParseNeedKind(kind); err == nil {
			known = append(known, kind)
		}
	}
	prefs, err := domain.NewNotifyPrefs(known, wire.Quiet)
	if err != nil {
		prefs, _ = domain.NewNotifyPrefs(known, "")
	}
	return prefs, nil
}

func (c *Client) Stream(ctx context.Context, after int64, line func(string)) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/api/v1/events?after="+strconv.FormatInt(after, 10), nil)
	if err != nil {
		return fmt.Errorf("enginehttp: build the stream request: %w", err)
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("enginehttp: open the event stream: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		return ErrUnauthenticated
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("enginehttp: the event stream answered %s", response.Status)
	}
	lines := bufio.NewScanner(response.Body)
	lines.Buffer(make([]byte, 0, 64<<10), MaxLineBytes)
	for lines.Scan() {
		text := lines.Text()
		if text == "event: resync" {
			return ErrResync
		}
		line(text)
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("enginehttp: read the event stream: %w", err)
	}
	if ctx.Err() == nil {
		return io.ErrUnexpectedEOF
	}
	return ctx.Err()
}
