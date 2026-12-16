package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestClipRunes(t *testing.T) {
	cases := map[string]struct {
		in   string
		most int
		want string
	}{
		"short text is kept":           {"hello", 10, "hello"},
		"exact length is kept":         {"hello", 5, "hello"},
		"long text is cut":             {"hello world", 5, "hello"},
		"runes are counted not bytes":  {"héllo wörld", 5, "héllo"},
		"a wide rune is never split":   {"日本語のテキスト", 3, "日本語"},
		"zero keeps nothing":           {"hello", 0, ""},
		"empty stays empty":            {"", 3, ""},
		"newlines count like any rune": {"a\nb\nc", 3, "a\nb"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, c.want, domain.ClipRunes(c.in, c.most))
		})
	}
}

func TestOneLine(t *testing.T) {
	require.Equal(t, "a b c", domain.OneLine("  a\n\tb   c \n"))
	require.Empty(t, domain.OneLine(" \n\t "))
	require.Equal(t, "single", domain.OneLine("single"))
}

func TestClipAtWord(t *testing.T) {
	cases := map[string]struct {
		in   string
		most int
		want string
	}{
		"short text is kept":              {"hello world", 20, "hello world"},
		"exact length is kept":            {"hello world", 11, "hello world"},
		"cut at the last whole word":      {"hello wonderful world", 15, "hello…"},
		"the ellipsis counts in the size": {"one two three four", 10, "one two…"},
		"a word that fits is kept":        {"one two three four", 14, "one two three…"},
		"punctuation before the cut goes": {"one, two, three", 10, "one, two…"},
		"no space falls back to runes":    {"abcdefghij", 5, "abcd…"},
		"a wide rune is never split":      {"日本語のテキスト", 4, "日本語…"},
		"zero keeps nothing":              {"hello", 0, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := domain.ClipAtWord(c.in, c.most)
			require.Equal(t, c.want, got)
			require.LessOrEqual(t, len([]rune(got)), max(c.most, len([]rune(c.in))))
		})
	}
}
