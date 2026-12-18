package mobilelink

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pairnet"
	"github.com/bionis-labs/silly-cone-valley/usecases/connect"
)

var _ connect.Pairer = netPairer{}

type netPairer struct{ port int }

func NewPairer() connect.Pairer { return netPairer{port: domain.PairPort} }

func (p netPairer) Pair(ctx context.Context, host string, key domain.PhoneKey, onCode func(window context.Context, code string, offer domain.PairOffer) (bool, error)) (connect.PairReport, error) {
	inWindow := func(code string, offer domain.PairOffer) (bool, error) {
		window, end := context.WithTimeout(ctx, time.Duration(offer.Seconds)*time.Second)
		defer end()
		return onCode(window, code, offer)
	}
	outcome, err := pairnet.Pair(ctx, net.JoinHostPort(host, strconv.Itoa(p.port)), key, inWindow)
	return connect.PairReport{Offer: outcome.Offer, Result: outcome.Result}, pairFault(err)
}

func pairFault(err error) error {
	var invalid *domain.ValidationError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pairnet.ErrBusy):
		return fmt.Errorf("%w: %w", connect.ErrPairBusy, err)
	case errors.Is(err, pairnet.ErrUnreachable):
		return fmt.Errorf("%w: %w", connect.ErrPairUnreachable, err)
	case errors.Is(err, pairnet.ErrNoResult):
		return fmt.Errorf("%w: %w", connect.ErrPairNoResult, err)
	case errors.Is(err, pairnet.ErrBadFrame), errors.As(err, &invalid):
		return fmt.Errorf("%w: %w", connect.ErrPairProtocol, err)
	}
	return err
}
