package pairnet

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultOfferWithin = 10 * time.Second
	dialWithin         = 10 * time.Second
)

var (
	ErrBusy        = errors.New("another device is pairing with this Mac")
	ErrUnreachable = errors.New("the pairing port could not be reached")
	ErrNoResult    = errors.New("the Mac sent no result")
)

type Outcome struct {
	Offer  domain.PairOffer
	Result string
}

type clientOptions struct{ offerWithin time.Duration }

type Option func(*clientOptions)

func WithOfferTimeout(d time.Duration) Option { return func(o *clientOptions) { o.offerWithin = d } }

func Pair(ctx context.Context, addr string, key domain.PhoneKey, onCode func(code string, offer domain.PairOffer) (match bool, err error), opts ...Option) (Outcome, error) {
	o := clientOptions{offerWithin: defaultOfferWithin}
	for _, opt := range opts {
		opt(&o)
	}
	dialer := net.Dialer{Timeout: dialWithin}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer conn.Close()
	stopWatching := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopWatching()
	reader := bufio.NewReader(conn)

	phoneNonce := make([]byte, domain.PairNonceBytes)
	if _, err := rand.Read(phoneNonce); err != nil {
		return Outcome{}, err
	}
	if err := writeWithinLimit(conn, Hello{Commit: domain.PairCommit(key, phoneNonce)}); err != nil {
		return Outcome{}, ended(ctx, err)
	}
	frame, err := readWithin(conn, reader, o.offerWithin)
	if err != nil {
		return Outcome{}, ended(ctx, err)
	}
	var offer domain.PairOffer
	switch f := frame.(type) {
	case Offer:
		offer = f.PairOffer
	case Busy:
		return Outcome{}, ErrBusy
	default:
		return Outcome{}, fmt.Errorf("%w: a %s instead of an offer", ErrBadFrame, frame.frameType())
	}
	received := time.Now()
	if err := offer.Check(); err != nil {
		return Outcome{}, err
	}
	outcome := Outcome{Offer: offer}

	code := domain.PairCode(phoneNonce, offer.MacNonce, key, offer.User, offer.HostKeys)
	if err := writeWithinLimit(conn, Reveal{Key: keyLine(key), PhoneNonce: phoneNonce}); err != nil {
		return outcome, ended(ctx, err)
	}
	match, err := onCode(code, offer)
	if err != nil {
		return outcome, err
	}
	if err := writeWithinLimit(conn, Confirm{Match: match}); err != nil {
		return outcome, ended(ctx, err)
	}
	if !match {
		return outcome, nil
	}

	if err := conn.SetReadDeadline(received.Add(time.Duration(offer.Seconds) * time.Second)); err != nil {
		return outcome, err
	}
	frame, err = ReadFrame(reader, MaxFrameBytes)
	if err != nil {
		return outcome, fmt.Errorf("%w: %w", ErrNoResult, ended(ctx, err))
	}
	result, ok := frame.(Result)
	if !ok {
		return outcome, fmt.Errorf("%w: a %s instead of a result", ErrNoResult, frame.frameType())
	}
	outcome.Result = result.Status
	return outcome, nil
}

func keyLine(key domain.PhoneKey) string {
	line := key.Type() + " " + key.Blob()
	if key.Comment() != "" {
		line += " " + key.Comment()
	}
	return line
}

func ended(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
