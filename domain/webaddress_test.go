package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseWebAddress_AcceptsAnHTTPSNameAndWritesItInOneCanonicalForm(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"a plain page", "https://example.org/a/docs/limits", "https://example.org/a/docs/limits"},
		{"no path", "https://example.org", "https://example.org/"},
		{"only a query", "https://example.org?q=1", "https://example.org/?q=1"},
		{"upper case scheme and host", "HTTPS://Example.ORG/Path", "https://example.org/Path"},
		{"the default port", "https://example.org:443/x", "https://example.org/x"},
		{"a fragment is dropped", "https://example.org/x#section-2", "https://example.org/x"},
		{"only a fragment", "https://example.org#top", "https://example.org/"},
		{"percent escapes in upper case", "https://example.org/a%2fb%2Fc", "https://example.org/a%2Fb%2Fc"},
		{"a punycode name", "https://xn--bcher-kva.example/x", "https://xn--bcher-kva.example/x"},
		{"a punycode top level name", "https://example.xn--p1ai/x", "https://example.xn--p1ai/x"},
		{"digits and hyphens in a label", "https://a-1.b2-c.example.com/x", "https://a-1.b2-c.example.com/x"},
		{"a name that starts with hex looking digits", "https://0xff.com/x", "https://0xff.com/x"},
		{"every allowed punctuation mark and an at sign in the path", "https://example.org/a@b/!&'(),;=+:~._-", "https://example.org/a@b/!&'(),;=+:~._-"},
		{"example is a name for fixtures and stays allowed", "https://docs.example/x", "https://docs.example/x"},
		{"a question mark inside the query", "https://example.org/x?a=b?c", "https://example.org/x?a=b?c"},
		{"a trailing question mark", "https://example.org/x?", "https://example.org/x?"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := domain.ParseWebAddress(c.in)
			require.NoError(t, err)
			require.Equal(t, c.want, got.String())
			again, err := domain.ParseWebAddress(got.String())
			require.NoError(t, err)
			require.Equal(t, got, again, "the canonical form is its own canonical form")
		})
	}
}

func TestParseWebAddress_RefusesWithTheReasonOfTheRuleItBreaks(t *testing.T) {
	const (
		notASCII   = "url: has a space, a control character or a character that is not ASCII"
		notHTTPS   = "url: must start with https://"
		userInfo   = "url: has user information (text before an @)"
		ipAddress  = "url: has a host that is an IP address"
		localName  = "url: has a host that is a local name"
		hostChars  = "url: has a host with a character that is not a letter, digit, hyphen or dot"
		emptyPart  = "url: has a host with an empty part (a doubled dot or a dot at the start or end)"
		noDot      = "url: has a host with no dot, so it is not a public name"
		topLevel   = "url: has a top-level name that is not made of letters"
		hyphen     = "url: has a host label that is longer than 63 bytes or starts or ends with a hyphen"
		reserved   = "url: has a host label with -- in its third and fourth place"
		port       = "url: has a port other than 443"
		noHost     = "url: has no host"
		afterHost  = "url: has a character that is not allowed after the host"
		percent    = "url: has a % that is not followed by two hex digits"
		tooLong    = "url: is longer than 500 bytes"
		empty      = "url: is empty"
		hostTooBig = "url: has a host longer than 253 bytes"
	)
	cases := []struct{ name, in, want string }{
		{"empty", "", empty},
		{"http", "http://example.org/", notHTTPS},
		{"ftp", "ftp://example.org/", notHTTPS},
		{"javascript", "javascript:alert(1)", notHTTPS},
		{"data", "data:text/html,<script>x</script>", notHTTPS},
		{"data without markup", "data:text/plain,hello", notHTTPS},
		{"file", "file:///etc/passwd", notHTTPS},
		{"a bare name", "example.org", notHTTPS},
		{"scheme relative", "//example.org/", notHTTPS},
		{"one slash", "https:/example.org/", notHTTPS},
		{"no slashes", "https:example.org", notHTTPS},
		{"a record reference", "record:research/x", notHTTPS},
		{"user info", "https://user@example.org/", userInfo},
		{"user and password", "https://user:pass@example.org/", userInfo},
		{"the good name first", "https://good.example@evil.example/", userInfo},
		{"the good name and a port first", "https://good.example:443@evil.example/", userInfo},
		{"a backslash instead of a slash", `https://evil.example\.good.example/`, hostChars},
		{"a backslash path", `https://example.org\x`, hostChars},
		{"a backslash in the path", `https://example.org/a\b`, afterHost},
		{"an escaped dot in the host", "https://evil%2eexample/", hostChars},
		{"an escaped slash in the host", "https://good.example%2f@evil.example/", userInfo},
		{"an escaped slash in the host with no at sign", "https://evil.example%2fgood.example/", hostChars},
		{"ipv4", "https://127.0.0.1/", ipAddress},
		{"ipv4 metadata address", "https://169.254.169.254/latest/meta-data", ipAddress},
		{"ipv4 private", "https://10.0.0.1/", ipAddress},
		{"ipv4 short", "https://127.1/", ipAddress},
		{"ipv4 with a trailing dot", "https://127.0.0.1./", ipAddress},
		{"ipv4 decimal", "https://2130706433/", ipAddress},
		{"ipv4 hex", "https://0x7f000001/", ipAddress},
		{"ipv4 hex dotted", "https://0x7f.0.0.1/", ipAddress},
		{"ipv4 hex dotted all parts", "https://0x7f.0x0.0x0.0x1/", ipAddress},
		{"ipv4 octal", "https://017700000001/", ipAddress},
		{"ipv4 octal dotted", "https://0177.0.0.1/", ipAddress},
		{"ipv6 loopback", "https://[::1]/", ipAddress},
		{"ipv6 with a port", "https://[::1]:443/", ipAddress},
		{"ipv6 mapped ipv4", "https://[::ffff:127.0.0.1]/", ipAddress},
		{"ipv6 mapped in hex", "https://[::ffff:7f00:1]/", ipAddress},
		{"ipv6 with a zone", "https://[fe80::1%25eth0]/", ipAddress},
		{"a bracket that never closes", "https://[::1/", ipAddress},
		{"ipv6 without brackets", "https://::1/", noHost},
		{"ipv6 loopback in full without brackets", "https://0:0:0:0:0:0:0:1/", ipAddress},
		{"localhost", "https://localhost/", localName},
		{"localhost upper case", "https://LOCALHOST/", localName},
		{"localhost with a trailing dot", "https://localhost./", localName},
		{"localhost with a port", "https://localhost:8443/", localName},
		{"a localhost subdomain", "https://a.localhost/", localName},
		{"a local name", "https://printer.local/", localName},
		{"a local name with a trailing dot", "https://printer.local./", localName},
		{"an internal name", "https://metadata.google.internal/", localName},
		{"a lan name", "https://nas.lan/", localName},
		{"a home arpa name", "https://router.home.arpa/", localName},
		{"an onion name", "https://abcdefghij.onion/", localName},
		{"a test name", "https://anything.test/", localName},
		{"a localdomain name", "https://localhost.localdomain/", localName},
		{"an invalid name", "https://x.invalid/", localName},
		{"a home name", "https://x.home/", localName},
		{"a corp name", "https://x.corp/", localName},
		{"a mail name", "https://x.mail/", localName},
		{"a cluster service name", "https://kubernetes.default.svc/", localName},
		{"a cluster local name", "https://api.default.svc.cluster.local/", localName},
		{"a dollar that could open math", "https://good.example/a$b", afterHost},
		{"a star in the path", "https://good.example/x*www.evil.example", afterHost},
		{"a star before an email", "https://good.example/x*boss@evil.example", afterHost},
		{"a star in the query", "https://good.example/?a=*", afterHost},
		{"two stars", "https://good.example/**x**", afterHost},
		{"a single label", "https://intranet/", noDot},
		{"a single label with a trailing dot", "https://intranet./", emptyPart},
		{"a trailing dot", "https://example.org./", emptyPart},
		{"a leading dot", "https://.example.org/", emptyPart},
		{"a doubled dot", "https://example..org/", emptyPart},
		{"only a dot", "https://./", emptyPart},
		{"a numeric top level name", "https://example.123/", topLevel},
		{"a top level name with a digit", "https://example.c0m/", topLevel},
		{"a one letter top level name", "https://example.c/", topLevel},
		{"an empty punycode top level name", "https://example.xn--/", hyphen},
		{"a label that starts with a hyphen", "https://-a.example.org/", hyphen},
		{"a label that ends with a hyphen", "https://a-.example.org/", hyphen},
		{"a label of 64 bytes", "https://" + strings.Repeat("a", 64) + ".example.org/", hyphen},
		{"a reserved hyphen pair", "https://ab--cd.example.org/", reserved},
		{"an underscore", "https://a_b.example.org/", hostChars},
		{"a unicode name", "https://bücher.example/", notASCII},
		{"a fullwidth dot", "https://example．org/", notASCII},
		{"a space", "https://example.org/a b", notASCII},
		{"a trailing space", "https://example.org/ ", notASCII},
		{"a leading space", " https://example.org/", notASCII},
		{"a newline", "https://example.org/\nx", notASCII},
		{"a carriage return", "https://example.org/\rx", notASCII},
		{"a tab", "https://example.org/\tx", notASCII},
		{"a nul", "https://example.org/\x00", notASCII},
		{"a delete character", "https://example.org/\x7f", notASCII},
		{"a bidi override", "https://example.org/\u202e", notASCII},
		{"invalid text", "https://example.org/\xff", notASCII},
		{"another port", "https://example.org:8443/", port},
		{"port 80", "https://example.org:80/", port},
		{"an empty port", "https://example.org:/", port},
		{"a port with a leading zero", "https://example.org:0443/", port},
		{"a port that is not a number", "https://example.org:abc/", port},
		{"two ports", "https://example.org:443:443/", port},
		{"no host", "https:///x", noHost},
		{"no host with a port", "https://:443/", noHost},
		{"a bracket in the path", "https://example.org/a[0]", afterHost},
		{"a bracket in the query", "https://example.org/?a[]=1", afterHost},
		{"an angle bracket", "https://example.org/<x>", afterHost},
		{"a quote", `https://example.org/"x"`, afterHost},
		{"a pipe", "https://example.org/a|b", afterHost},
		{"a caret", "https://example.org/a^b", afterHost},
		{"a backtick", "https://example.org/`x`", afterHost},
		{"a brace", "https://example.org/{x}", afterHost},
		{"two fragments", "https://example.org/x#a#b", afterHost},
		{"a bad fragment", "https://example.org/x#a b", notASCII},
		{"a bracket in the fragment", "https://example.org/x#[a]", afterHost},
		{"a percent at the end", "https://example.org/x%", percent},
		{"a percent with one digit", "https://example.org/x%4", percent},
		{"a percent with a bad digit", "https://example.org/x%4g", percent},
		{"a percent percent", "https://example.org/x%%41", percent},
		{"a bad percent in the fragment", "https://example.org/x#%zz", percent},
		{"over 500 bytes", "https://example.org/" + strings.Repeat("a", 481), tooLong},
		{"exactly 500 bytes with no slash to add", "https://example.org/" + strings.Repeat("a", 480), ""},
		{"500 bytes that grow when the path is written", "https://example.org?" + strings.Repeat("a", 480), tooLong},
		{"a host over 253 bytes", "https://" + strings.Repeat(strings.Repeat("a", 60)+".", 5) + "com/", hostTooBig},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := domain.ParseWebAddress(c.in)
			if c.want == "" {
				require.NoError(t, err, c.in)
				return
			}
			require.Error(t, err, "%q parsed as %q", c.in, got)
			require.Equal(t, c.want, err.Error())
			require.ErrorIs(t, err, domain.ErrInvalid)
			var ve *domain.ValidationError
			require.True(t, errors.As(err, &ve))
			require.Equal(t, "url", ve.Field)
			require.Empty(t, got)
		})
	}
}

func TestParseWebAddress_TheHostCannotBeTricked(t *testing.T) {
	good, err := domain.ParseWebAddress("https://evil.example/x")
	require.NoError(t, err)
	require.Equal(t, "https://evil.example/x", good.String())

	for in, want := range map[string]string{
		"https://evil.example#@good.example/":  "https://evil.example/",
		"https://evil.example?@good.example/":  "https://evil.example/?@good.example/",
		"https://evil.example/@good.example/":  "https://evil.example/@good.example/",
		"https://evil.example:443/@good.com":   "https://evil.example/@good.com",
		"https://EVIL.example/%2e%2e/%2E":      "https://evil.example/%2E%2E/%2E",
		"https://evil.example/..;/good.com/":   "https://evil.example/..;/good.com/",
		"https://good.example.evil.example/":   "https://good.example.evil.example/",
		"https://evil.example/https://good.io": "https://evil.example/https://good.io",
	} {
		got, err := domain.ParseWebAddress(in)
		require.NoError(t, err, in)
		require.Equal(t, want, got.String(), in)
	}
}
