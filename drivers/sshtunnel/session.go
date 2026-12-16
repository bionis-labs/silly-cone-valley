package sshtunnel

import (
	"context"
	"errors"
	"sync"
)

var ErrSessionClosed = errors.New("the connection to the Mac was closed.")

type Session struct {
	open     func(ctx context.Context) (*Client, error)
	turn     chan struct{}
	mu       sync.Mutex
	port     int
	client   *Client
	proxy    *Proxy
	onDrop   func()
	closed   bool
	cancelUp context.CancelFunc
}

func NewSession(open func(ctx context.Context) (*Client, error), listen int) *Session {
	return &Session{open: open, port: listen, turn: make(chan struct{}, 1)}
}

func (s *Session) OnDrop(callback func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onDrop = callback
}

func (s *Session) Up(ctx context.Context) (string, error) {
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
		return "", context.Cause(ctx)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return "", ErrSessionClosed
	}
	if s.proxy == nil {
		proxy, err := newProxy(s.port)
		if err != nil {
			s.mu.Unlock()
			return "", err
		}
		s.proxy, s.port = proxy, proxy.Port()
	}
	live := s.client
	s.cancelUp = cancel
	s.mu.Unlock()
	defer s.clearCancel()

	if live != nil {
		if url, err := s.refresh(ctx, live); url != "" || err != nil {
			return url, err
		}
	}

	client, engine, err := s.dial(ctx)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		if err == nil {
			_ = client.Close()
		}
		return "", ErrSessionClosed
	}
	if err != nil {
		return "", err
	}
	s.proxy.attach(client, engine)
	s.client = client
	go s.watch(client)
	return s.proxy.URL("/"), nil
}

func (s *Session) clearCancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelUp = nil
}

func (s *Session) refresh(ctx context.Context, live *Client) (string, error) {
	engine, err := live.EngineAddress(ctx)
	_, linkDown := errors.AsType[linkError](err)
	s.mu.Lock()
	current := s.client == live
	switch {
	case s.closed:
		s.mu.Unlock()
		return "", ErrSessionClosed
	case err == nil && current:
		s.proxy.attach(live, engine)
		url := s.proxy.URL("/")
		s.mu.Unlock()
		return url, nil
	case err != nil && (!linkDown || ctx.Err() != nil):
		s.mu.Unlock()
		return "", err
	case current:
		s.client = nil
		s.proxy.detach()
	}
	s.mu.Unlock()
	_ = live.Close()
	return "", nil
}

func (s *Session) dial(ctx context.Context) (*Client, EngineAddress, error) {
	client, err := s.open(ctx)
	if err != nil {
		return nil, EngineAddress{}, err
	}
	engine, err := client.EngineAddress(ctx)
	if err != nil {
		_ = client.Close()
		return nil, EngineAddress{}, err
	}
	return client, engine, nil
}

func (s *Session) watch(client *Client) {
	_ = client.Wait()
	s.mu.Lock()
	if s.client != client {
		s.mu.Unlock()
		return
	}
	s.client = nil
	s.proxy.detach()
	s.mu.Unlock()
	_ = client.Close()
	s.mu.Lock()
	callback := s.onDrop
	if s.closed {
		callback = nil
	}
	s.mu.Unlock()
	if callback != nil {
		callback()
	}
}

func (s *Session) Close() error {
	s.mu.Lock()
	s.closed = true
	if s.cancelUp != nil {
		s.cancelUp()
	}
	client, proxy := s.client, s.proxy
	s.client, s.proxy = nil, nil
	s.mu.Unlock()
	if client != nil {
		_ = client.Close()
	}
	if proxy == nil {
		return nil
	}
	return proxy.Close()
}
