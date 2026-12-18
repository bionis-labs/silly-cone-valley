package sshprobe

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	attemptWithin = 3 * time.Second
	probeUser     = "probe"
)

var ErrRemoteLoginOff = errors.New("Remote Login is off. Turn it on in System Settings, General, Sharing.")

var errRecorded = errors.New("sshprobe: host key recorded")

var hostKeyAlgorithms = []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoRSASHA512}

func HostKeys(ctx context.Context, addr string) ([]string, error) {
	return HostKeysWithin(ctx, addr, attemptWithin)
}

func HostKeysWithin(ctx context.Context, addr string, within time.Duration) ([]string, error) {
	found := make([]string, len(hostKeyAlgorithms))
	var attempts sync.WaitGroup
	for i, algorithm := range hostKeyAlgorithms {
		attempts.Go(func() { found[i] = pinFor(ctx, addr, algorithm, within) })
	}
	attempts.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var pins []string
	for _, pin := range found {
		if pin != "" {
			pins = append(pins, pin)
		}
	}
	if len(pins) == 0 {
		return nil, ErrRemoteLoginOff
	}
	return pins, nil
}

func pinFor(ctx context.Context, addr, algorithm string, within time.Duration) string {
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return ""
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	recorded := make(chan string, 1)
	config := &ssh.ClientConfig{
		User:              probeUser,
		HostKeyAlgorithms: []string{algorithm},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			recorded <- key.Type() + " " + ssh.FingerprintSHA256(key)
			return errRecorded
		},
	}
	_, _, _, _ = ssh.NewClientConn(conn, addr, config)
	select {
	case pin := <-recorded:
		return pin
	default:
		return ""
	}
}
