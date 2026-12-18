package bridges

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os/user"
	"path/filepath"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pairnet"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshprobe"
	"github.com/bionis-labs/silly-cone-valley/usecases/pairing"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const (
	sshdAddress       = "127.0.0.1:22"
	portInUseSentence = "Port 22822 is in use, so this Mac cannot listen for a phone."
)

type sshdProbe struct{}

func (sshdProbe) HostKeys(ctx context.Context) ([]string, error) {
	return sshprobe.HostKeys(ctx, sshdAddress)
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) AfterFunc(d time.Duration, f func()) func() bool { return time.AfterFunc(d, f).Stop }

type pairListener struct {
	addr string
	work sync.WaitGroup
}

func newPairListener() *pairListener { return &pairListener{addr: fmt.Sprintf(":%d", domain.PairPort)} }

func (l *pairListener) Open(ctx context.Context, h pairing.Handler, ended func(pairing.End)) (int, func(), error) {
	ln, err := net.Listen("tcp", l.addr)
	if err != nil {
		return 0, nil, &domain.ConflictError{Reason: portInUseSentence}
	}
	l.work.Go(func() { ended(endOf(pairnet.Serve(ctx, ln, serveHandler{h}, pairnet.DefaultDeadlines()))) })
	return ln.Addr().(*net.TCPAddr).Port, func() { _ = ln.Close() }, nil
}

func (l *pairListener) wait() { l.work.Wait() }

func endOf(err error) pairing.End {
	switch {
	case err == nil:
		return pairing.EndDone
	case errors.Is(err, pairnet.ErrLeftBeforeCompare):
		return pairing.EndLeft
	case errors.Is(err, pairnet.ErrCommitMismatch):
		return pairing.EndCommit
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return pairing.EndHalted
	}
	return pairing.EndFailed
}

type serveHandler struct{ pairing.Handler }

var _ pairnet.Handler = serveHandler{}

func (s serveHandler) Reveal(r pairnet.Reveal) (string, error) {
	return s.Handler.Reveal(r.Key, r.PhoneNonce)
}

func newPairing(keys *phones.Service, probe pairing.Probe, listener pairing.Listener, login string) *pairing.Service {
	return pairing.New(pairing.Ports{Probe: probe, Listener: listener, Clock: realClock{}, Random: rand.Reader}, keys, login)
}

type pairWiring struct {
	addr  string
	probe pairing.Probe
}

func newPhoneSide(cfg config.Config, wiring pairWiring) (*phones.Service, *phoneHost, *pairing.Service, *pairListener) {
	keys, host := newPhones(cfg)
	listener := newPairListener()
	if wiring.addr != "" {
		listener.addr = wiring.addr
	}
	var probe pairing.Probe = sshdProbe{}
	if wiring.probe != nil {
		probe = wiring.probe
	}
	return keys, host, newPairing(keys, probe, listener, loginName(cfg.Home)), listener
}

func loginName(home string) string {
	if current, err := user.Current(); err == nil && current.Username != "" {
		return current.Username
	}
	return filepath.Base(home)
}
