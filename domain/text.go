package domain

import (
	"strings"
	"unicode/utf8"
)

func ClipRunes(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most])
}

func OneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func FirstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

func ClipAtWord(s string, most int) string {
	runes := []rune(s)
	if len(runes) <= most {
		return s
	}
	if most <= 0 {
		return ""
	}
	head := runes[:most-1]
	if runes[most-1] != ' ' {
		for i := len(head) - 1; i >= 0; i-- {
			if head[i] == ' ' {
				head = head[:i]
				break
			}
		}
	}
	return strings.TrimRight(string(head), " ,;:") + "…"
}
