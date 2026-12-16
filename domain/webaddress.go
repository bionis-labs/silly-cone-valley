package domain

import (
	"strconv"
	"strings"
)

const (
	maxWebAddressBytes = 500
	maxHostBytes       = 253
	maxHostLabelBytes  = 63
	webScheme          = "https://"
	webPort            = "443"
	percentDigits      = 2
)

var localSuffixes = []string{".localhost", ".local", ".internal", ".lan", ".home.arpa", ".onion", ".test", ".invalid", ".localdomain", ".home", ".corp", ".mail", ".svc"}

type WebAddress string

func ParseWebAddress(s string) (WebAddress, error) {
	canonical, reason := canonicalWebAddress(s)
	if reason != "" {
		return "", invalid("url", reason)
	}
	return WebAddress(canonical), nil
}

func (a WebAddress) String() string { return string(a) }

func (a WebAddress) Host() string {
	host, _, _ := strings.Cut(strings.TrimPrefix(string(a), webScheme), "/")
	return host
}

func canonicalWebAddress(s string) (canonical, reason string) {
	switch {
	case s == "":
		return "", "is empty"
	case len(s) > maxWebAddressBytes:
		return "", tooLongReason()
	case strings.ContainsFunc(s, func(r rune) bool { return r < '!' || r > '~' }):
		return "", "has a space, a control character or a character that is not ASCII"
	case len(s) < len(webScheme) || !strings.EqualFold(s[:len(webScheme)], webScheme):
		return "", "must start with " + webScheme
	}
	authority, tail := splitAuthority(s[len(webScheme):])
	host, reason := checkAuthority(authority)
	if reason != "" {
		return "", reason
	}
	path, reason := checkTail(tail)
	if reason != "" {
		return "", reason
	}
	if canonical = webScheme + host + path; len(canonical) > maxWebAddressBytes {
		return "", tooLongReason()
	}
	return canonical, ""
}

func tooLongReason() string { return "is longer than " + strconv.Itoa(maxWebAddressBytes) + " bytes" }

func splitAuthority(rest string) (authority, tail string) {
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		return rest, ""
	}
	return rest[:end], rest[end:]
}

func checkAuthority(authority string) (host, reason string) {
	switch {
	case strings.Contains(authority, "@"):
		return "", "has user information (text before an @)"
	case strings.HasPrefix(authority, "["):
		return "", "has a host that is an IP address"
	}
	host, port, hasPort := strings.Cut(authority, ":")
	host = strings.ToLower(host)
	if reason = hostProblem(host); reason != "" {
		return "", reason
	}
	if hasPort && port != webPort {
		return "", "has a port other than " + webPort
	}
	return host, ""
}

func hostProblem(host string) string {
	if host == "" {
		return "has no host"
	}
	if strings.ContainsFunc(host, func(r rune) bool { return !isHostRune(r) }) {
		return "has a host with a character that is not a letter, digit, hyphen or dot"
	}
	bare := strings.TrimSuffix(host, ".")
	switch {
	case isNumericHost(bare):
		return "has a host that is an IP address"
	case isLocalName(bare):
		return "has a host that is a local name"
	}
	return labelsProblem(host)
}

func isHostRune(r rune) bool {
	return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '-' || r == '.'
}

func isNumericHost(host string) bool {
	if host == "" {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !isNumericLabel(label) {
			return false
		}
	}
	return true
}

func isNumericLabel(label string) bool {
	digits, hex := label, false
	if len(label) >= 2 && label[0] == '0' && (label[1] == 'x' || label[1] == 'X') {
		digits, hex = label[2:], true
	}
	if digits == "" && !hex {
		return false
	}
	return !strings.ContainsFunc(digits, func(r rune) bool {
		return !('0' <= r && r <= '9' || hex && ('a' <= r && r <= 'f' || 'A' <= r && r <= 'F'))
	})
}

func isLocalName(host string) bool {
	if host == "localhost" {
		return true
	}
	for _, suffix := range localSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func labelsProblem(host string) string {
	labels := strings.Split(host, ".")
	for _, label := range labels {
		switch {
		case label == "":
			return "has a host with an empty part (a doubled dot or a dot at the start or end)"
		case len(label) > maxHostLabelBytes || label[0] == '-' || label[len(label)-1] == '-':
			return "has a host label that is longer than " + strconv.Itoa(maxHostLabelBytes) + " bytes or starts or ends with a hyphen"
		case len(label) >= 4 && label[2:4] == "--" && !strings.HasPrefix(label, "xn--"):
			return "has a host label with -- in its third and fourth place"
		}
	}
	switch top := labels[len(labels)-1]; {
	case len(host) > maxHostBytes:
		return "has a host longer than " + strconv.Itoa(maxHostBytes) + " bytes"
	case len(labels) == 1:
		return "has a host with no dot, so it is not a public name"
	case !isTopLevelName(top):
		return "has a top-level name that is not made of letters"
	}
	return ""
}

func isTopLevelName(label string) bool {
	if rest, punycode := strings.CutPrefix(label, "xn--"); punycode {
		return rest != ""
	}
	return len(label) >= 2 && !strings.ContainsFunc(label, func(r rune) bool { return !('a' <= r && r <= 'z') })
}

func checkTail(tail string) (path, reason string) {
	pathAndQuery, fragment, _ := strings.Cut(tail, "#")
	written, reason := checkEscapes(pathAndQuery)
	if reason != "" {
		return "", reason
	}
	if _, reason = checkEscapes(fragment); reason != "" {
		return "", reason
	}
	if written == "" || written[0] == '?' {
		written = "/" + written
	}
	return written, ""
}

func checkEscapes(part string) (written, reason string) {
	var b strings.Builder
	for i := 0; i < len(part); i++ {
		c := part[i]
		switch {
		case c == '%':
			if i+percentDigits >= len(part) || !isHexDigit(part[i+1]) || !isHexDigit(part[i+2]) {
				return "", "has a % that is not followed by two hex digits"
			}
			b.WriteString(strings.ToUpper(part[i : i+percentDigits+1]))
			i += percentDigits
		case isURLRune(c):
			b.WriteByte(c)
		default:
			return "", "has a character that is not allowed after the host"
		}
	}
	return b.String(), ""
}

func isHexDigit(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func isURLRune(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~!&'(),;=+:@/?", c) >= 0
}
