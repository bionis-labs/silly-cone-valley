package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseSkill_AFileNameOtherThanEnglishLettersDigitsAndFourPunctuationMarksIsLeftOut(t *testing.T) {
	good := domain.SkillFileData{Path: "SKILL.md", Data: skillMD("a-b", "x", "body")}
	cases := map[string]string{
		"a Hangul filler":           "a\u3164b.md",
		"a Cyrillic look-alike":     "p\u0430ge.md",
		"a composed accent":         "caf\u00e9.md",
		"a decomposed accent":       "cafe\u0301.md",
		"a Greek omicron":           "n\u03bftes.md",
		"a full-width letter":       "\uff41.md",
		"an emoji":                  "notes\U0001F600.md",
		"a no-break space":          "a\u00a0b.md",
		"a leading hyphen":          "-rf.md",
		"a leading hyphen in a dir": "-d/notes.md",
		"a space only name":         " .md",
		"a space only folder":       " /notes.md",
		"a leading space":           " notes.md",
		"a trailing space folder":   "notes /a.md",
		"a tab":                     "a\tb.md",
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			pkg, err := domain.ParseSkillIn("", []domain.SkillFileData{good, {Path: path, Data: []byte("x")}})

			require.NoError(t, err)
			require.Equal(t, []string{path}, []string{pkg.Skipped()[0].Path})
			require.Len(t, pkg.Files(), 1)
		})
	}
}

func TestParseSkill_OrdinaryFileNamesStillPass(t *testing.T) {
	good := domain.SkillFileData{Path: "SKILL.md", Data: skillMD("a-b", "x", "body")}
	for _, path := range []string{"notes.md", "my notes.md", "A_b-c.1.md", "refs/api v2/Guide.md", "scripts/run_all.sh", "x-.md"} {
		_, err := domain.ParseSkillIn("", []domain.SkillFileData{good, {Path: path, Data: []byte("x")}})

		require.NoError(t, err, path)
	}
}
