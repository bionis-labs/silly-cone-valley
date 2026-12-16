package sshtunnel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unique"

	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	openCommand       = "open"
	openTimeout       = 15 * time.Second
	maxOpenOutput     = 4 << 10
	maxTokenLength    = 200
	maxPort           = 65535
	hidden            = "<hidden>"
	noEngineText      = "no engine is running"
	noEngineExitCode  = 1
	notUnderstoodText = "The engine printed something this app does not understand."
)

var addressLine = regexp.MustCompile(`^http://127\.0\.0\.1:(\d+)/#t=([A-Za-z0-9_-]+)$`)

type Secret struct{ value unique.Handle[string] }

func newSecret(value string) Secret { return Secret{value: unique.Make(value)} }

func (s Secret) Reveal() string {
	if s.value == (unique.Handle[string]{}) {
		return ""
	}
	return s.value.Value()
}

func (Secret) String() string { return hidden }

func (Secret) GoString() string { return hidden }

func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + hidden + `"`), nil }

func (Secret) MarshalText() ([]byte, error) { return []byte(hidden), nil }

func (Secret) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(hidden)) }

func (Secret) LogValue() slog.Value { return slog.StringValue(hidden) }

type linkError struct{ error }

func (e linkError) Unwrap() error { return e.error }

type EngineAddress struct {
	Port  int
	Token Secret
}

func (a EngineAddress) String() string { return fmt.Sprintf("{%d %s}", a.Port, a.Token) }

type cappedBuffer struct {
	data      bytes.Buffer
	overflown bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	total := len(p)
	room := maxOpenOutput - b.data.Len()
	if total > room {
		b.overflown = true
		p = p[:room]
	}
	b.data.Write(p)
	return total, nil
}

func (c *Client) EngineAddress(ctx context.Context) (EngineAddress, error) {
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	finished := make(chan *openResult, 1)
	go func() { finished <- c.runOpen(ctx) }()
	select {
	case result := <-finished:
		if result.err != nil {
			return EngineAddress{}, explainOpen(result.err, &result.stdout, &result.stderr)
		}
		return parseAddress(&result.stdout)
	case <-ctx.Done():
		return EngineAddress{}, linkError{fmt.Errorf("the Mac did not give the engine address in time: %w", ctx.Err())}
	}
}

type openResult struct {
	stdout, stderr cappedBuffer
	err            error
}

func (c *Client) runOpen(ctx context.Context) *openResult {
	result := &openResult{}
	session, err := c.client.NewSession()
	if err != nil {
		result.err = err
		return result
	}
	defer session.Close()
	stopOnDone := context.AfterFunc(ctx, func() { _ = session.Close() })
	defer stopOnDone()
	session.Stdout, session.Stderr = &result.stdout, &result.stderr
	result.err = session.Run(openCommand)
	return result
}

func explainOpen(runErr error, stdout, stderr *cappedBuffer) error {
	exit, ok := errors.AsType[*ssh.ExitError](runErr)
	if !ok {
		return linkError{fmt.Errorf("could not read the engine address from the Mac: %w", runErr)}
	}
	if exit.ExitStatus() == noEngineExitCode && (strings.Contains(stdout.data.String(), noEngineText) || strings.Contains(stderr.data.String(), noEngineText)) {
		return domain.ErrEngineNotRunning
	}
	return fmt.Errorf("asking the Mac for the engine address failed with exit status %d.", exit.ExitStatus())
}

func parseAddress(stdout *cappedBuffer) (EngineAddress, error) {
	notUnderstood := errors.New(notUnderstoodText)
	if stdout.overflown {
		return EngineAddress{}, notUnderstood
	}
	match := addressLine.FindStringSubmatch(strings.TrimSuffix(stdout.data.String(), "\n"))
	if match == nil || len(match[2]) > maxTokenLength {
		return EngineAddress{}, notUnderstood
	}
	port, err := strconv.Atoi(match[1])
	if err != nil || port < 1 || port > maxPort {
		return EngineAddress{}, notUnderstood
	}
	return EngineAddress{Port: port, Token: newSecret(match[2])}, nil
}
