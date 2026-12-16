package sshtunnel_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshtunnel"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type sessionFixture struct {
	server  *testServer
	engine  *httptest.Server
	session *sshtunnel.Session
	dials   atomic.Int64
	drops   atomic.Int64
	dropped chan struct{}
	http    *http.Client
	token   atomic.Pointer[string]
	port    atomic.Int64
	noOne   atomic.Bool
	hold    atomic.Pointer[chan struct{}]
	entered chan struct{}
}

func newSessionFixture(t *testing.T, handler http.Handler) *sessionFixture {
	t.Helper()
	engine := httptest.NewServer(handler)
	t.Cleanup(engine.Close)
	f := &sessionFixture{engine: engine, dropped: make(chan struct{}, 8), entered: make(chan struct{}, 8)}
	token := secretToken
	f.token.Store(&token)
	f.port.Store(int64(portOf(t, engine)))
	f.server = startServerWith(t, serverOptions{exec: func(string) (string, uint32) {
		if hold := f.hold.Load(); hold != nil {
			f.entered <- struct{}{}
			<-*hold
		}
		if f.noOne.Load() {
			return "no engine is running\n", 1
		}
		return fmt.Sprintf("http://127.0.0.1:%d/#t=%s\n", f.port.Load(), *f.token.Load()), 0
	}})
	server := f.server
	known := newMemoryHosts(nil)
	f.session = sshtunnel.NewSession(func(ctx context.Context) (*sshtunnel.Client, error) {
		f.dials.Add(1)
		return sshtunnel.Dial(ctx, server.addr, "alex", newKeySigner(t, server.clientEC, nil), known)
	}, 0)
	f.session.OnDrop(func() {
		f.drops.Add(1)
		f.dropped <- struct{}{}
	})
	transport := &http.Transport{}
	f.http = &http.Client{Transport: transport}
	t.Cleanup(func() {
		transport.CloseIdleConnections()
		_ = f.session.Close()
	})
	return f
}

func (f *sessionFixture) awaitDrop(t *testing.T) {
	t.Helper()
	select {
	case <-f.dropped:
	case <-time.After(5 * time.Second):
		t.Fatal("OnDrop was not called within 5 seconds")
	}
}

func pollUntil(t *testing.T, condition func() bool, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("the condition did not come true in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (f *sessionFixture) getStatus(t *testing.T, address string) (int, string) {
	t.Helper()
	response, err := f.http.Get(strings.SplitN(address, "#", 2)[0])
	require.NoError(t, err)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, string(body)
}

func hostPort(t *testing.T, address string) string {
	t.Helper()
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	return parsed.Host
}

func TestSession_UpIsIdempotentWhileTheClientLivesAndDialsOnceForConcurrentCallers(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())

	var wg sync.WaitGroup
	addresses := make([]string, 8)
	for i := range addresses {
		wg.Go(func() {
			address, err := f.session.Up(t.Context())
			require.NoError(t, err)
			addresses[i] = address
		})
	}
	wg.Wait()
	again, err := f.session.Up(t.Context())

	require.NoError(t, err)
	require.EqualValues(t, 1, f.dials.Load())
	for _, address := range addresses {
		require.Equal(t, again, address)
	}
	require.True(t, strings.HasSuffix(again, "/#t="+secretToken))
}

func TestSession_ADroppedClientIsRedialledAndTheSameProxyPortComesBack(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	ticks := make(chan struct{})
	finished := make(chan struct{}, 4)
	f := newSessionFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { finished <- struct{}{} }()
		next, _ := strconv.Atoi(r.URL.Query().Get("after"))
		flusher := w.(http.Flusher)
		flusher.Flush()
		for {
			select {
			case <-ticks:
				next++
				_, _ = fmt.Fprintf(w, "id: %d\n\n", next)
				flusher.Flush()
			case <-r.Context().Done():
				return
			}
		}
	}))
	readIDs := func(address string, after int, count int) ([]int, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.SplitN(address, "#", 2)[0]+"events?after="+strconv.Itoa(after), nil)
		if err != nil {
			return nil, err
		}
		response, err := f.http.Do(request)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		scanner := bufio.NewScanner(response.Body)
		var ids []int
		for len(ids) < count {
			select {
			case ticks <- struct{}{}:
			case <-ctx.Done():
				return ids, ctx.Err()
			}
			received := false
			for !received && scanner.Scan() {
				if rest, ok := strings.CutPrefix(scanner.Text(), "id: "); ok {
					id, _ := strconv.Atoi(rest)
					ids = append(ids, id)
					received = true
				}
			}
			if !received {
				return ids, errors.New("the stream ended")
			}
		}
		return ids, nil
	}

	first, err := f.session.Up(ctx)
	require.NoError(t, err)
	seen, err := readIDs(first, 0, 3)
	require.NoError(t, err)
	require.Equal(t, []int{1, 2, 3}, seen)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.SplitN(first, "#", 2)[0]+"events?after=3", nil)
	require.NoError(t, err)
	live, err := f.http.Do(request)
	require.NoError(t, err)
	f.server.dropConnections()
	_, readErr := bufio.NewReader(live.Body).ReadString('\n')
	_ = live.Body.Close()
	require.Error(t, readErr)
	f.awaitDrop(t)
	for range 2 {
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Fatal("an engine stream was not ended by the drop")
		}
	}

	second, err := f.session.Up(ctx)
	require.NoError(t, err)
	require.Equal(t, hostPort(t, first), hostPort(t, second))
	require.EqualValues(t, 2, f.dials.Load())
	resumed, err := readIDs(second, seen[len(seen)-1], 3)
	require.NoError(t, err)
	require.Equal(t, []int{4, 5, 6}, resumed)
}

func TestSession_OnDropIsCalledOnceWhenTheClientDies(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	_, err := f.session.Up(t.Context())
	require.NoError(t, err)

	f.server.dropConnections()
	f.awaitDrop(t)

	eventually.Never(t, func() bool { return f.drops.Load() > 1 }, 300*time.Millisecond, 20*time.Millisecond)
	require.EqualValues(t, 1, f.drops.Load())
	require.NoError(t, f.session.Close())
	require.EqualValues(t, 1, f.drops.Load())
}

func TestSession_AdeliberateCloseDoesNotCallOnDropAndIsRepeatable(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	_, err := f.session.Up(t.Context())
	require.NoError(t, err)

	require.NoError(t, f.session.Close())
	require.NoError(t, f.session.Close())

	eventually.Never(t, func() bool { return f.drops.Load() > 0 }, 300*time.Millisecond, 20*time.Millisecond)
	_, err = f.session.Up(t.Context())
	require.ErrorIs(t, err, sshtunnel.ErrSessionClosed)
	eventually.Until(t, func() bool { return f.server.connectionCount() == 0 }, 5*time.Second, 20*time.Millisecond)
}

func TestSession_OnDropMayCallUpAgain(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	first, err := f.session.Up(t.Context())
	require.NoError(t, err)
	back := make(chan string, 1)
	f.session.OnDrop(func() {
		address, err := f.session.Up(context.Background())
		if err != nil {
			address = err.Error()
		}
		back <- address
	})

	f.server.dropConnections()

	select {
	case second := <-back:
		require.Equal(t, hostPort(t, first), hostPort(t, second))
	case <-time.After(10 * time.Second):
		t.Fatal("Up from inside OnDrop did not return")
	}
}

func TestSession_ASecondDropAfterTheRedialIsReportedToo(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	for range 2 {
		_, err := f.session.Up(t.Context())
		require.NoError(t, err)
		f.server.dropConnections()
		f.awaitDrop(t)
	}
	require.EqualValues(t, 2, f.drops.Load())
}

func TestSession_UpKeepsTheSentinelsAndLeavesNoConnectionBehind(t *testing.T) {
	t.Run("a cancelled sign-in", func(t *testing.T) {
		session := sshtunnel.NewSession(func(context.Context) (*sshtunnel.Client, error) { return nil, domain.ErrUserCancelled }, 0)
		t.Cleanup(func() { _ = session.Close() })
		_, err := session.Up(t.Context())
		require.ErrorIs(t, err, domain.ErrUserCancelled)
	})
	t.Run("an engine that is not running", func(t *testing.T) {
		server := startServerWith(t, answering("no engine is running\n", 1))
		session := sshtunnel.NewSession(func(ctx context.Context) (*sshtunnel.Client, error) {
			return sshtunnel.Dial(ctx, server.addr, "alex", newKeySigner(t, server.clientEC, nil), newMemoryHosts(nil))
		}, 0)
		t.Cleanup(func() { _ = session.Close() })
		_, err := session.Up(t.Context())
		require.ErrorIs(t, err, domain.ErrEngineNotRunning)
		eventually.Until(t, func() bool { return server.connectionCount() == 0 }, 5*time.Second, 20*time.Millisecond)
	})
	t.Run("a refused key", func(t *testing.T) {
		session := sshtunnel.NewSession(func(context.Context) (*sshtunnel.Client, error) {
			return nil, fmt.Errorf("host: %w", domain.ErrKeyNotAuthorized)
		}, 0)
		t.Cleanup(func() { _ = session.Close() })
		_, err := session.Up(t.Context())
		require.ErrorIs(t, err, domain.ErrKeyNotAuthorized)
	})
	t.Run("a failed Up can be tried again", func(t *testing.T) {
		engine := httptest.NewServer(http.NotFoundHandler())
		t.Cleanup(engine.Close)
		server := startServerWith(t, engineAnswer(portOf(t, engine)))
		var attempts atomic.Int64
		session := sshtunnel.NewSession(func(ctx context.Context) (*sshtunnel.Client, error) {
			if attempts.Add(1) == 1 {
				return nil, domain.ErrHostKeyChanged
			}
			return sshtunnel.Dial(ctx, server.addr, "alex", newKeySigner(t, server.clientEC, nil), newMemoryHosts(nil))
		}, 0)
		t.Cleanup(func() { _ = session.Close() })
		_, err := session.Up(t.Context())
		require.ErrorIs(t, err, domain.ErrHostKeyChanged)
		_, err = session.Up(t.Context())
		require.NoError(t, err)
	})
}

func TestSession_CloseEndsAnUpThatIsStillWaitingForTheOwner(t *testing.T) {
	started := make(chan struct{})
	session := sshtunnel.NewSession(func(ctx context.Context) (*sshtunnel.Client, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}, 0)
	result := make(chan error, 1)
	go func() {
		_, err := session.Up(context.Background())
		result <- err
	}()
	<-started

	require.NoError(t, session.Close())

	select {
	case err := <-result:
		require.ErrorIs(t, err, sshtunnel.ErrSessionClosed)
	case <-time.After(5 * time.Second):
		t.Fatal("Up did not end after Close")
	}
}

func TestSession_TwoSavedHostsGetTheirOwnPorts(t *testing.T) {
	first := newSessionFixture(t, http.NotFoundHandler())
	second := newSessionFixture(t, http.NotFoundHandler())

	a, err := first.session.Up(t.Context())
	require.NoError(t, err)
	b, err := second.session.Up(t.Context())
	require.NoError(t, err)

	require.NotEqual(t, hostPort(t, a), hostPort(t, b))
}

func TestSession_CloseLeavesNoGoroutinesBehind(t *testing.T) {
	f := newSessionFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }))
	baseline := runtime.NumGoroutine()

	address, err := f.session.Up(t.Context())
	require.NoError(t, err)
	response, err := f.http.Get(strings.SplitN(address, "#", 2)[0])
	require.NoError(t, err)
	_ = response.Body.Close()
	f.http.Transport.(*http.Transport).CloseIdleConnections()
	require.NoError(t, f.session.Close())

	pollUntil(t, func() bool { return runtime.NumGoroutine() <= baseline }, 5*time.Second)
}

func TestSession_WhileTheTunnelIsDownThePortStaysBoundAndAnswersUnavailable(t *testing.T) {
	f := newSessionFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("engine")) }))
	first, err := f.session.Up(t.Context())
	require.NoError(t, err)
	status, body := f.getStatus(t, first)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "engine", body)

	f.server.dropConnections()
	f.awaitDrop(t)

	_, listenErr := net.Listen("tcp", hostPort(t, first))
	require.Error(t, listenErr)
	status, body = f.getStatus(t, first)
	require.Equal(t, http.StatusServiceUnavailable, status)
	require.Contains(t, body, "The connection to your Mac dropped. Reconnecting asks you to confirm it's you.")
	require.NotContains(t, body, "engine")
	require.NotContains(t, body, secretToken)

	second, err := f.session.Up(t.Context())
	require.NoError(t, err)
	require.Equal(t, hostPort(t, first), hostPort(t, second))
	status, body = f.getStatus(t, second)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "engine", body)
}

func TestSession_CloseReleasesThePort(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	address, err := f.session.Up(t.Context())
	require.NoError(t, err)

	require.NoError(t, f.session.Close())

	listener, err := net.Listen("tcp", hostPort(t, address))
	require.NoError(t, err)
	_ = listener.Close()
}

func TestSession_APortInUseIsReportedBeforeTheMacIsAskedForAFingerprint(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = taken.Close() })
	var opened atomic.Int64
	session := sshtunnel.NewSession(func(context.Context) (*sshtunnel.Client, error) {
		opened.Add(1)
		return nil, domain.ErrUserCancelled
	}, taken.Addr().(*net.TCPAddr).Port)
	t.Cleanup(func() { _ = session.Close() })

	_, err = session.Up(t.Context())

	require.ErrorContains(t, err, "on this phone is already in use")
	require.Zero(t, opened.Load())
}

func TestSession_AnUpThatWaitsForItsTurnHonoursItsOwnContext(t *testing.T) {
	started := make(chan struct{})
	session := sshtunnel.NewSession(func(ctx context.Context) (*sshtunnel.Client, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}, 0)
	first := make(chan error, 1)
	go func() {
		_, err := session.Up(context.Background())
		first <- err
	}()
	<-started
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	_, err := session.Up(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NoError(t, session.Close())
	require.ErrorIs(t, <-first, sshtunnel.ErrSessionClosed)
}

func TestSession_ASecondUpReadsTheEngineAddressAgainAndKeepsTheProxy(t *testing.T) {
	f := newSessionFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("old engine")) }))
	first, err := f.session.Up(t.Context())
	require.NoError(t, err)
	restarted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("new engine")) }))
	t.Cleanup(restarted.Close)
	newToken := "tok-RESTARTED_1a2b"
	f.token.Store(&newToken)
	f.port.Store(int64(portOf(t, restarted)))

	second, err := f.session.Up(t.Context())

	require.NoError(t, err)
	require.EqualValues(t, 1, f.dials.Load())
	require.Equal(t, hostPort(t, first), hostPort(t, second))
	require.True(t, strings.HasSuffix(second, "#t="+newToken))
	require.NotContains(t, second, secretToken)
	status, body := f.getStatus(t, second)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "new engine", body)
	require.EqualValues(t, 0, f.drops.Load())
}

func TestSession_ASecondUpWhenNoEngineRunsSaysSoAndKeepsTheTunnelUp(t *testing.T) {
	f := newSessionFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("engine")) }))
	first, err := f.session.Up(t.Context())
	require.NoError(t, err)
	f.noOne.Store(true)

	_, err = f.session.Up(t.Context())

	require.ErrorIs(t, err, domain.ErrEngineNotRunning)
	require.EqualValues(t, 1, f.server.connectionCount())
	eventually.Never(t, func() bool { return f.drops.Load() > 0 }, 300*time.Millisecond, 20*time.Millisecond)
	f.noOne.Store(false)
	again, err := f.session.Up(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 1, f.dials.Load())
	require.Equal(t, first, again)
}

func TestSession_ASecondUpOnATunnelTheMacSideKilledRedialsInTheSameCall(t *testing.T) {
	f := newSessionFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("engine")) }))
	first, err := f.session.Up(t.Context())
	require.NoError(t, err)
	f.server.dropConnections()

	second, err := f.session.Up(t.Context())

	require.NoError(t, err)
	require.EqualValues(t, 2, f.dials.Load())
	require.Equal(t, hostPort(t, first), hostPort(t, second))
	status, body := f.getStatus(t, second)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "engine", body)
}

func TestSession_ASecondUpWhoseLinkGoesSilentHonoursItsContext(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	_, err := f.session.Up(t.Context())
	require.NoError(t, err)
	hold := make(chan struct{})
	f.hold.Store(&hold)
	t.Cleanup(func() { close(hold) })
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	started := time.Now()

	_, err = f.session.Up(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(started), 3*time.Second)
	require.EqualValues(t, 1, f.dials.Load())
}

func TestSession_CloseEndsASecondUpThatIsStillAskingTheMac(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	_, err := f.session.Up(t.Context())
	require.NoError(t, err)
	hold := make(chan struct{})
	f.hold.Store(&hold)
	t.Cleanup(func() { close(hold) })
	result := make(chan error, 1)
	go func() {
		_, err := f.session.Up(context.Background())
		result <- err
	}()
	<-f.entered

	require.NoError(t, f.session.Close())

	select {
	case err := <-result:
		require.ErrorIs(t, err, sshtunnel.ErrSessionClosed)
	case <-time.After(3 * time.Second):
		t.Fatal("Up did not end after Close")
	}
}

func TestSession_AFreshUpOnAHealthyTunnelFiresNoOnDrop(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	for range 3 {
		_, err := f.session.Up(t.Context())
		require.NoError(t, err)
	}

	eventually.Never(t, func() bool { return f.drops.Load() > 0 }, 300*time.Millisecond, 20*time.Millisecond)
	require.EqualValues(t, 1, f.dials.Load())
}

func TestSession_ASecondUpOnALinkThatCannotRunOpenRedialsWithoutOnDrop(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("engine")) }))
	t.Cleanup(engine.Close)
	var broken atomic.Bool
	server := startServerWith(t, serverOptions{exec: func(string) (string, uint32) {
		if broken.CompareAndSwap(true, false) {
			return "", noExitStatus
		}
		return fmt.Sprintf("http://127.0.0.1:%d/#t=%s\n", portOf(t, engine), secretToken), 0
	}})
	known := newMemoryHosts(nil)
	var dials, drops atomic.Int64
	session := sshtunnel.NewSession(func(ctx context.Context) (*sshtunnel.Client, error) {
		dials.Add(1)
		return sshtunnel.Dial(ctx, server.addr, "alex", newKeySigner(t, server.clientEC, nil), known)
	}, 0)
	session.OnDrop(func() { drops.Add(1) })
	t.Cleanup(func() { _ = session.Close() })
	first, err := session.Up(t.Context())
	require.NoError(t, err)
	broken.Store(true)

	second, err := session.Up(t.Context())

	require.NoError(t, err)
	require.EqualValues(t, 2, dials.Load())
	require.Equal(t, hostPort(t, first), hostPort(t, second))
	pollUntil(t, func() bool { return server.connectionCount() == 1 }, 3*time.Second)
	eventually.Never(t, func() bool { return drops.Load() > 0 }, 300*time.Millisecond, 20*time.Millisecond)
}

func TestSession_ASecondUpWithAnAnswerItCannotReadKeepsTheHealthyTunnel(t *testing.T) {
	f := newSessionFixture(t, http.NotFoundHandler())
	first, err := f.session.Up(t.Context())
	require.NoError(t, err)
	garbled := "not a token!"
	f.token.Store(&garbled)

	_, err = f.session.Up(t.Context())

	require.Error(t, err)
	require.EqualValues(t, 1, f.dials.Load())
	require.EqualValues(t, 1, f.server.connectionCount())
	eventually.Never(t, func() bool { return f.drops.Load() > 0 }, 300*time.Millisecond, 20*time.Millisecond)
	f.token.Store(new(secretToken))
	again, err := f.session.Up(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 1, f.dials.Load())
	require.Equal(t, first, again)
}
