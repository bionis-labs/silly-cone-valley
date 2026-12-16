package sshtunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	loopback          = "127.0.0.1"
	engineDialTimeout = 10 * time.Second
	headerTimeout     = 10 * time.Second
	idleConnTimeout   = 60 * time.Second
	idleConnsPerHost  = 32
	refusedText       = "This address answers only to the page this app opened, so the request was not sent to the Mac.\n"
	engineSilentText  = "The engine on the Mac did not answer through the tunnel.\n"
	droppedText       = "The connection to your Mac dropped. Reconnecting asks you to confirm it's you.\n"
)

type portInUseError struct{ port int }

func (e *portInUseError) Error() string {
	return fmt.Sprintf("Port %d on this phone is already in use, so the page cannot be shown. Close whatever else uses it and try again.", e.port)
}

type upstream struct {
	engineHost   string
	engineOrigin string
	token        Secret
	transport    *http.Transport
	reverse      *httputil.ReverseProxy
}

type Proxy struct {
	port     int
	ownHosts []string
	current  atomic.Pointer[upstream]
	server   *http.Server
	served   chan struct{}
}

func newProxy(listen int) (*Proxy, error) {
	if listen < 0 || listen > maxPort {
		return nil, &domain.ValidationError{Field: "listen", Reason: "the port must be between 0 and 65535"}
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(loopback, strconv.Itoa(listen)))
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, &portInUseError{port: listen}
	}
	if err != nil {
		return nil, fmt.Errorf("could not open port %d on this phone: %w", listen, err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	p := &Proxy{
		port:     port,
		ownHosts: []string{net.JoinHostPort(loopback, strconv.Itoa(port)), net.JoinHostPort("localhost", strconv.Itoa(port))},
		served:   make(chan struct{}),
	}
	p.server = &http.Server{Handler: p.guard(http.HandlerFunc(p.forward)), ReadHeaderTimeout: headerTimeout, ErrorLog: log.New(io.Discard, "", 0)}
	go func() {
		defer close(p.served)
		_ = p.server.Serve(listener)
	}()
	return p, nil
}

func (p *Proxy) attach(c *Client, engine EngineAddress) {
	engineHost := net.JoinHostPort(loopback, strconv.Itoa(engine.Port))
	u := &upstream{
		engineHost:   engineHost,
		engineOrigin: "http://" + engineHost,
		token:        engine.Token,
		transport: &http.Transport{
			DialContext:         c.dialEngine(engineHost),
			DisableCompression:  true,
			MaxIdleConnsPerHost: idleConnsPerHost,
			IdleConnTimeout:     idleConnTimeout,
		},
	}
	u.reverse = &httputil.ReverseProxy{
		Rewrite:       func(pr *httputil.ProxyRequest) { p.rewrite(u, pr) },
		FlushInterval: -1,
		Transport:     u.transport,
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, engineSilentText, http.StatusBadGateway)
		},
	}
	p.swap(u)
}

func (p *Proxy) detach() { p.swap(nil) }

func (p *Proxy) swap(next *upstream) {
	if old := p.current.Swap(next); old != nil {
		old.transport.CloseIdleConnections()
	}
}

func (p *Proxy) forward(w http.ResponseWriter, r *http.Request) {
	u := p.current.Load()
	if u == nil {
		http.Error(w, droppedText, http.StatusServiceUnavailable)
		return
	}
	u.reverse.ServeHTTP(w, r)
}

func (c *Client) dialEngine(target string) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, engineDialTimeout)
		defer cancel()
		return c.client.DialContext(ctx, "tcp", target)
	}
}

func (p *Proxy) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !p.isOwnHost(r.Host) {
			http.Error(w, refusedText, http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !p.isOwnHost(strings.TrimPrefix(origin, "http://")) {
			http.Error(w, refusedText, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (p *Proxy) isOwnHost(host string) bool {
	return host != "" && (host == p.ownHosts[0] || host == p.ownHosts[1])
}

func (p *Proxy) rewrite(u *upstream, pr *httputil.ProxyRequest) {
	pr.SetURL(&url.URL{Scheme: "http", Host: u.engineHost})
	pr.Out.Host = u.engineHost
	if pr.In.Header.Get("Origin") != "" {
		pr.Out.Header.Set("Origin", u.engineOrigin)
	}
	if referer := pr.In.Header.Get("Referer"); referer != "" {
		if rest, ok := p.afterOwnOrigin(referer); ok {
			pr.Out.Header.Set("Referer", u.engineOrigin+rest)
		} else {
			pr.Out.Header.Del("Referer")
		}
	}
}

func (p *Proxy) afterOwnOrigin(referer string) (string, bool) {
	for _, host := range p.ownHosts {
		rest, ok := strings.CutPrefix(referer, "http://"+host)
		if ok && (rest == "" || strings.ContainsRune("/?#", rune(rest[0]))) {
			return rest, true
		}
	}
	return "", false
}

func (p *Proxy) Port() int { return p.port }

func (p *Proxy) URL(path string) string {
	path, _, _ = strings.Cut(path, "#")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	address := fmt.Sprintf("http://%s:%d%s", loopback, p.port, path)
	if u := p.current.Load(); u != nil {
		address += "#t=" + u.token.Reveal()
	}
	return address
}

func (p *Proxy) Close() error {
	err := p.server.Close()
	p.detach()
	<-p.served
	return err
}

func (p *Proxy) String() string { return fmt.Sprintf("proxy on %s:%d", loopback, p.port) }

func (p *Proxy) GoString() string { return p.String() }
