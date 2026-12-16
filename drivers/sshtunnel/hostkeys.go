package sshtunnel

import (
	"fmt"
	"net"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var firstUseAlgorithms = []string{ssh.KeyAlgoECDSA256, ssh.KeyAlgoED25519, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}

type KnownHosts interface {
	Fingerprint(host string) (string, bool)
	Remember(host, fingerprint string) error
}

type pin struct {
	mu      sync.Mutex
	known   KnownHosts
	addr    string
	pinned  string
	refused error
}

func newPin(known KnownHosts, addr string) *pin {
	pinned, _ := known.Fingerprint(addr)
	return &pin{known: known, addr: addr, pinned: pinned}
}

func pinOf(key ssh.PublicKey) string { return key.Type() + " " + ssh.FingerprintSHA256(key) }

func (p *pin) algorithms() []string {
	keyType, _, ok := strings.Cut(p.pinned, " ")
	switch {
	case !ok:
		return firstUseAlgorithms
	case keyType == ssh.KeyAlgoRSA:
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	default:
		return []string{keyType}
	}
}

func (p *pin) isPinned() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pinned != ""
}

func (p *pin) refusal() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.refused
}

func (p *pin) changed() error { return fmt.Errorf("%s: %w", p.addr, domain.ErrHostKeyChanged) }

func (p *pin) callback(_ string, _ net.Addr, key ssh.PublicKey) error {
	seen := pinOf(key)
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.pinned == "":
		if err := p.known.Remember(p.addr, seen); err != nil {
			p.refused = fmt.Errorf("%s: the host key could not be saved, so nothing connected: %w", p.addr, err)
			return p.refused
		}
		p.pinned = seen
		return nil
	case p.pinned == seen:
		return nil
	default:
		p.refused = p.changed()
		return p.refused
	}
}
