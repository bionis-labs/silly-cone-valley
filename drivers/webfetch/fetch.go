package webfetch

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	MaxRedirects    = 5
	MaxBodyBytes    = 2 << 20
	CallTimeout     = 30 * time.Second
	DownloadTimeout = 2 * time.Minute
	maxHeaderBytes  = 64 << 10
	userAgent       = "scv-research/1"
	accept          = "text/html, text/plain;q=0.9, text/markdown;q=0.9, application/json;q=0.5, */*;q=0.1"
)

type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

type Network struct {
	Resolver Resolver
	Dial     func(ctx context.Context, network, address string) (net.Conn, error)
	Roots    *x509.CertPool
}

type Fetcher struct {
	client   *http.Client
	resolver Resolver
	dial     func(ctx context.Context, network, address string) (net.Conn, error)
}

func New(network Network) *Fetcher {
	f := &Fetcher{resolver: network.Resolver, dial: network.Dial}
	if f.resolver == nil {
		f.resolver = net.DefaultResolver
	}
	if f.dial == nil {
		f.dial = (&net.Dialer{}).DialContext
	}
	transport := &http.Transport{
		DialContext:            f.dialChecked,
		TLSClientConfig:        &tls.Config{RootCAs: network.Roots, MinVersion: tls.VersionTLS12},
		MaxResponseHeaderBytes: maxHeaderBytes,
		DisableKeepAlives:      true,
	}
	f.client = &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return f
}

func (f *Fetcher) Fetch(ctx context.Context, address domain.WebAddress) (domain.WebPage, error) {
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	resp, final, err := f.follow(ctx, address, accept, nil)
	if err != nil {
		return domain.WebPage{}, plain(err)
	}
	page, err := read(ctx, resp, final)
	if err != nil {
		return domain.WebPage{}, plain(err)
	}
	return page, nil
}

func (f *Fetcher) follow(ctx context.Context, address domain.WebAddress, accepts string, hosts []string) (*http.Response, domain.WebAddress, error) {
	current := address
	for hop := 0; ; hop++ {
		resp, err := f.get(ctx, current, accepts)
		if err != nil {
			return nil, "", err
		}
		location := resp.Header.Get("Location")
		if !redirects(resp.StatusCode) || location == "" {
			return resp, current, nil
		}
		resp.Body.Close()
		if hop == MaxRedirects {
			return nil, "", refused("the page redirected more than %d times", MaxRedirects)
		}
		if current, err = nextHop(current, location); err != nil {
			return nil, "", refused("redirect %d %v", hop+1, err)
		}
		if hosts != nil && !slices.Contains(hosts, current.Host()) {
			return nil, "", refused("redirect %d led to %s, which is not one of the hosts this fetch may use", hop+1, current.Host())
		}
	}
}

func (f *Fetcher) get(ctx context.Context, address domain.WebAddress, accepts string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accepts)
	return f.client.Do(req)
}

func redirects(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func nextHop(from domain.WebAddress, location string) (domain.WebAddress, error) {
	base, err := url.Parse(from.String())
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(location)
	if err != nil {
		return "", errors.New("led to an address that cannot be read")
	}
	next, err := domain.ParseWebAddress(base.ResolveReference(ref).String())
	if err != nil {
		return "", fmt.Errorf("led to an address the engine refuses: %w", err)
	}
	return next, nil
}

func (f *Fetcher) Download(ctx context.Context, address domain.WebAddress, limit int, hosts []string) (domain.WebDownload, error) {
	ctx, cancel := context.WithTimeout(ctx, DownloadTimeout)
	defer cancel()
	if !slices.Contains(hosts, address.Host()) {
		return domain.WebDownload{}, plain(refused("%s is not one of the hosts this fetch may use", address.Host()))
	}
	resp, final, err := f.follow(ctx, address, "application/gzip, application/x-gzip, */*;q=0.1", hosts)
	if err != nil {
		return domain.WebDownload{}, plain(err)
	}
	defer resp.Body.Close()
	out := domain.WebDownload{Final: final, Status: resp.StatusCode}
	if !domain.OpensPage(resp.StatusCode) {
		return out, nil
	}
	if resp.ContentLength > int64(limit) {
		return domain.WebDownload{}, plain(refused("the download is larger than %d bytes", limit))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err := cmp.Or(err, ctx.Err()); err != nil {
		return domain.WebDownload{}, plain(err)
	}
	if len(body) > limit {
		return domain.WebDownload{}, plain(refused("the download is larger than %d bytes", limit))
	}
	out.Data = body
	return out, nil
}

func read(ctx context.Context, resp *http.Response, final domain.WebAddress) (domain.WebPage, error) {
	defer resp.Body.Close()
	page := domain.WebPage{Final: final, Status: resp.StatusCode}
	if !domain.OpensPage(resp.StatusCode) {
		return page, nil
	}
	kind, ok := kindOf(resp.Header.Get("Content-Type"))
	if !ok {
		return domain.WebPage{}, refused("the page is not text: only text, HTML, JSON and XML pages are read")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err := cmp.Or(err, ctx.Err()); err != nil {
		return domain.WebPage{}, err
	}
	if len(body) > MaxBodyBytes {
		return domain.WebPage{}, refused("the page is larger than %d bytes", MaxBodyBytes)
	}
	page.Bytes, page.Text = len(body), textOf(kind, body)
	return page, nil
}

func plain(err error) error {
	if r, ok := errors.AsType[refusal](err); ok {
		return r
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return refused("the page took too long: the engine waits at most %s for a fetch", CallTimeout)
	case errors.Is(err, context.Canceled):
		return refused("the fetch was cancelled")
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return refused("the certificate of the site could not be verified")
	}
	return refused("the site did not answer with a readable HTTPS response")
}
