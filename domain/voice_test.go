package domain_test

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var sentenceEnd = regexp.MustCompile(`[.!?](\s|$)`)

func TestVoiceOf_EveryCastMemberHasOneSheetOfThreeToSixSentencesAndNoOneElseHasOne(t *testing.T) {
	var lines []string
	for _, p := range domain.Cast() {
		voice, ok := domain.VoiceOf(p.ID())
		require.True(t, ok, p.ID())
		sentences := len(sentenceEnd.FindAllString(voice, -1))
		require.GreaterOrEqual(t, sentences, 3, p.ID())
		require.LessOrEqual(t, sentences, 6, p.ID())
		require.LessOrEqual(t, utf8.RuneCountInString(voice), 600, p.ID())
		require.Contains(t, voice, p.Name().String(), "a sheet names its own character as the show spells it")
		require.NotContains(t, voice, "\n", p.ID())
		require.NotContains(t, voice, "—", p.ID())
		lines = append(lines, p.ID().String()+": "+voice)
	}
	_, custom := domain.VoiceOf("celeste")
	require.False(t, custom, "a persona the owner added speaks through its brief")

	golden, err := os.ReadFile("testdata/voices.txt")
	require.NoError(t, err)
	require.Equal(t, string(golden), strings.Join(lines, "\n")+"\n", "a voice sheet changed: update testdata/voices.txt on purpose")
}
