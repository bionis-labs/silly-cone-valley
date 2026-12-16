package sshtunnel_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshtunnel"
)

const secretToken = "tok-SECRET_9f8e7d"

func dialServer(t *testing.T, opts serverOptions) *sshtunnel.Client {
	t.Helper()
	return dialTo(t, startServerWith(t, opts))
}

func dialTo(t *testing.T, server *testServer) *sshtunnel.Client {
	t.Helper()
	client, err := sshtunnel.Dial(t.Context(), server.addr, "alex", newKeySigner(t, server.clientEC, nil), newMemoryHosts(nil))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func answering(stdout string, status uint32) serverOptions {
	return serverOptions{exec: func(string) (string, uint32) { return stdout, status }}
}

func TestEngineAddress_ParsesThePortAndHidesTheToken(t *testing.T) {
	client := dialServer(t, answering("http://127.0.0.1:61774/#t="+secretToken+"\n", 0))

	addr, err := client.EngineAddress(t.Context())

	require.NoError(t, err)
	require.Equal(t, 61774, addr.Port)
	require.Equal(t, secretToken, addr.Token.Reveal())
}

func TestEngineAddress_SendsAFixedHarmlessCommand(t *testing.T) {
	var mu sync.Mutex
	var got string
	client := dialServer(t, serverOptions{exec: func(command string) (string, uint32) {
		mu.Lock()
		defer mu.Unlock()
		got = command
		return "http://127.0.0.1:8080/#t=abc\n", 0
	}})

	_, err := client.EngineAddress(t.Context())

	require.NoError(t, err)
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, "open", got)
}

func TestEngineAddress_RefusesOutputItDoesNotUnderstandWithoutQuotingIt(t *testing.T) {
	cases := map[string]string{
		"extra line":         "http://127.0.0.1:8080/#t=" + secretToken + "\nmore\n",
		"leading line":       "hello\nhttp://127.0.0.1:8080/#t=" + secretToken + "\n",
		"another host":       "http://10.0.0.5:8080/#t=" + secretToken + "\n",
		"localhost name":     "http://localhost:8080/#t=" + secretToken + "\n",
		"https":              "https://127.0.0.1:8080/#t=" + secretToken + "\n",
		"port zero":          "http://127.0.0.1:0/#t=" + secretToken + "\n",
		"port too big":       "http://127.0.0.1:65536/#t=" + secretToken + "\n",
		"port overflows":     "http://127.0.0.1:99999999999999999999/#t=" + secretToken + "\n",
		"empty token":        "http://127.0.0.1:8080/#t=\n",
		"long token":         "http://127.0.0.1:8080/#t=" + strings.Repeat("a", 201) + "\n",
		"bad token char":     "http://127.0.0.1:8080/#t=" + secretToken + "%20x\n",
		"trailing text":      "http://127.0.0.1:8080/#t=" + secretToken + " \n",
		"carriage return":    "http://127.0.0.1:8080/#t=" + secretToken + "\r\n",
		"empty output":       "",
		"too much output":    "http://127.0.0.1:8080/#t=" + secretToken + strings.Repeat("\n", 5000),
		"token then garbage": "http://127.0.0.1:8080/#t=" + secretToken + "\x00",
	}
	for name, output := range cases {
		t.Run(name, func(t *testing.T) {
			client := dialServer(t, answering(output, 0))

			addr, err := client.EngineAddress(t.Context())

			require.EqualError(t, err, "The engine printed something this app does not understand.")
			require.Zero(t, addr)
			require.NotContains(t, err.Error(), secretToken)
			require.NotContains(t, err.Error(), "127.0.0.1")
			require.NotContains(t, fmt.Sprintf("%+v", err), secretToken)
		})
	}
}

func TestEngineAddress_DrainsHugeOutputAndRefusesIt(t *testing.T) {
	client := dialServer(t, answering(strings.Repeat("x", 3<<20), 0))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	start := time.Now()

	_, err := client.EngineAddress(ctx)

	require.EqualError(t, err, "The engine printed something this app does not understand.")
	require.Less(t, time.Since(start), 5*time.Second)
}

func TestEngineAddress_TwoParsesOfTheSameTokenAreEqual(t *testing.T) {
	client := dialServer(t, answering("http://127.0.0.1:61774/#t="+secretToken+"\n", 0))

	first, err := client.EngineAddress(t.Context())
	require.NoError(t, err)
	second, err := client.EngineAddress(t.Context())
	require.NoError(t, err)

	require.Equal(t, first, second)
	require.Equal(t, "", sshtunnel.Secret{}.Reveal())
}

func TestEngineAddress_AnAcceptedTokenOfTheLimitLength(t *testing.T) {
	token := strings.Repeat("aB3_-", 40)
	client := dialServer(t, answering("http://127.0.0.1:1/#t="+token+"\n", 0))

	addr, err := client.EngineAddress(t.Context())

	require.NoError(t, err)
	require.Equal(t, 1, addr.Port)
	require.Equal(t, token, addr.Token.Reveal())
}

func TestEngineAddress_NoEngineIsTheSentinel(t *testing.T) {
	cases := map[string]serverOptions{
		"on stdout": answering("level=ERROR msg=\"scvd stopped\" error=\"enginerun: no engine is running\"\n", 1),
		"on stderr": {exec: func(string) (string, uint32) { return "", 1 }, stderr: "level=ERROR msg=\"scvd stopped\" error=\"enginerun: no engine is running\"\n"},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			client := dialServer(t, opts)

			_, err := client.EngineAddress(t.Context())

			require.ErrorIs(t, err, domain.ErrEngineNotRunning)
		})
	}
}

func TestEngineAddress_AnyOtherFailureNamesOnlyTheExitStatus(t *testing.T) {
	cases := map[string]serverOptions{
		"status 1 other text": {exec: func(string) (string, uint32) { return "boom " + secretToken, 1 }, stderr: "bad " + secretToken},
		"status 2":            {exec: func(string) (string, uint32) { return "no engine is running " + secretToken, 2 }},
		"status 127":          {exec: func(string) (string, uint32) { return "http://127.0.0.1:8080/#t=" + secretToken + "\n", 127 }},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			client := dialServer(t, opts)

			_, err := client.EngineAddress(t.Context())

			require.Error(t, err)
			require.False(t, errors.Is(err, domain.ErrEngineNotRunning))
			require.NotContains(t, err.Error(), secretToken)
			require.Contains(t, err.Error(), "exit status")
		})
	}
}

func TestEngineAddress_StopsWhenTheContextEnds(t *testing.T) {
	release := make(chan struct{})
	opts := serverOptions{exec: func(string) (string, uint32) {
		<-release
		return "", 0
	}}
	client := dialServer(t, opts)
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := client.EngineAddress(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), 5*time.Second)
}

func TestEngineAddress_TheSessionIsClosedAfterTheExec(t *testing.T) {
	client := dialServer(t, answering("http://127.0.0.1:8080/#t=abc\n", 0))

	for range 3 {
		_, err := client.EngineAddress(t.Context())
		require.NoError(t, err)
	}
}

func TestSecret_NeverPrintsItsValue(t *testing.T) {
	client := dialServer(t, answering("http://127.0.0.1:61774/#t="+secretToken+"\n", 0))
	addr, err := client.EngineAddress(t.Context())
	require.NoError(t, err)

	type holder struct {
		Name    string
		Address sshtunnel.EngineAddress
		Ptr     *sshtunnel.EngineAddress
	}
	wrapped := holder{Name: "mac", Address: addr, Ptr: &addr}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		for _, value := range []any{addr, &addr, addr.Token, &addr.Token, wrapped, []sshtunnel.EngineAddress{addr}, map[string]sshtunnel.Secret{"k": addr.Token}} {
			text := fmt.Sprintf(verb, value)
			require.NotContains(t, text, secretToken, verb)
			require.NotContains(t, text, fmt.Sprintf("%x", secretToken), verb)
		}
	}
	require.Equal(t, "<hidden>", fmt.Sprint(addr.Token))
	require.Equal(t, "<hidden>", addr.Token.String())
	require.Equal(t, "<hidden>", addr.Token.GoString())
	require.Contains(t, fmt.Sprintf("%+v", addr), "61774")
	require.Contains(t, fmt.Sprintf("%+v", addr), "<hidden>")

	encoded, err := json.Marshal(wrapped)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), secretToken)
	require.Contains(t, string(encoded), `hidden`)
	text, err := addr.Token.MarshalText()
	require.NoError(t, err)
	require.Equal(t, "<hidden>", string(text))

	for name, newHandler := range map[string]func(*bytes.Buffer) slog.Handler{
		"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			logger := slog.New(newHandler(&out))
			logger.Info("dialled", "address", addr, "token", addr.Token, "wrapped", wrapped, slog.Group("g", "t", addr.Token))
			logger.Info("dialled", slog.Any("address", &addr))
			require.NotContains(t, out.String(), secretToken)
			require.Contains(t, out.String(), "hidden")
		})
	}
}

var (
	badVerbT = "%t"
	badVerbC = "%c"
)

func TestSecret_StaysHiddenInUnexportedAndNestedFields(t *testing.T) {
	client := dialServer(t, answering("http://127.0.0.1:61774/#t="+secretToken+"\n", 0))
	addr, err := client.EngineAddress(t.Context())
	require.NoError(t, err)

	type proxyLike struct {
		listen int
		engine sshtunnel.EngineAddress
	}
	type pointerHolder struct{ Ptr *sshtunnel.EngineAddress }
	unexported := proxyLike{listen: 41000, engine: addr}
	nested := pointerHolder{Ptr: &addr}
	values := []any{unexported, &unexported, nested, &nested, []*sshtunnel.EngineAddress{&addr}}

	for _, verb := range []string{"%v", "%+v", "%#v", badVerbT, badVerbC} {
		for _, value := range values {
			text := fmt.Sprintf(verb, value)
			require.NotContains(t, text, secretToken, verb)
			require.NotContains(t, text, fmt.Sprintf("%x", secretToken), verb)
		}
	}
	var out bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&out, nil))
	logger.Info("proxy up", "proxy", unexported, "nested", nested)
	require.NotContains(t, out.String(), secretToken)
}

type frozenLink struct {
	frozen atomic.Bool
	stop   chan struct{}
}

func freezableProxy(t *testing.T, target string) (string, *frozenLink) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	link := &frozenLink{stop: make(chan struct{})}
	var mu sync.Mutex
	var conns []net.Conn
	t.Cleanup(func() {
		_ = listener.Close()
		close(link.stop)
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range conns {
			_ = conn.Close()
		}
	})
	pump := func(dst, src net.Conn) {
		buf := make([]byte, 32<<10)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				if link.frozen.Load() {
					<-link.stop
					return
				}
				if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	go func() {
		for {
			in, err := listener.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", target)
			if err != nil {
				_ = in.Close()
				return
			}
			mu.Lock()
			conns = append(conns, in, out)
			mu.Unlock()
			go pump(out, in)
			go pump(in, out)
		}
	}()
	return listener.Addr().String(), link
}

func TestEngineAddress_ReturnsOnTheDeadlineWhenTheNetworkGoesSilent(t *testing.T) {
	release := make(chan struct{})
	var link *frozenLink
	server := startServerWith(t, serverOptions{exec: func(string) (string, uint32) {
		link.frozen.Store(true)
		<-release
		return "", 0
	}})
	t.Cleanup(func() { close(release) })
	var addr string
	addr, link = freezableProxy(t, server.addr)
	client, err := sshtunnel.Dial(t.Context(), addr, "alex", newKeySigner(t, server.clientEC, nil), newMemoryHosts(nil))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	done := make(chan error, 1)
	start := time.Now()
	go func() { _, err := client.EngineAddress(ctx); done <- err }()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Contains(t, err.Error(), "the Mac did not give the engine address in time")
		require.Less(t, time.Since(start), 1500*time.Millisecond)
	case <-time.After(5 * time.Second):
		t.Fatal("EngineAddress ignored its deadline")
	}
}

func TestEngineAddress_ReturnsOnTheDeadlineWhenTheNetworkIsSilentBeforeTheSession(t *testing.T) {
	server := startServerWith(t, answering("http://127.0.0.1:8080/#t=abc\n", 0))
	proxy, link := freezableProxy(t, server.addr)
	client, err := sshtunnel.Dial(t.Context(), proxy, "alex", newKeySigner(t, server.clientEC, nil), newMemoryHosts(nil))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	link.frozen.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	done := make(chan error, 1)
	start := time.Now()
	go func() { _, err := client.EngineAddress(ctx); done <- err }()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Less(t, time.Since(start), 1500*time.Millisecond)
	case <-time.After(5 * time.Second):
		t.Fatal("EngineAddress ignored its deadline while opening the session")
	}
}

func clientEnded(client *sshtunnel.Client) <-chan struct{} {
	ended := make(chan struct{})
	go func() {
		_ = client.Wait()
		close(ended)
	}()
	return ended
}

func dialKeepingAlive(t *testing.T, addr string, server *testServer, interval, wait time.Duration) *sshtunnel.Client {
	t.Helper()
	client, err := sshtunnel.Dial(t.Context(), addr, "alex", newKeySigner(t, server.clientEC, nil), newMemoryHosts(nil), sshtunnel.WithKeepAlive(interval, wait))
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestKeepAlive_AFrozenLinkEndsTheClientAfterThreeMissedReplies(t *testing.T) {
	server := startServerWith(t, answering("", 0))
	address, link := freezableProxy(t, server.addr)
	interval, wait := 200*time.Millisecond, 600*time.Millisecond
	ended := clientEnded(dialKeepingAlive(t, address, server, interval, wait))
	link.frozen.Store(true)
	frozenAt := time.Now()

	select {
	case <-ended:
		require.Less(t, time.Since(frozenAt), 3*(interval+wait)*3)
		require.Greater(t, time.Since(frozenAt), interval+wait)
	case <-time.After(20 * time.Second):
		t.Fatal("a frozen link did not end the client")
	}
}

func TestKeepAlive_AReplySlowerThanOneIntervalButNotLostKeepsTheClientUp(t *testing.T) {
	server := startServerWith(t, serverOptions{exec: func(string) (string, uint32) { return "", 0 }, keepAliveLag: 800 * time.Millisecond})
	ended := clientEnded(dialKeepingAlive(t, server.addr, server, 200*time.Millisecond, 600*time.Millisecond))

	select {
	case <-ended:
		t.Fatal("a slow keepalive reply closed a healthy tunnel")
	case <-time.After(2500 * time.Millisecond):
	}
}

func TestKeepAlive_AHealthyLinkStaysUpAcrossManyIntervals(t *testing.T) {
	server := startServerWith(t, answering("", 0))
	ended := clientEnded(dialKeepingAlive(t, server.addr, server, 50*time.Millisecond, 200*time.Millisecond))

	select {
	case <-ended:
		t.Fatal("a healthy link was closed by the keepalive")
	case <-time.After(700 * time.Millisecond):
	}
}

func TestKeepAlive_ANonPositiveIntervalSwitchesItOffAndANonPositiveWaitUsesTheDefault(t *testing.T) {
	for name, settings := range map[string][2]time.Duration{
		"zero interval":     {0, 0},
		"negative interval": {-time.Second, -time.Second},
		"zero wait":         {50 * time.Millisecond, 0},
		"negative wait":     {50 * time.Millisecond, -time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			server := startServerWith(t, answering("http://127.0.0.1:8080/#t=abc\n", 0))
			client := dialKeepingAlive(t, server.addr, server, settings[0], settings[1])
			ended := clientEnded(client)

			select {
			case <-ended:
				t.Fatal("the client ended")
			case <-time.After(400 * time.Millisecond):
			}
			address, err := client.EngineAddress(t.Context())
			require.NoError(t, err)
			require.Equal(t, 8080, address.Port)
		})
	}
}
