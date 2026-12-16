package sshtunnel_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/sshtunnel"
)

var liveStreamDuration = 10 * time.Second

type proxyFixture struct {
	server *testServer
	client *sshtunnel.Client
	engine *httptest.Server
	proxy  *sshtunnel.Proxy
	http   *http.Client
	base   string
}

func portOf(t *testing.T, server *httptest.Server) int {
	t.Helper()
	return server.Listener.Addr().(*net.TCPAddr).Port
}

func engineAnswer(port int) serverOptions {
	return answering(fmt.Sprintf("http://127.0.0.1:%d/#t=%s\n", port, secretToken), 0)
}

func newProxyFixture(t *testing.T, handler http.Handler) *proxyFixture {
	t.Helper()
	engine := httptest.NewServer(handler)
	t.Cleanup(engine.Close)
	server := startServerWith(t, engineAnswer(portOf(t, engine)))
	client := dialTo(t, server)
	address, err := client.EngineAddress(t.Context())
	require.NoError(t, err)
	proxy, err := client.Proxy(0, address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = proxy.Close() })
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)
	return &proxyFixture{
		server: server, client: client, engine: engine, proxy: proxy,
		http: &http.Client{Transport: transport},
		base: "http://127.0.0.1:" + strconv.Itoa(proxy.Port()),
	}
}

func (f *proxyFixture) get(t *testing.T, ctx context.Context, path string, header map[string]string) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, f.base+path, nil)
	require.NoError(t, err)
	for key, value := range header {
		if key == "Host" {
			request.Host = value
			continue
		}
		request.Header.Set(key, value)
	}
	response, err := f.http.Do(request)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

type seenRequest struct{ host, origin, referer, uri string }

func TestProxy_RewritesHostOriginAndReferer(t *testing.T) {
	seen := make(chan seenRequest, 4)
	fixture := newProxyFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- seenRequest{r.Host, r.Header.Get("Origin"), r.Header.Get("Referer"), r.RequestURI}
	}))
	enginePort := portOf(t, fixture.engine)
	engineHost := "127.0.0.1:" + strconv.Itoa(enginePort)
	proxyHost := "127.0.0.1:" + strconv.Itoa(fixture.proxy.Port())

	response := fixture.get(t, t.Context(), "/page?x=1", map[string]string{
		"Origin":  "http://" + proxyHost,
		"Referer": "http://" + proxyHost + "/from?y=2",
	})

	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, seenRequest{engineHost, "http://" + engineHost, "http://" + engineHost + "/from?y=2", "/page?x=1"}, <-seen)

	fixture.get(t, t.Context(), "/plain", nil)
	require.Equal(t, seenRequest{engineHost, "", "", "/plain"}, <-seen)

	localhost := "localhost:" + strconv.Itoa(fixture.proxy.Port())
	fixture.get(t, t.Context(), "/named", map[string]string{"Host": localhost, "Origin": "http://" + localhost})
	require.Equal(t, seenRequest{engineHost, "http://" + engineHost, "", "/named"}, <-seen)

	fixture.get(t, t.Context(), "/elsewhere", map[string]string{"Referer": "http://127.0.0.1:" + strconv.Itoa(fixture.proxy.Port()) + "9/x"})
	require.Equal(t, seenRequest{engineHost, "", "", "/elsewhere"}, <-seen)
}

func TestProxy_PassesAServerSentEventStreamWithoutBuffering(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	next := make(chan struct{})
	fixture := newProxyFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		for i := 1; i <= 5; i++ {
			_, _ = fmt.Fprintf(w, "id: %d\ndata: event %d\n\n", i, i)
			flusher.Flush()
			select {
			case <-next:
			case <-r.Context().Done():
				return
			}
		}
	}))

	response := fixture.get(t, ctx, "/events", nil)
	reader := bufio.NewReader(response.Body)
	for i := 1; i <= 5; i++ {
		received := make(chan string, 1)
		go func() {
			var block strings.Builder
			for {
				line, err := reader.ReadString('\n')
				if err != nil {
					received <- "read failed: " + err.Error()
					return
				}
				block.WriteString(line)
				if line == "\n" {
					received <- block.String()
					return
				}
			}
		}()
		select {
		case block := <-received:
			require.Equal(t, fmt.Sprintf("id: %d\ndata: event %d\n\n", i, i), block)
		case <-time.After(time.Second):
			t.Fatalf("event %d did not arrive within a second while the connection stayed open", i)
		}
		next <- struct{}{}
	}
}

func TestProxy_ThirtyParallelReadsAndAStreamForTenSecondsLoseNothing(t *testing.T) {
	duration := liveStreamDuration
	if testing.Short() {
		duration = 2 * time.Second
	}
	const tick = 50 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), duration+30*time.Second)
	defer cancel()
	fixture := newProxyFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stream":
			flusher := w.(http.Flusher)
			ticker := time.NewTicker(tick)
			defer ticker.Stop()
			end := time.After(duration)
			sent := 0
			for {
				select {
				case <-ticker.C:
					sent++
					_, _ = fmt.Fprintf(w, "%d\n", sent)
					flusher.Flush()
				case <-end:
					_, _ = fmt.Fprintf(w, "end %d\n", sent)
					return
				case <-r.Context().Done():
					return
				}
			}
		case "/read":
			k, _ := strconv.Atoi(r.URL.Query().Get("k"))
			_, _ = w.Write(bytes.Repeat([]byte{byte('a' + k%26)}, 8192))
		}
	}))
	fixture.http.Transport.(*http.Transport).MaxIdleConnsPerHost = 40

	var reads, bad atomic.Int64
	var workers sync.WaitGroup
	finish := time.Now().Add(duration)
	for k := range 30 {
		workers.Go(func() {
			for time.Now().Before(finish) {
				request, err := http.NewRequestWithContext(ctx, http.MethodGet, fixture.base+"/read?k="+strconv.Itoa(k), nil)
				if err != nil {
					bad.Add(1)
					return
				}
				response, err := fixture.http.Do(request)
				if err != nil {
					bad.Add(1)
					return
				}
				body, err := io.ReadAll(response.Body)
				_ = response.Body.Close()
				if err != nil || !bytes.Equal(body, bytes.Repeat([]byte{byte('a' + k%26)}, 8192)) {
					bad.Add(1)
					return
				}
				reads.Add(1)
			}
		})
	}

	response := fixture.get(t, ctx, "/stream", nil)
	scanner := bufio.NewScanner(response.Body)
	last := 0
	var ended string
	for scanner.Scan() {
		line := scanner.Text()
		if rest, ok := strings.CutPrefix(line, "end "); ok {
			ended = rest
			break
		}
		n, err := strconv.Atoi(line)
		require.NoError(t, err)
		require.Equal(t, last+1, n, "the stream skipped or repeated an event")
		last = n
	}
	workers.Wait()

	require.Equal(t, strconv.Itoa(last), ended, "the stream ended before the engine's last event")
	require.Greater(t, last, int(duration/tick)/2)
	require.Zero(t, bad.Load())
	require.GreaterOrEqual(t, reads.Load(), int64(30))
}

func TestProxy_RefusesAnythingButTheEnginePort(t *testing.T) {
	var hits atomic.Int64
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(other.Close)
	fixture := newProxyFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	proxyAddress := "127.0.0.1:" + strconv.Itoa(fixture.proxy.Port())
	otherHost := "127.0.0.1:" + strconv.Itoa(portOf(t, other))

	raw := func(request string) string {
		conn, err := net.Dial("tcp", proxyAddress)
		require.NoError(t, err)
		defer conn.Close()
		require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
		_, err = conn.Write([]byte(request))
		require.NoError(t, err)
		answer, _ := io.ReadAll(conn)
		return string(answer)
	}

	for name, request := range map[string]string{
		"another port as the host":    "GET / HTTP/1.1\r\nHost: " + otherHost + "\r\nConnection: close\r\n\r\n",
		"a name that rebinds":         "GET / HTTP/1.1\r\nHost: evil.example:" + strconv.Itoa(fixture.proxy.Port()) + "\r\nConnection: close\r\n\r\n",
		"no port":                     "GET / HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n",
		"an absolute target":          "GET http://" + otherHost + "/ HTTP/1.1\r\nHost: " + proxyAddress + "\r\nConnection: close\r\n\r\n",
		"a foreign origin":            "GET / HTTP/1.1\r\nHost: " + proxyAddress + "\r\nOrigin: https://evil.example\r\nConnection: close\r\n\r\n",
		"an origin on another port":   "GET / HTTP/1.1\r\nHost: " + proxyAddress + "\r\nOrigin: http://" + otherHost + "\r\nConnection: close\r\n\r\n",
		"an opaque origin":            "GET / HTTP/1.1\r\nHost: " + proxyAddress + "\r\nOrigin: null\r\nConnection: close\r\n\r\n",
		"an origin that only matches": "GET / HTTP/1.1\r\nHost: " + proxyAddress + "\r\nOrigin: http://" + proxyAddress + "9\r\nConnection: close\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			answer := raw(request)
			require.Contains(t, answer, "403 Forbidden")
			require.NotContains(t, answer, secretToken)
		})
	}
	require.Zero(t, hits.Load(), "a refused request reached a server")

	require.Contains(t, raw("GET / HTTP/1.1\r\nHost: "+proxyAddress+"\r\nConnection: close\r\n\r\n"), "200 OK")
	require.EqualValues(t, 1, hits.Load())
}

func TestProxy_NeverDialsAnythingButTheEnginePort(t *testing.T) {
	fixture := newProxyFixture(t, http.NotFoundHandler())
	engineHost := "127.0.0.1:" + strconv.Itoa(portOf(t, fixture.engine))

	for _, host := range []string{"10.0.0.5:80", "example.com", "127.0.0.1:22", "localhost"} {
		response := fixture.get(t, t.Context(), "/", map[string]string{"Host": host})
		require.Equal(t, http.StatusForbidden, response.StatusCode, host)
	}
	require.Equal(t, http.StatusNotFound, fixture.get(t, t.Context(), "/x", nil).StatusCode)
	require.Equal(t, http.StatusNotFound, fixture.get(t, t.Context(), "/y", map[string]string{"Origin": fixture.base}).StatusCode)

	targets := fixture.server.forwarded()
	require.NotEmpty(t, targets)
	for _, target := range targets {
		require.Equal(t, engineHost, target)
	}
}

func TestProxy_AnEngineThatIsGoneAnswersBadGatewayWithoutDetails(t *testing.T) {
	fixture := newProxyFixture(t, http.NotFoundHandler())
	fixture.engine.Close()

	response := fixture.get(t, t.Context(), "/", nil)
	body, err := io.ReadAll(response.Body)

	require.NoError(t, err)
	require.Equal(t, http.StatusBadGateway, response.StatusCode)
	require.NotContains(t, string(body), "127.0.0.1")
	require.NotContains(t, string(body), secretToken)
}

func TestProxy_URLCarriesTheTokenAndNothingElseDoes(t *testing.T) {
	fixture := newProxyFixture(t, http.NotFoundHandler())
	port := strconv.Itoa(fixture.proxy.Port())

	require.Equal(t, "http://127.0.0.1:"+port+"/#t="+secretToken, fixture.proxy.URL("/"))
	require.Equal(t, "http://127.0.0.1:"+port+"/x/y?z=1#t="+secretToken, fixture.proxy.URL("x/y?z=1#drop"))
	for _, shown := range []string{
		fmt.Sprint(fixture.proxy), fmt.Sprintf("%v", fixture.proxy), fmt.Sprintf("%+v", fixture.proxy),
		fmt.Sprintf("%#v", fixture.proxy), fixture.proxy.String(),
	} {
		require.NotContains(t, shown, secretToken)
	}
}

func TestProxy_ReportsABusyPortInAPlainSentence(t *testing.T) {
	fixture := newProxyFixture(t, http.NotFoundHandler())
	address, err := fixture.client.EngineAddress(t.Context())
	require.NoError(t, err)

	_, err = fixture.client.Proxy(fixture.proxy.Port(), address)

	require.ErrorContains(t, err, "Port "+strconv.Itoa(fixture.proxy.Port())+" on this phone is already in use")
	require.NotContains(t, err.Error(), secretToken)
}

func TestProxy_CloseReleasesThePortEndsStreamsAndMayBeRepeated(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	fixture := newProxyFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	response := fixture.get(t, ctx, "/hang", nil)
	port := fixture.proxy.Port()

	require.NoError(t, fixture.proxy.Close())
	require.NoError(t, fixture.proxy.Close())

	_, err := io.ReadAll(response.Body)
	require.Error(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	require.NoError(t, err)
	_ = listener.Close()
}
