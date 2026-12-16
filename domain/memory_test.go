package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseNote_TrimsAndBoundsTheTitleAndTheText(t *testing.T) {
	note, err := domain.ParseNote("  Shapes  ", "\n registry.go lists every shape \n")

	require.NoError(t, err)
	require.Equal(t, "Shapes", note.Title())
	require.Equal(t, "registry.go lists every shape", note.Text())

	cases := map[string]struct{ title, text string }{
		"no title":               {"  ", "x"},
		"a long title":           {strings.Repeat("t", domain.MaxNoteTitleRunes+1), "x"},
		"a title with a newline": {"two\nlines", "x"},
		"a title with a tab":     {"a\tb", "x"},
		"no text":                {"t", " \n "},
		"a long text":            {"t", strings.Repeat("x", domain.MaxNoteTextRunes+1)},
		"a NUL in the text":      {"t", "a\x00b"},
	}
	for name, c := range cases {
		_, err := domain.ParseNote(c.title, c.text)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestParseNote_TheLimitsThemselvesAreAllowedAndCountRunesNotBytes(t *testing.T) {
	_, err := domain.ParseNote(strings.Repeat("é", domain.MaxNoteTitleRunes), strings.Repeat("日", domain.MaxNoteTextRunes))

	require.NoError(t, err)
}
