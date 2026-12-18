package pairnet

import (
	"bufio"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultHelloWithin   = 5 * time.Second
	defaultRevealWithin  = 10 * time.Second
	defaultConfirmWithin = time.Duration(domain.PairWindowSeconds) * time.Second
	defaultResultWithin  = time.Duration(domain.PairWindowSeconds) * time.Second
	writeWithin          = time.Second
)

var (
	ErrLeftBeforeCompare = errors.New("a device connected and left before the numbers were compared")
	ErrCommitMismatch    = errors.New("the phone's answer did not match what it sent first")
)

type Handler interface {
	Hello(commit []byte, peer string) (domain.PairOffer, error)
	Reveal(Reveal) (code string, err error)
	Confirm(match bool)
	Result() <-chan string
}

type Deadlines struct {
	Hello   time.Duration
	Reveal  time.Duration
	Confirm time.Duration
	Result  time.Duration
}

func DefaultDeadlines() Deadlines {
	return Deadlines{Hello: defaultHelloWithin, Reveal: defaultRevealWithin, Confirm: defaultConfirmWithin, Result: defaultResultWithin}
}

func (d Deadlines) orDefaults() Deadlines {
	defaults := DefaultDeadlines()
	d.Hello = cmpOr(d.Hello, defaults.Hello)
	d.Reveal = cmpOr(d.Reveal, defaults.Reveal)
	d.Confirm = cmpOr(d.Confirm, defaults.Confirm)
	d.Result = cmpOr(d.Result, defaults.Result)
	return d
}

func cmpOr(d, fallback time.Duration) time.Duration {
	if d <= 0 {
		return fallback
	}
	return d
}

type slot struct {
	mu    sync.Mutex
	taken bool
}

func (s *slot) claim() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taken {
		return false
	}
	s.taken = true
	return true
}

func (s *slot) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taken = false
}

type server struct {
	ctx           context.Context
	handler       Handler
	deadlines     Deadlines
	closeListener func()
	slot          slot
}

func Serve(ctx context.Context, l net.Listener, h Handler, d Deadlines) error {
	ctx, cancel := context.WithCancel(ctx)
	s := &server{ctx: ctx, handler: h, deadlines: d.orDefaults(), closeListener: sync.OnceFunc(func() { _ = l.Close() })}
	stopWatching := context.AfterFunc(ctx, s.closeListener)
	var work sync.WaitGroup
	defer func() {
		cancel()
		s.closeListener()
		stopWatching()
		work.Wait()
	}()

	conns := make(chan net.Conn)
	acceptFailed := make(chan error, 1)
	work.Go(func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				acceptFailed <- err
				return
			}
			if !s.slot.claim() {
				work.Go(func() { refuseBusy(conn) })
				continue
			}
			select {
			case conns <- conn:
			case <-ctx.Done():
				_ = conn.Close()
				return
			}
		}
	})

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-acceptFailed:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("pairnet: the listener failed: %w", err)
		case conn := <-conns:
			offered, err := s.serveConn(conn)
			if !offered {
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
}

func refuseBusy(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(writeWithin))
	_ = WriteFrame(conn, Busy{})
}

func (s *server) serveConn(conn net.Conn) (offered bool, err error) {
	defer func() {
		if !offered {
			s.slot.release()
		}
		_ = conn.Close()
	}()
	stopWatching := context.AfterFunc(s.ctx, func() { _ = conn.Close() })
	defer stopWatching()
	reader := bufio.NewReader(conn)

	first, err := readWithin(conn, reader, s.deadlines.Hello)
	hello, isHello := first.(Hello)
	if err != nil || !isHello {
		return false, nil
	}
	offer, err := s.handler.Hello(hello.Commit, conn.RemoteAddr().String())
	if err != nil {
		return false, nil
	}

	s.closeListener()
	if err := writeWithinLimit(conn, Offer{PairOffer: offer}); err != nil {
		return true, leftBeforeCompare(err)
	}

	frame, err := readWithin(conn, reader, s.deadlines.Reveal)
	if err != nil {
		return true, leftBeforeCompare(err)
	}
	reveal, isReveal := frame.(Reveal)
	if !isReveal {
		return true, leftBeforeCompare(fmt.Errorf("sent a %s instead of a reveal", frame.frameType()))
	}
	if !commitHolds(hello.Commit, reveal) {
		return true, ErrCommitMismatch
	}
	if _, err := s.handler.Reveal(reveal); err != nil {
		return true, err
	}

	frame, err = readWithin(conn, reader, s.deadlines.Confirm)
	if err != nil {
		return true, leftBeforeCompare(err)
	}
	confirm, isConfirm := frame.(Confirm)
	if !isConfirm {
		return true, leftBeforeCompare(fmt.Errorf("sent a %s instead of a confirm", frame.frameType()))
	}
	s.handler.Confirm(confirm.Match)

	status, err := s.awaitResult()
	if err != nil {
		return true, err
	}
	_ = writeWithinLimit(conn, Result{Status: status})
	return true, nil
}

func (s *server) awaitResult() (string, error) {
	timer := time.NewTimer(s.deadlines.Result)
	defer timer.Stop()
	select {
	case status, open := <-s.handler.Result():
		if !open || !slices.Contains(resultStatuses, status) {
			return ResultFailed, nil
		}
		return status, nil
	case <-timer.C:
		return ResultExpired, nil
	case <-s.ctx.Done():
		return "", s.ctx.Err()
	}
}

func commitHolds(commit []byte, reveal Reveal) bool {
	key, err := domain.ParsePhoneKey(reveal.Key)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(commit, domain.PairCommit(key, reveal.PhoneNonce)) == 1
}

func leftBeforeCompare(cause error) error { return fmt.Errorf("%w: %w", ErrLeftBeforeCompare, cause) }

func readWithin(conn net.Conn, r *bufio.Reader, within time.Duration) (Frame, error) {
	if err := conn.SetReadDeadline(time.Now().Add(within)); err != nil {
		return nil, err
	}
	return ReadFrame(r, MaxFrameBytes)
}

func writeWithinLimit(conn net.Conn, f Frame) error {
	if err := conn.SetWriteDeadline(time.Now().Add(writeWithin)); err != nil {
		return err
	}
	return WriteFrame(conn, f)
}
