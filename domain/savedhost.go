package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxSavedHostNameRunes  = 40
	maxStoredHostNameRunes = 80
	maxSavedHostUserBytes  = 32
	minHostPort            = 1
	maxHostPort            = 65535
	minProxyPort           = 1024
	hostIDBytes            = 8
	maxDNSNameBytes        = 253
	maxDNSLabelBytes       = 63
	hostLabelsReason       = "A host is made of labels of letters, digits and hyphens, up to 63 characters each, none starting or ending with a hyphen, and up to 253 characters in all."
	hostNameReason         = "A name is 1 to 40 characters of plain text, with no hidden or unassigned characters, no space at either end and no two spaces in a row."
	hostUserReason         = "A user is 1 to 32 characters of letters, digits, dots, underscores and hyphens."
	hostUserHyphenReason   = "A user does not start with a hyphen."
	hostPortReason         = "A port is a number from 1 to 65535."
	hostProxyPortReason    = "A proxy port is a number from 1024 to 65535."
	hostNumericLastReason  = "A host whose last part is a number must be an IPv4 address."
	hostNotAnAddressReason = "A host with colons must be an IPv6 address."
	hostSchemeReason       = "A host is a name or an address with no scheme such as https://."
	hostBracketsReason     = "An IPv6 address is written without brackets."
	hostPortInHostReason   = "A host has no port. Give the port on its own."
	hostSpacesReason       = "A host has no spaces or control characters."
	hostTrailingDotReason  = "A host has no dot at its end."
	hostZoneReason         = "A host has no zone suffix."
	hostPathReason         = "A host has no path."
	hostRequiredReason     = "A host is required."
	oneColon               = 1
)

type HostID string

func (id HostID) String() string { return string(id) }

type SavedHost struct {
	name      string
	host      string
	port      int
	user      string
	proxyPort int
	hostKey   string
}

func ParseSavedHost(name, host string, port int, user string, proxyPort int) (SavedHost, error) {
	if !validHostName(name) {
		return SavedHost{}, invalid("name", hostNameReason)
	}
	canonical, reason := canonicalHost(host)
	if reason != "" {
		return SavedHost{}, invalid("host", reason)
	}
	if port < minHostPort || port > maxHostPort {
		return SavedHost{}, invalid("port", hostPortReason)
	}
	if strings.HasPrefix(user, "-") {
		return SavedHost{}, invalid("user", hostUserHyphenReason)
	}
	if !validHostUser(user) {
		return SavedHost{}, invalid("user", hostUserReason)
	}
	if proxyPort < minProxyPort || proxyPort > maxHostPort {
		return SavedHost{}, invalid("proxy port", hostProxyPortReason)
	}
	return SavedHost{name: name, host: canonical, port: port, user: user, proxyPort: proxyPort}, nil
}

func RestoreSavedHost(name, host string, port int, user string, proxyPort int, hostKey string) SavedHost {
	var kept []rune
	for _, r := range strings.ToValidUTF8(name, "") {
		if !hiddenRune(r) && len(kept) < maxStoredHostNameRunes {
			kept = append(kept, r)
		}
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if addr, err := netip.ParseAddr(host); err == nil {
		host = addr.String()
	}
	return SavedHost{name: string(kept), host: host, port: port, user: user, proxyPort: proxyPort, hostKey: hostKey}
}

func (h SavedHost) ID() HostID {
	sum := sha256.Sum256([]byte(h.user + "@" + h.host + ":" + strconv.Itoa(h.port)))
	return HostID(hex.EncodeToString(sum[:hostIDBytes]))
}

func (h SavedHost) Name() string { return h.name }

func (h SavedHost) Address() string {
	host := h.host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return host + ":" + strconv.Itoa(h.port)
}

func (h SavedHost) Host() string { return h.host }

func (h SavedHost) Port() int { return h.port }

func (h SavedHost) User() string { return h.user }

func (h SavedHost) ProxyPort() int { return h.proxyPort }

func (h SavedHost) HostKey() string { return h.hostKey }

func (h SavedHost) WithHostKey(fingerprint string) SavedHost {
	h.hostKey = fingerprint
	return h
}

func validHostName(name string) bool {
	count := utf8.RuneCountInString(name)
	if count < 1 || count > maxSavedHostNameRunes || strings.HasPrefix(name, " ") || strings.HasSuffix(name, " ") || strings.Contains(name, "  ") {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return hiddenRune(r) || !unicode.IsGraphic(r) })
}

func validHostUser(user string) bool {
	if user == "" || len(user) > maxSavedHostUserBytes {
		return false
	}
	return !strings.ContainsFunc(user, func(r rune) bool {
		return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '.' || r == '_' || r == '-')
	})
}

func canonicalHost(host string) (canonical, reason string) {
	switch {
	case host == "":
		return "", hostRequiredReason
	case strings.Contains(host, "://"):
		return "", hostSchemeReason
	case strings.Contains(host, "/"):
		return "", hostPathReason
	case strings.ContainsFunc(host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }):
		return "", hostSpacesReason
	case strings.HasPrefix(host, "[") || strings.HasSuffix(host, "]"):
		return "", hostBracketsReason
	case strings.Contains(host, "%"):
		return "", hostZoneReason
	case strings.Contains(host, ":"):
		return canonicalIPv6(host)
	case strings.HasSuffix(host, "."):
		return "", hostTrailingDotReason
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.String(), ""
	}
	return canonicalDNSName(lowerASCII(host))
}

func canonicalIPv6(host string) (canonical, reason string) {
	addr, err := netip.ParseAddr(host)
	switch {
	case err == nil:
		return addr.String(), ""
	case strings.Count(host, ":") == oneColon:
		return "", hostPortInHostReason
	}
	return "", hostNotAnAddressReason
}

func canonicalDNSName(host string) (canonical, reason string) {
	if len(host) > maxDNSNameBytes {
		return "", hostLabelsReason
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || len(label) > maxDNSLabelBytes || label[0] == '-' || label[len(label)-1] == '-' ||
			strings.ContainsFunc(label, func(r rune) bool { return !('a' <= r && r <= 'z' || '0' <= r && r <= '9' || r == '-') }) {
			return "", hostLabelsReason
		}
	}
	if isNumericLabel(labels[len(labels)-1]) {
		return "", hostNumericLastReason
	}
	return host, ""
}

func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}
