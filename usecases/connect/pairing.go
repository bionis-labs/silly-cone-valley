package connect

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const pairSessionLimit = 4 * time.Minute

var (
	ErrPairBusy        = errors.New("another device is pairing with the Mac")
	ErrPairUnreachable = errors.New("the pairing port could not be reached")
	ErrPairNoResult    = errors.New("the Mac sent no result")
	ErrPairProtocol    = errors.New("the Mac did not follow the pairing protocol")
)

var (
	errPairOpen       = &pairFault{sentence: "Pairing is already open. Answer it first."}
	errPairNotWaiting = &pairFault{sentence: "No pairing is waiting for your answer."}
	errPairWindowEnd  = &pairFault{sentence: "The Mac's pairing window ran out before you answered. Open Pair a phone on the Mac and try again."}
)

type PairReport struct {
	Offer  domain.PairOffer
	Result string
}

type Pairer interface {
	Pair(ctx context.Context, host string, key domain.PhoneKey, onCode func(ctx context.Context, code string, offer domain.PairOffer) (match bool, err error)) (PairReport, error)
}

type pairFault struct {
	sentence string
	cause    error
}

func (f *pairFault) Error() string { return f.sentence }

func (f *pairFault) Unwrap() error { return f.cause }

type pairDone struct {
	report   PairReport
	err      error
	pinned   bool
	replaced bool
}

type pairSession struct {
	host     domain.SavedHost
	cancel   context.CancelFunc
	ready    chan string
	answer   chan bool
	done     chan pairDone
	finished chan struct{}
	answered bool
}

var resultStatuses = map[string]domain.PairStatus{
	"added":    domain.PairAdded,
	"already":  domain.PairAlready,
	"declined": domain.PairDeclined,
	"failed":   domain.PairFailed,
	"expired":  domain.PairExpired,
}

func (s *Service) PairBegin(ctx context.Context, id domain.HostID) (string, error) {
	host, err := s.find(ctx, id)
	if err != nil {
		return "", err
	}
	line, err := s.PairingKey(ctx)
	if err != nil {
		return "", err
	}
	key, err := domain.ParsePhoneKey(line)
	if err != nil {
		return "", err
	}
	session, sessionCtx, err := s.openPair(ctx, host)
	if err != nil {
		return "", err
	}
	go s.runPair(sessionCtx, session, key)
	select {
	case code := <-session.ready:
		return code, nil
	case done := <-session.done:
		s.dropPair(session)
		return "", pairFaultOf(host, done.err)
	case <-ctx.Done():
		s.abandonPair(session)
		return "", context.Cause(ctx)
	}
}

func (s *Service) PairFinish(ctx context.Context, match bool) (domain.PairOutcome, error) {
	session, err := s.takeAnswer()
	if err != nil {
		return domain.PairOutcome{}, err
	}
	session.answer <- match
	select {
	case done := <-session.done:
		s.dropPair(session)
		return pairOutcomeOf(session.host, match, done)
	case <-ctx.Done():
		s.abandonPair(session)
		return domain.PairOutcome{}, context.Cause(ctx)
	}
}

func (s *Service) PairCancel() {
	s.pairMu.Lock()
	session := s.pair
	s.pair = nil
	s.pairMu.Unlock()
	stopPair(session)
}

func (s *Service) abandonPairOf(id domain.HostID) {
	s.pairMu.Lock()
	session := s.pair
	if session != nil && session.host.ID() == id {
		s.pair = nil
	} else {
		session = nil
	}
	s.pairMu.Unlock()
	stopPair(session)
}

func (s *Service) abandonPair(session *pairSession) {
	s.dropPair(session)
	stopPair(session)
}

func (s *Service) dropPair(session *pairSession) {
	s.pairMu.Lock()
	defer s.pairMu.Unlock()
	if s.pair == session {
		s.pair = nil
	}
}

func stopPair(session *pairSession) {
	if session == nil {
		return
	}
	session.cancel()
	<-session.finished
}

func (s *Service) openPair(ctx context.Context, host domain.SavedHost) (*pairSession, context.Context, error) {
	s.pairMu.Lock()
	defer s.pairMu.Unlock()
	if s.pair != nil {
		select {
		case <-s.pair.finished:
			s.pair = nil
		default:
			return nil, nil, errPairOpen
		}
	}
	sessionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pairSessionLimit)
	s.pair = &pairSession{
		host:     host,
		cancel:   cancel,
		ready:    make(chan string, 1),
		answer:   make(chan bool, 1),
		done:     make(chan pairDone, 1),
		finished: make(chan struct{}),
	}
	return s.pair, sessionCtx, nil
}

func (s *Service) takeAnswer() (*pairSession, error) {
	s.pairMu.Lock()
	defer s.pairMu.Unlock()
	if s.pair == nil || s.pair.answered {
		return nil, errPairNotWaiting
	}
	s.pair.answered = true
	return s.pair, nil
}

func (s *Service) runPair(ctx context.Context, session *pairSession, key domain.PhoneKey) {
	defer close(session.finished)
	defer session.cancel()
	var pinned, replaced bool
	onCode := func(window context.Context, code string, offer domain.PairOffer) (bool, error) {
		if offer.User != session.host.User() {
			return false, &pairFault{sentence: fmt.Sprintf("This Mac's user is %s, but you saved it as %s. Fix the saved Mac and pair again.", offer.User, session.host.User())}
		}
		session.ready <- code
		select {
		case match := <-session.answer:
			if !match {
				return false, nil
			}
			var err error
			if replaced, err = s.pinOffered(ctx, session.host.ID(), offer.HostKeys); err != nil {
				return false, &pairFault{sentence: "The Mac's host key could not be saved: " + err.Error(), cause: err}
			}
			pinned = true
			return true, nil
		case <-window.Done():
			if ctx.Err() != nil {
				return false, context.Cause(ctx)
			}
			return false, errPairWindowEnd
		}
	}
	report, err := s.pairer.Pair(ctx, session.host.Host(), key, onCode)
	session.done <- pairDone{report: report, err: err, pinned: pinned, replaced: replaced}
}

func (s *Service) pinOffered(ctx context.Context, id domain.HostID, offered []string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hosts.KeepOrSetPin(ctx, id, offered)
}

func pairOutcomeOf(host domain.SavedHost, match bool, done pairDone) (domain.PairOutcome, error) {
	if done.err == nil {
		if !match {
			return domain.PairOutcome{Status: domain.PairNoMatch}, nil
		}
		return domain.PairOutcome{Status: resultStatuses[done.report.Result], PinReplaced: done.replaced}, nil
	}
	if done.pinned && !errors.Is(done.err, context.Canceled) && !errors.Is(done.err, context.DeadlineExceeded) {
		return domain.PairOutcome{Status: domain.PairNoAnswer, PinReplaced: done.replaced}, nil
	}
	return domain.PairOutcome{}, pairFaultOf(host, done.err)
}

func pairFaultOf(host domain.SavedHost, err error) error {
	var fault *pairFault
	switch {
	case errors.As(err, &fault), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, ErrPairBusy):
		return &pairFault{sentence: "Another device is pairing with this Mac.", cause: err}
	case errors.Is(err, ErrPairUnreachable):
		return &pairFault{sentence: fmt.Sprintf("Could not reach the pairing port on %s. Open Pair a phone on the Mac first. If it is open, the Mac's firewall may be blocking it; you can add the key by hand.", host.Name()), cause: err}
	case errors.Is(err, ErrPairProtocol):
		return &pairFault{sentence: fmt.Sprintf("%s sent something this app does not understand, so pairing stopped. Nothing was added.", host.Name()), cause: err}
	}
	return &pairFault{sentence: fmt.Sprintf("Pairing with %s stopped. Nothing was added.", host.Name()), cause: err}
}
