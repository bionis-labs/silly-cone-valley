package sshtunnel_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"net"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

const noExitStatus = ^uint32(0)

type execHandler func(command string) (stdout string, status uint32)

type serverOptions struct {
	hostKeys     []ssh.Signer
	rejectClient bool
	rekeyAfter   uint64
	exec         execHandler
	stderr       string
	keepAliveLag time.Duration
}

type testServer struct {
	addr     string
	hostPub  ssh.PublicKey
	hostPubs map[string]ssh.PublicKey
	clientEC *ecdsa.PrivateKey
	exec     execHandler
	stderr   string
	lag      time.Duration

	mu      sync.Mutex
	conns   map[*ssh.ServerConn]struct{}
	targets []string
}

func (s *testServer) forwarded() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.targets)
}

func (s *testServer) noteTarget(target string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.targets = append(s.targets, target)
}

func (s *testServer) track(conn *ssh.ServerConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conns == nil {
		s.conns = map[*ssh.ServerConn]struct{}{}
	}
	s.conns[conn] = struct{}{}
}

func (s *testServer) untrack(conn *ssh.ServerConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, conn)
}

func (s *testServer) connectionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

func (s *testServer) dropConnections() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for conn := range s.conns {
		_ = conn.Close()
	}
}

func newECDSASigner(t *testing.T) ssh.Signer {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(newECDSAKey(t))
	require.NoError(t, err)
	return signer
}

func newECDSAP384Signer(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(key)
	require.NoError(t, err)
	return signer
}

func newED25519Signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(key)
	require.NoError(t, err)
	return signer
}

func pinText(key ssh.PublicKey) string { return key.Type() + " " + ssh.FingerprintSHA256(key) }

func newECDSAKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return key
}

func startServer(t *testing.T, exec execHandler) *testServer {
	t.Helper()
	return startServerWith(t, serverOptions{exec: exec})
}

func startServerWith(t *testing.T, opts serverOptions) *testServer {
	t.Helper()
	hostKeys := opts.hostKeys
	if len(hostKeys) == 0 {
		hostKeys = []ssh.Signer{newECDSASigner(t)}
	}
	clientKey := newECDSAKey(t)
	authorized := clientKey
	if opts.rejectClient {
		authorized = newECDSAKey(t)
	}
	authorizedPub, err := ssh.NewPublicKey(&authorized.PublicKey)
	require.NoError(t, err)

	config := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if bytes.Equal(key.Marshal(), authorizedPub.Marshal()) {
				return nil, nil
			}
			return nil, ssh.ErrNoAuth
		},
	}
	config.RekeyThreshold = opts.rekeyAfter
	hostPubs := map[string]ssh.PublicKey{}
	for _, hostKey := range hostKeys {
		config.AddHostKey(hostKey)
		hostPubs[hostKey.PublicKey().Type()] = hostKey.PublicKey()
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &testServer{addr: listener.Addr().String(), hostPub: hostKeys[0].PublicKey(), hostPubs: hostPubs, clientEC: clientKey, exec: opts.exec, stderr: opts.stderr, lag: opts.keepAliveLag}

	var open sync.WaitGroup
	t.Cleanup(func() {
		_ = listener.Close()
		open.Wait()
	})
	open.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			open.Go(func() { server.serve(conn, config) })
		}
	})
	return server
}

func (s *testServer) serve(conn net.Conn, config *ssh.ServerConfig) {
	defer conn.Close()
	serverConn, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	s.track(serverConn)
	defer s.untrack(serverConn)
	defer serverConn.Close()
	go s.answerGlobalRequests(requests)
	for newChannel := range channels {
		switch newChannel.ChannelType() {
		case "direct-tcpip":
			go s.forward(newChannel)
			continue
		case "session":
		default:
			_ = newChannel.Reject(ssh.UnknownChannelType, "only sessions and forwards")
			continue
		}
		channel, channelRequests, err := newChannel.Accept()
		if err != nil {
			return
		}
		go s.session(channel, channelRequests)
	}
}

func (s *testServer) answerGlobalRequests(requests <-chan *ssh.Request) {
	for request := range requests {
		if request.Type == "keepalive@openssh.com" {
			time.Sleep(s.lag)
		}
		if request.WantReply {
			_ = request.Reply(false, nil)
		}
	}
}

func (s *testServer) forward(newChannel ssh.NewChannel) {
	var target struct {
		Host       string
		Port       uint32
		OriginHost string
		OriginPort uint32
	}
	if err := ssh.Unmarshal(newChannel.ExtraData(), &target); err != nil {
		_ = newChannel.Reject(ssh.Prohibited, "unreadable target")
		return
	}
	s.noteTarget(net.JoinHostPort(target.Host, strconv.Itoa(int(target.Port))))
	if target.Host != "127.0.0.1" {
		_ = newChannel.Reject(ssh.Prohibited, "only 127.0.0.1 is reachable")
		return
	}
	conn, err := net.Dial("tcp", net.JoinHostPort(target.Host, strconv.Itoa(int(target.Port))))
	if err != nil {
		_ = newChannel.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	channel, requests, err := newChannel.Accept()
	if err != nil {
		_ = conn.Close()
		return
	}
	go ssh.DiscardRequests(requests)
	closeBoth := func() {
		_ = channel.Close()
		_ = conn.Close()
	}
	go func() {
		_, _ = io.Copy(conn, channel)
		closeBoth()
	}()
	_, _ = io.Copy(channel, conn)
	closeBoth()
}

func (s *testServer) session(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()
	for request := range requests {
		if request.Type != "exec" || s.exec == nil {
			_ = request.Reply(false, nil)
			continue
		}
		var payload struct{ Command string }
		if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
			_ = request.Reply(false, nil)
			continue
		}
		_ = request.Reply(true, nil)
		stdout, status := s.exec(payload.Command)
		if status == noExitStatus {
			return
		}
		_, _ = channel.Write([]byte(stdout))
		_, _ = channel.Stderr().Write([]byte(s.stderr))
		_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
		return
	}
}

func startSilentListener(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var mu sync.Mutex
	var held []net.Conn
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range held {
			_ = conn.Close()
		}
	})
	return listener.Addr().String()
}
