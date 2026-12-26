package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxPersonaBriefRunes = 20000

type PersonaBrief struct{ text string }

func ParsePersonaBrief(s string) (PersonaBrief, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxPersonaBriefRunes {
		return PersonaBrief{}, invalid("brief", "is too long")
	}
	if strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return PersonaBrief{}, invalid("brief", "contains control characters")
	}
	return PersonaBrief{text: s}, nil
}

func (b PersonaBrief) String() string { return b.text }
