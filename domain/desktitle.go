package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxTitleRunes = 40

type JobTitle struct{ value string }

func ParseJobTitle(s string) (JobTitle, error) {
	if !utf8.ValidString(s) {
		return JobTitle{}, invalid("title", "A title must be plain text.")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return JobTitle{}, nil
	}
	if utf8.RuneCountInString(s) > MaxTitleRunes {
		return JobTitle{}, invalid("title", "A title is at most 40 characters.")
	}
	words := 0
	var previous rune
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case emojiJoint(runes, i):
		case hiddenRune(r) || !unicode.IsGraphic(r):
			return JobTitle{}, invalid("title", "A title cannot hold control, hidden, invisible or unassigned characters, other than the joiners inside an emoji.")
		case r == ' ' && previous == ' ':
			return JobTitle{}, invalid("title", "A title cannot have two spaces in a row.")
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			words++
		}
		previous = r
	}
	if words == 0 {
		return JobTitle{}, invalid("title", "A title needs at least one letter or digit.")
	}
	return JobTitle{value: s}, nil
}

const maxStoredTitleRunes = 80

func RestoreJobTitle(s string) JobTitle {
	runes := []rune(strings.ToValidUTF8(s, ""))
	kept := make([]rune, 0, len(runes))
	for i, r := range runes {
		if !hiddenRune(r) || emojiJoint(runes, i) {
			kept = append(kept, r)
		}
	}
	if len(kept) > maxStoredTitleRunes {
		kept = kept[:maxStoredTitleRunes]
	}
	return JobTitle{value: strings.TrimSpace(string(kept))}
}

const (
	emojiSelector = '\uFE0F'
	emojiJoiner   = '\u200D'
)

func emojiRune(r rune) bool {
	return unicode.Is(unicode.So, r) || r >= 0x1F3FB && r <= 0x1F3FF
}

func emojiJoint(runes []rune, i int) bool {
	switch runes[i] {
	case emojiSelector:
		return i > 0 && emojiRune(runes[i-1])
	case emojiJoiner:
		after := i > 0 && (emojiRune(runes[i-1]) || runes[i-1] == emojiSelector && emojiJoint(runes, i-1))
		return after && i+1 < len(runes) && emojiRune(runes[i+1])
	}
	return false
}

func (t JobTitle) String() string { return t.value }

func (t JobTitle) IsZero() bool { return t.value == "" }
