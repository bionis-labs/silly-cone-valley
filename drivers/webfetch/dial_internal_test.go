package webfetch

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAddressClass_EveryRefusedRangeAndTheAddressesJustOutsideIt(t *testing.T) {
	for ip, class := range map[string]string{
		"93.184.216.34": "", "1.0.0.0": "", "0.255.255.255": "an address of this network",
		"100.63.255.255": "", "100.64.0.0": "a shared address (carrier-grade NAT)", "100.127.255.255": "a shared address (carrier-grade NAT)", "100.128.0.0": "",
		"198.17.255.255": "", "198.18.0.0": "a benchmarking address, which fake-IP proxies hand out", "198.19.255.255": "a benchmarking address, which fake-IP proxies hand out", "198.20.0.0": "",
		"191.255.255.255": "", "192.0.0.0": "an IETF protocol address", "192.0.0.255": "an IETF protocol address", "192.0.1.0": "",
		"192.0.2.0": "a documentation address (TEST-NET-1)", "192.0.2.255": "a documentation address (TEST-NET-1)", "192.0.3.0": "",
		"198.51.99.255": "", "198.51.100.0": "a documentation address (TEST-NET-2)", "198.51.100.255": "a documentation address (TEST-NET-2)", "198.51.101.0": "",
		"203.0.112.255": "", "203.0.113.0": "a documentation address (TEST-NET-3)", "203.0.113.255": "a documentation address (TEST-NET-3)", "203.0.114.0": "",
		"192.88.98.255": "", "192.88.99.0": "a 6to4 relay address", "192.88.99.255": "a 6to4 relay address", "192.88.100.0": "",
		"239.255.255.255": "a multicast address", "240.0.0.0": "a reserved address", "255.255.255.255": "a reserved address",
		"2606:2800:220:1:248:1893:25c8:1946": "", "3fff:ffff::1": "", "2001:1::1": "", "2001:db7:ffff::1": "", "2001:db9::1": "", "2003::1": "",
		"::1": "a loopback address", "::": "the unspecified address", "::2": "an IPv4-compatible IPv6 address", "::7f00:1": "an IPv4-compatible IPv6 address",
		"::ffff:1.2.3.4": "an IPv4-mapped IPv6 address", "::ffff:0:1.2.3.4": "an IPv4-translated IPv6 address",
		"64:ff9b::1": "a NAT64 address, which maps to IPv4", "64:ff9b:1::1": "a NAT64 address, which maps to IPv4",
		"100::1": "a discard address", "100:0:0:1::1": "an IPv6 address outside 2000::/3, the global unicast range",
		"fc00::1": "a private address", "fdff::1": "a private address", "fe80::1": "a link-local address (the cloud metadata address 169.254.169.254 is one)",
		"febf::1": "a link-local address (the cloud metadata address 169.254.169.254 is one)", "fec0::1": "a site-local address", "feff::1": "a site-local address",
		"ff02::1": "a multicast address", "2002::1": "a 6to4 address, which carries an IPv4 address", "2002:ffff::1": "a 6to4 address, which carries an IPv4 address",
		"2001::1": "a Teredo address, which carries an IPv4 address", "2001:0:ffff::1": "a Teredo address, which carries an IPv4 address",
		"2001:db8::1": "a documentation address", "2001:db8:ffff::1": "a documentation address",
		"1fff:ffff::1": "an IPv6 address outside 2000::/3, the global unicast range", "4000::1": "an IPv6 address outside 2000::/3, the global unicast range",
	} {
		require.Equal(t, class, addressClass(netip.MustParseAddr(ip)), ip)
	}
}
