package sshprobe_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/bionis-labs/silly-cone-valley/drivers/sshprobe"
)

const remoteLoginOff = "Remote Login is off. Turn it on in System Settings, General, Sharing."

type fakeSSHD struct {
	addr     string
	attempts atomic.Int32
	authSeen atomic.Int32
}

func signerOf(t *testing.T, key any) ssh.Signer {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(key)
	require.NoError(t, err)
	return signer
}

func ed25519Signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return signerOf(t, key)
}

func ecdsaSigner(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return signerOf(t, key)
}

func rsaSigner(t *testing.T) ssh.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	return signerOf(t, key)
}

func pinText(key ssh.PublicKey) string { return key.Type() + " " + ssh.FingerprintSHA256(key) }

func startSSHD(t *testing.T, hostKeys ...ssh.Signer) *fakeSSHD {
	t.Helper()
	sshd := &fakeSSHD{}
	config := &ssh.ServerConfig{
		NoClientAuth:    true,
		AuthLogCallback: func(ssh.ConnMetadata, string, error) { sshd.authSeen.Add(1) },
	}
	for _, key := range hostKeys {
		config.AddHostKey(key)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	sshd.addr = listener.Addr().String()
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
			sshd.attempts.Add(1)
			open.Go(func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				if serverConn, _, _, err := ssh.NewServerConn(conn, config); err == nil {
					_ = serverConn.Close()
				}
			})
		}
	})
	return sshd
}

func startSilentServer(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var open sync.WaitGroup
	release := make(chan struct{})
	t.Cleanup(func() {
		close(release)
		_ = listener.Close()
		open.Wait()
	})
	open.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			open.Go(func() {
				defer conn.Close()
				<-release
			})
		}
	})
	return listener.Addr().String()
}

func TestHostKeys_AllThreeKindsComeBackBestFirstInThePhonesPinForm(t *testing.T) {
	ed, ec, rs := ed25519Signer(t), ecdsaSigner(t), rsaSigner(t)
	sshd := startSSHD(t, rs, ec, ed)

	pins, err := sshprobe.HostKeys(context.Background(), sshd.addr)

	require.NoError(t, err)
	require.Equal(t, []string{pinText(ed.PublicKey()), pinText(ec.PublicKey()), pinText(rs.PublicKey())}, pins)
	require.Zero(t, sshd.authSeen.Load(), "the probe went on to authenticate")
}

func TestHostKeys_AServerWithoutEcdsaGivesTheOtherTwoInOrder(t *testing.T) {
	ed, rs := ed25519Signer(t), rsaSigner(t)
	sshd := startSSHD(t, rs, ed)

	pins, err := sshprobe.HostKeys(context.Background(), sshd.addr)

	require.NoError(t, err)
	require.Equal(t, []string{pinText(ed.PublicKey()), pinText(rs.PublicKey())}, pins)
}

func TestHostKeys_AServerWithOnlyEcdsaGivesOnePin(t *testing.T) {
	ec := ecdsaSigner(t)
	sshd := startSSHD(t, ec)

	pins, err := sshprobe.HostKeys(context.Background(), sshd.addr)

	require.NoError(t, err)
	require.Equal(t, []string{pinText(ec.PublicKey())}, pins)
	require.Zero(t, sshd.authSeen.Load())
}

func TestHostKeys_ThePinsHaveTheShapeThePhoneChecks(t *testing.T) {
	sshd := startSSHD(t, ed25519Signer(t), ecdsaSigner(t), rsaSigner(t))

	pins, err := sshprobe.HostKeys(context.Background(), sshd.addr)

	require.NoError(t, err)
	require.LessOrEqual(t, len(pins), 3)
	for _, pin := range pins {
		require.Regexp(t, `^(ssh-ed25519|ecdsa-sha2-nistp256|ssh-rsa) SHA256:[A-Za-z0-9+/]{43}$`, pin)
	}
}

func TestHostKeys_NothingListeningIsRemoteLoginOff(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	pins, err := sshprobe.HostKeys(context.Background(), addr)

	require.Nil(t, pins)
	require.EqualError(t, err, remoteLoginOff)
}

func TestHostKeys_AServerThatSendsNothingTimesOutAsRemoteLoginOff(t *testing.T) {
	addr := startSilentServer(t)
	started := time.Now()

	pins, err := sshprobe.HostKeysWithin(context.Background(), addr, 150*time.Millisecond)

	require.Nil(t, pins)
	require.EqualError(t, err, remoteLoginOff)
	require.Less(t, time.Since(started), 3*time.Second)
}

func TestHostKeys_ASocketThatIsNotSSHIsRemoteLoginOff(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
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
			_, _ = conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			_ = conn.Close()
		}
	})

	_, err = sshprobe.HostKeys(context.Background(), listener.Addr().String())

	require.EqualError(t, err, remoteLoginOff)
}

func TestHostKeys_OnlyTheGivenAddressIsContacted(t *testing.T) {
	asked := startSSHD(t, ed25519Signer(t))
	bystander := startSSHD(t, ed25519Signer(t))

	_, err := sshprobe.HostKeys(context.Background(), asked.addr)

	require.NoError(t, err)
	require.Positive(t, asked.attempts.Load())
	require.Zero(t, bystander.attempts.Load())
}

func TestHostKeys_ACancelledContextStopsTheProbe(t *testing.T) {
	addr := startSilentServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := sshprobe.HostKeys(ctx, addr)

	require.Error(t, err)
}
