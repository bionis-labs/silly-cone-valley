package webfetch

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"
)

const (
	httpsPort      = 443
	AddressTimeout = 10 * time.Second
)

type refusal string

func (r refusal) Error() string { return string(r) }

func refused(format string, args ...any) error { return refusal(fmt.Sprintf(format, args...)) }

var (
	globalUnicast = netip.MustParsePrefix("2000::/3")
	refusedRanges = []struct {
		prefix netip.Prefix
		what   string
	}{
		{netip.MustParsePrefix("100.64.0.0/10"), "a shared address (carrier-grade NAT)"},
		{netip.MustParsePrefix("0.0.0.0/8"), "an address of this network"},
		{netip.MustParsePrefix("240.0.0.0/4"), "a reserved address"},
		{netip.MustParsePrefix("198.18.0.0/15"), "a benchmarking address, which fake-IP proxies hand out"},
		{netip.MustParsePrefix("192.0.0.0/24"), "an IETF protocol address"},
		{netip.MustParsePrefix("192.0.2.0/24"), "a documentation address (TEST-NET-1)"},
		{netip.MustParsePrefix("198.51.100.0/24"), "a documentation address (TEST-NET-2)"},
		{netip.MustParsePrefix("203.0.113.0/24"), "a documentation address (TEST-NET-3)"},
		{netip.MustParsePrefix("192.88.99.0/24"), "a 6to4 relay address"},
		{netip.MustParsePrefix("64:ff9b::/96"), "a NAT64 address, which maps to IPv4"},
		{netip.MustParsePrefix("64:ff9b:1::/48"), "a NAT64 address, which maps to IPv4"},
		{netip.MustParsePrefix("::ffff:0:0:0/96"), "an IPv4-translated IPv6 address"},
		{netip.MustParsePrefix("::/96"), "an IPv4-compatible IPv6 address"},
		{netip.MustParsePrefix("100::/64"), "a discard address"},
		{netip.MustParsePrefix("fec0::/10"), "a site-local address"},
		{netip.MustParsePrefix("2002::/16"), "a 6to4 address, which carries an IPv4 address"},
		{netip.MustParsePrefix("2001::/32"), "a Teredo address, which carries an IPv4 address"},
		{netip.MustParsePrefix("2001:db8::/32"), "a documentation address"},
	}
)

func addressClass(ip netip.Addr) string {
	switch {
	case ip.Is4In6():
		return "an IPv4-mapped IPv6 address"
	case ip.IsLoopback():
		return "a loopback address"
	case ip.IsPrivate():
		return "a private address"
	case ip.IsLinkLocalUnicast():
		return "a link-local address (the cloud metadata address 169.254.169.254 is one)"
	case ip.IsUnspecified():
		return "the unspecified address"
	case ip.IsMulticast():
		return "a multicast address"
	}
	for _, r := range refusedRanges {
		if r.prefix.Contains(ip) {
			return r.what
		}
	}
	if ip.Is6() && !globalUnicast.Contains(ip) {
		return "an IPv6 address outside 2000::/3, the global unicast range"
	}
	return ""
}

func (f *Fetcher) dialChecked(ctx context.Context, _, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, refused("the engine connects to port %d of a name only", httpsPort)
	}
	ips, err := f.resolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, refused("the name %s could not be resolved", host)
	}
	for _, ip := range ips {
		if class := addressClass(ip); class != "" {
			return nil, refused("%s resolves to %s, %s, and the engine never connects to one", host, ip, class)
		}
	}
	var failures []error
	for _, ip := range ips {
		conn, err := f.dialOne(ctx, ip)
		if err == nil {
			return conn, nil
		}
		failures = append(failures, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(append(failures, err)...)
	}
	return nil, refused("no address of %s answered on port %d", host, httpsPort)
}

func (f *Fetcher) dialOne(ctx context.Context, ip netip.Addr) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, AddressTimeout)
	defer cancel()
	return f.dial(ctx, "tcp", netip.AddrPortFrom(ip, httpsPort).String())
}
