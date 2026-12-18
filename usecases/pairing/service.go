package pairing

import (
	"context"
	"encoding/hex"
	"io"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

type State string

const (
	StateOff            State = "off"
	StateListening      State = "listening"
	StateOffered        State = "offered"
	StateCodeReady      State = "codeReady"
	StatePhoneConfirmed State = "phoneConfirmed"
	StateWriting        State = "writing"
	StateDone           State = "done"
	StateClosed         State = "closed"
)

const (
	ReasonNoPhone        = "No phone connected. Pairing closed after 3 minutes."
	ReasonTimedOut       = "Pairing closed after 3 minutes. Nothing was added."
	ReasonLeft           = "A device connected and left before the numbers were compared. Nothing was added. If this repeats, add the key by hand."
	ReasonDeclined       = "The phone said the numbers did not match. Pairing stopped, nothing was added."
	ReasonCommit         = "The phone's answer did not match what it sent first. Pairing stopped, nothing was added."
	ReasonStopped        = "Pairing stopped, nothing was added."
	ReasonCancelled      = "Pairing was cancelled. Nothing was added."
	ReasonShutdown       = "The engine stopped. Nothing was added."
	AlreadyOpen          = "Pairing is already open."
	ClosedBeforeDeciding = "Pairing closed before you decided."
	wrongCode            = "That is not the number pairing is showing."
	notConfirmed         = "The phone has not confirmed the number yet."
)

const (
	ResultAdded    = "added"
	ResultAlready  = "already"
	ResultDeclined = "declined"
	ResultFailed   = "failed"
	ResultExpired  = "expired"
)

type End string

const (
	EndDone   End = "done"
	EndLeft   End = "left"
	EndCommit End = "commit"
	EndFailed End = "failed"
	EndHalted End = "halted"
)

type Handler interface {
	Hello(commit []byte, peer string) (domain.PairOffer, error)
	Reveal(key string, phoneNonce []byte) (string, error)
	Confirm(match bool)
	Result() <-chan string
}

type Probe interface {
	HostKeys(ctx context.Context) ([]string, error)
}

type Listener interface {
	Open(ctx context.Context, h Handler, ended func(End)) (port int, stop func(), err error)
}

type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) (stop func() bool)
}

type Keys interface {
	Line(in phones.Input) (string, error)
	Authorize(ctx context.Context, in phones.Input) (phones.Result, error)
}

type Snapshot struct {
	State    State
	Session  string
	Code     string
	Port     int
	Deadline time.Time
	Reason   string
	Peer     string
}

type Service struct {
	probe    Probe
	listener Listener
	clock    Clock
	random   io.Reader
	keys     Keys
	user     string

	starting sync.Mutex
	writing  sync.Mutex
	mu       sync.Mutex
	current  *session
	closed   []func(session string)
}

type session struct {
	id        string
	state     State
	port      int
	deadline  time.Time
	reason    string
	peer      string
	pins      []string
	commit    []byte
	macNonce  []byte
	keyLine   string
	code      string
	result    chan string
	cancel    context.CancelFunc
	stop      func()
	timer     func() bool
	announced bool
	torn      bool
}

type Ports struct {
	Probe    Probe
	Listener Listener
	Clock    Clock
	Random   io.Reader
}

func New(ports Ports, keys Keys, user string) *Service {
	return &Service{probe: ports.Probe, listener: ports.Listener, clock: ports.Clock, random: ports.Random, keys: keys, user: user}
}

func (s *Service) OnClosed(f func(session string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = append(s.closed, f)
}

func (s *Service) Start(ctx context.Context) (Snapshot, error) {
	if !s.starting.TryLock() {
		return Snapshot{}, &domain.ConflictError{Reason: AlreadyOpen}
	}
	defer s.starting.Unlock()
	s.mu.Lock()
	open := s.current != nil && s.current.live()
	s.mu.Unlock()
	if open {
		return Snapshot{}, &domain.ConflictError{Reason: AlreadyOpen}
	}
	pins, err := s.probe.HostKeys(ctx)
	if err != nil {
		return Snapshot{}, probeFailure(ctx, err)
	}
	id, err := s.randomHex(8)
	if err != nil {
		return Snapshot{}, err
	}
	sess := &session{id: id, state: StateListening, pins: pins, result: make(chan string, 1)}
	sess.deadline = s.clock.Now().Add(time.Duration(domain.PairWindowSeconds) * time.Second)
	serve, cancel := context.WithCancel(context.WithoutCancel(ctx))
	sess.cancel = cancel
	port, stop, err := s.listener.Open(serve, &handler{service: s, session: sess}, func(end End) { s.ended(sess, end) })
	if err != nil {
		cancel()
		return Snapshot{}, err
	}
	timer := s.clock.AfterFunc(time.Duration(domain.PairWindowSeconds)*time.Second, func() { s.expire(sess) })
	s.mu.Lock()
	sess.port, sess.stop, sess.timer = port, stop, timer
	finished := !sess.live()
	s.current = sess
	snap := s.snapshotLocked()
	s.mu.Unlock()
	if finished {
		s.teardown(sess)
	}
	return snap, nil
}

func probeFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	return &domain.ConflictError{Reason: err.Error()}
}

func (s *Service) randomHex(n int) (string, error) {
	b, err := s.randomBytes(n)
	return hex.EncodeToString(b), err
}

func (s *Service) randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := io.ReadFull(s.random, b)
	return b, err
}

func (se *session) live() bool {
	switch se.state {
	case StateListening, StateOffered, StateCodeReady, StatePhoneConfirmed, StateWriting:
		return true
	}
	return false
}

func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *Service) snapshotLocked() Snapshot {
	sess := s.current
	if sess == nil {
		return Snapshot{State: StateOff}
	}
	snap := Snapshot{State: sess.state, Session: sess.id, Port: sess.port, Deadline: sess.deadline, Reason: sess.reason, Peer: sess.peer}
	switch sess.state {
	case StateCodeReady, StatePhoneConfirmed, StateWriting:
		snap.Code = sess.code
	}
	return snap
}

func (s *Service) Cancel() { s.endLive(nil, ResultDeclined, ReasonCancelled) }

func (s *Service) Close() { s.endLive(nil, ResultFailed, ReasonShutdown) }

func (s *Service) expire(sess *session) {
	s.writing.Lock()
	s.mu.Lock()
	reason := ReasonTimedOut
	if sess.state == StateListening {
		reason = ReasonNoPhone
	}
	announce := s.endLocked(sess, ResultExpired, reason)
	s.teardownLocked(sess)
	s.mu.Unlock()
	s.writing.Unlock()
	s.announce(announce)
}

func (s *Service) endLive(only *session, result, reason string) {
	s.writing.Lock()
	s.mu.Lock()
	sess := only
	if sess == nil {
		sess = s.current
	}
	var announce *session
	if sess != nil {
		announce = s.endLocked(sess, result, reason)
	}
	s.mu.Unlock()
	s.writing.Unlock()
	s.announce(announce)
}

func (s *Service) ended(sess *session, end End) {
	switch end {
	case EndDone:
		s.teardown(sess)
	case EndLeft:
		s.endLive(sess, ResultFailed, ReasonLeft)
	case EndCommit:
		s.endLive(sess, ResultFailed, ReasonCommit)
	case EndFailed:
		s.endLive(sess, ResultFailed, ReasonStopped)
	}
}

func (s *Service) endLocked(sess *session, result, reason string) *session {
	if !sess.live() {
		return nil
	}
	sess.state, sess.reason = StateClosed, reason
	sess.code = ""
	s.deliver(sess, result)
	s.teardownLocked(sess)
	return sess
}

func (s *Service) deliver(sess *session, result string) {
	select {
	case sess.result <- result:
	default:
	}
}

func (s *Service) teardown(sess *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.teardownLocked(sess)
}

func (s *Service) teardownLocked(sess *session) {
	if sess.cancel != nil {
		sess.cancel()
	}
	if sess.timer != nil {
		sess.timer()
	}
	if sess.stop != nil && !sess.torn {
		sess.torn = true
		sess.stop()
	}
}

func (s *Service) announce(sess *session) {
	if sess == nil {
		return
	}
	s.mu.Lock()
	first := !sess.announced
	sess.announced = true
	callbacks := append([]func(string){}, s.closed...)
	s.mu.Unlock()
	if !first {
		return
	}
	for _, f := range callbacks {
		f(sess.id)
	}
}

func (s *Service) check(session, code string, want State) (*session, error) {
	sess := s.current
	switch {
	case sess == nil, sess.id != session, !sess.live():
		return nil, &domain.ConflictError{Reason: ClosedBeforeDeciding}
	case sess.state != want:
		return nil, &domain.ConflictError{Reason: notConfirmed}
	case code != sess.code:
		return nil, &domain.ConflictError{Reason: wrongCode}
	}
	return sess, nil
}

func (s *Service) Line(session, code string, in phones.Input) (string, error) {
	s.mu.Lock()
	sess, err := s.check(session, code, StatePhoneConfirmed)
	var key string
	if err == nil {
		key = sess.keyLine
	}
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	in.PublicKey = key
	return s.keys.Line(in)
}

func (s *Service) Allow(ctx context.Context, session, code string, in phones.Input) (phones.Result, error) {
	s.writing.Lock()
	s.mu.Lock()
	sess, err := s.check(session, code, StatePhoneConfirmed)
	if err != nil {
		s.mu.Unlock()
		s.writing.Unlock()
		return phones.Result{}, err
	}
	sess.state = StateWriting
	in.PublicKey = sess.keyLine
	s.mu.Unlock()

	result, err := s.keys.Authorize(context.WithoutCancel(ctx), in)

	s.mu.Lock()
	status := ResultAdded
	switch {
	case err != nil:
		sess.state, sess.reason, status = StateClosed, ReasonStopped, ResultFailed
	case !result.Added:
		sess.state, status = StateDone, ResultAlready
	default:
		sess.state = StateDone
	}
	sess.code = ""
	s.deliver(sess, status)
	if sess.state == StateClosed {
		s.teardownLocked(sess)
	}
	s.mu.Unlock()
	s.writing.Unlock()
	s.announce(sess)
	return result, err
}

type handler struct {
	service *Service
	session *session
}

func (h *handler) Result() <-chan string { return h.session.result }

func (h *handler) Hello(commit []byte, peer string) (domain.PairOffer, error) {
	s := h.service
	nonce, err := s.randomBytes(domain.PairNonceBytes)
	if err != nil {
		return domain.PairOffer{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := h.session
	if sess.state != StateListening {
		return domain.PairOffer{}, &domain.ConflictError{Reason: ReasonStopped}
	}
	seconds := int(sess.deadline.Sub(s.clock.Now()) / time.Second)
	offer := domain.PairOffer{MacNonce: nonce, HostKeys: sess.pins, User: s.user, Seconds: min(seconds, domain.PairWindowSeconds)}
	if err := offer.Check(); err != nil {
		return domain.PairOffer{}, err
	}
	sess.state, sess.commit, sess.macNonce, sess.peer = StateOffered, commit, nonce, peer
	return offer, nil
}

func (h *handler) Reveal(keyLine string, phoneNonce []byte) (string, error) {
	s := h.service
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := h.session
	if sess.state != StateOffered {
		return "", &domain.ConflictError{Reason: ReasonStopped}
	}
	key, err := domain.ParsePhoneKey(keyLine)
	if err != nil {
		return "", err
	}
	sess.keyLine = keyLine
	sess.code = domain.PairCode(phoneNonce, sess.macNonce, key, s.user, sess.pins)
	sess.state = StateCodeReady
	return sess.code, nil
}

func (h *handler) Confirm(match bool) {
	s := h.service
	s.mu.Lock()
	if h.session.state != StateCodeReady {
		s.mu.Unlock()
		return
	}
	if match {
		h.session.state = StatePhoneConfirmed
		s.mu.Unlock()
		return
	}
	announce := s.endLocked(h.session, ResultDeclined, ReasonDeclined)
	s.mu.Unlock()
	s.announce(announce)
}
