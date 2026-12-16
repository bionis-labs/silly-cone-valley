package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestWebAddress_HostIsTheNameBetweenTheSchemeAndTheFirstSlashOrQuestionMark(t *testing.T) {
	for address, want := range map[string]string{
		"https://example.org":                           "example.org",
		"https://example.org/a/b":                       "example.org",
		"https://example.org?q=1":                       "example.org",
		"https://blog.example.net/x?y=/z":               "blog.example.net",
		"https://xn--bcher-kva.example/":                "xn--bcher-kva.example",
		"https://accounts.google.com.sign-in.evil.com/": "accounts.google.com.sign-in.evil.com",
	} {
		parsed, err := domain.ParseWebAddress(address)
		require.NoError(t, err, address)
		require.Equal(t, want, parsed.Host(), address)
	}
}
