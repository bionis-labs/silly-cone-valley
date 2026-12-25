package chatsearch

import (
	"slices"
	"strings"
	"unicode"
)

const (
	SnippetRunes = 160
	leadRunes    = 40
	ellipsis     = "…"
)

type Part struct {
	Text  string
	Match bool
}

func Match(text, query string) (parts []Part, ok bool) {
	words := terms(query)
	if len(words) == 0 || !EveryTermStartsAWord(text, words) {
		return nil, false
	}
	return snippet(text, words), true
}

func EveryTermStartsAWord(text string, terms []string) bool {
	found := Words([]rune(text))
	for _, term := range terms {
		folded := Fold(term)
		if !slices.ContainsFunc(found, func(w Word) bool { return strings.HasPrefix(Fold(w.Text), folded) }) {
			return false
		}
	}
	return true
}

func snippet(text string, query []string) []Part {
	plain := readable(text)
	matches := matching(plain, query)
	from, to := 0, len(plain)
	if len(plain) > SnippetRunes {
		room := SnippetRunes - 2*len([]rune(ellipsis))
		if len(matches) > 0 {
			from = max(0, matches[0].Start-leadRunes)
		}
		from = min(from, len(plain)-room)
		to = from + room
		from, to = wordStart(plain, from), wordEnd(plain, to)
	}
	var parts []Part
	add := func(text string, match bool) {
		if text != "" {
			parts = append(parts, Part{Text: text, Match: match})
		}
	}
	if from > 0 {
		add(ellipsis, false)
	}
	done := from
	for _, word := range matches {
		start, end := max(word.Start, done), min(word.End, to)
		if start >= end {
			continue
		}
		add(string(plain[done:start]), false)
		add(string(plain[start:end]), true)
		done = end
	}
	add(string(plain[done:to]), false)
	if to < len(plain) {
		add(ellipsis, false)
	}
	return parts
}

func wordStart(text []rune, from int) int {
	if from == 0 || text[from-1] == ' ' {
		return from
	}
	if at := slices.Index(text[from:from+leadRunes], ' '); at >= 0 {
		return from + at + 1
	}
	return from
}

func wordEnd(text []rune, to int) int {
	if to == len(text) || text[to] == ' ' {
		return to
	}
	for at := to - 1; at > to-leadRunes; at-- {
		if text[at] == ' ' {
			return at
		}
	}
	return to
}

func readable(text string) []rune {
	spaced := strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Bidi_Control, r), unicode.IsControl(r):
			return ' '
		}
		return r
	}, text)
	return []rune(strings.Join(strings.Fields(spaced), " "))
}

func matching(text []rune, query []string) []Word {
	return slices.DeleteFunc(Words(text), func(word Word) bool {
		folded := Fold(word.Text)
		return !slices.ContainsFunc(query, func(term string) bool { return strings.HasPrefix(folded, Fold(term)) })
	})
}
