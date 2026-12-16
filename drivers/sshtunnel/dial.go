package sshtunnel

import (
	"context"
	"encoding/asn1"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultConnectTimeout = 10 * time.Second
	defaultAuthTimeout    = 90 * time.Second
	defaultKeepAlive      = 15 * time.Second
	defaultKeepAliveWait  = 15 * time.Second
	keepAliveMisses       = 3
	keepAliveRequest      = "keepalive@openssh.com"
)

var (
	errConnectTimeout = errors.New("connect timeout")
	errAuthTimeout    = errors.New("auth timeout")
)

type Signer interface {
	Public() ssh.PublicKey
	Sign(ctx context.Context, data []byte) (*ssh.Signature, error)
}

type options struct {
	connectTimeout time.Duration
	authTimeout    time.Duration
	keepAlive      time.Duration
	keepAliveWait  time.Duration
}

type Option func(*options)

func WithConnectTimeout(d time.Duration) Option { return func(o *options) { o.connectTimeout = d } }

func WithAuthTimeout(d time.Duration) Option { return func(o *options) { o.authTimeout = d } }

func WithKeepAlive(interval, wait time.Duration) Option {
	return func(o *options) {
		o.keepAlive = max(interval, 0)
		o.keepAliveWait = wait
		if wait <= 0 {
			o.keepAliveWait = defaultKeepAliveWait
		}
	}
}

type Client struct{ client *ssh.Client }

func (c *Client) Close() error { return c.client.Close() }

func ECDSASignatureFromDER(pub ssh.PublicKey, der []byte) (*ssh.Signature, error) {
	var rs struct{ R, S *big.Int }
	rest, err := asn1.Unmarshal(der, &rs)
	if err != nil || len(rest) != 0 {
		return nil, errors.New("sshtunnel: the signature is not a DER ECDSA signature")
	}
	return &ssh.Signature{Format: pub.Type(), Blob: ssh.Marshal(rs)}, nil
}

type contextSigner struct {
	ctx      context.Context
	signer   Signer
	started  func()
	signFail error
}

func (s *contextSigner) PublicKey() ssh.PublicKey { return s.signer.Public() }

func (s *contextSigner) Sign(_ io.Reader, data []byte) (*ssh.Signature, error) {
	s.started()
	signature, err := s.signer.Sign(s.ctx, data)
	if err != nil {
		s.signFail = err
	}
	return signature, err
}

func Dial(ctx context.Context, addr, user string, signer Signer, known KnownHosts, opts ...Option) (*Client, error) {
	o := options{connectTimeout: defaultConnectTimeout, authTimeout: defaultAuthTimeout, keepAlive: defaultKeepAlive, keepAliveWait: defaultKeepAliveWait}
	for _, opt := range opts {
		opt(&o)
	}
	pub := signer.Public()
	if pub.Type() != ssh.KeyAlgoECDSA256 {
		return nil, &domain.ValidationError{Field: "signer", Reason: "the key must be an ECDSA P-256 key"}
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	authTimer := time.AfterFunc(o.authTimeout, func() { cancel(errAuthTimeout) })
	defer authTimer.Stop()
	connectTimer := time.AfterFunc(o.connectTimeout, func() { cancel(errConnectTimeout) })
	defer connectTimer.Stop()

	hostPin := newPin(known, addr)
	adapter := &contextSigner{ctx: ctx, signer: signer, started: func() { connectTimer.Stop() }}
	config := &ssh.ClientConfig{
		User:              user,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(adapter)},
		HostKeyCallback:   hostPin.callback,
		HostKeyAlgorithms: hostPin.algorithms(),
	}

	client, err := handshake(ctx, addr, config)
	if err != nil {
		return nil, explain(ctx, addr, user, o, err, hostPin, adapter.signFail)
	}
	if o.keepAlive > 0 {
		go keepAlive(client, o.keepAlive, o.keepAliveWait)
	}
	return &Client{client: client}, nil
}

func keepAlive(client *ssh.Client, interval, wait time.Duration) {
	gone := make(chan struct{})
	go func() {
		_ = client.Wait()
		close(gone)
	}()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var pending chan error
	misses := 0
	for {
		select {
		case <-gone:
			return
		case <-ticker.C:
		}
		if pending == nil {
			pending = make(chan error, 1)
			go func(answered chan<- error) {
				_, _, err := client.SendRequest(keepAliveRequest, true, nil)
				answered <- err
			}(pending)
		}
		timeout := time.NewTimer(wait)
		select {
		case <-gone:
			timeout.Stop()
			return
		case err := <-pending:
			timeout.Stop()
			pending, misses = nil, 0
			if err != nil {
				_ = client.Close()
				return
			}
		case <-timeout.C:
			misses++
			if misses >= keepAliveMisses {
				_ = client.Close()
				return
			}
		}
	}
}

func handshake(ctx context.Context, addr string, config *ssh.ClientConfig) (*ssh.Client, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	closeOnDone := context.AfterFunc(ctx, func() { _ = conn.Close() })
	sshConn, channels, requests, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		closeOnDone()
		return nil, err
	}
	if !closeOnDone() {
		_ = sshConn.Close()
		return nil, context.Cause(ctx)
	}
	return ssh.NewClient(sshConn, channels, requests), nil
}

func explain(ctx context.Context, addr, user string, o options, err error, hostPin *pin, signFail error) error {
	switch context.Cause(ctx) {
	case errConnectTimeout:
		return fmt.Errorf("%s did not answer within %s, so nothing connected.", addr, plainDuration(o.connectTimeout))
	case errAuthTimeout:
		return fmt.Errorf("%s did not finish signing in within %s, so nothing connected.", addr, plainDuration(o.authTimeout))
	}
	var noCommonKey *ssh.AlgorithmNegotiationError
	switch {
	case hostPin.refusal() != nil:
		return hostPin.refusal()
	case isPromptEnd(signFail):
		return signFail
	case ctx.Err() != nil:
		return fmt.Errorf("connecting to %s was stopped: %w", addr, context.Cause(ctx))
	case errors.As(err, &noCommonKey) && noCommonKey.What == "host key" && hostPin.isPinned():
		return hostPin.changed()
	case strings.Contains(err.Error(), "unable to authenticate") && strings.Contains(err.Error(), "publickey"):
		return fmt.Errorf("%s, user %s: %w", addr, user, domain.ErrKeyNotAuthorized)
	}
	return fmt.Errorf("could not connect to %s: %w", addr, err)
}

func isPromptEnd(err error) bool {
	return errors.Is(err, domain.ErrUserCancelled) || errors.Is(err, domain.ErrKeyInvalidated) || errors.Is(err, domain.ErrPromptTimedOut) || errors.Is(err, domain.ErrPromptInterrupted)
}

func plainDuration(d time.Duration) string {
	total := max(1, int(math.Round(d.Seconds())))
	minutes, seconds := total/60, total%60
	var parts []string
	if minutes > 0 {
		parts = append(parts, plural(minutes, "minute"))
	}
	if seconds > 0 {
		parts = append(parts, plural(seconds, "second"))
	}
	return strings.Join(parts, " ")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

func (c *Client) Wait() error { return c.client.Wait() }
