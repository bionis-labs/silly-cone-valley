package domain

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxNoteTitleRunes = 80
	MaxNoteTextRunes  = 20000
)

type Note struct {
	title string
	text  string
}

func ParseNote(title, text string) (Note, error) {
	title, text = strings.TrimSpace(title), strings.TrimSpace(text)
	switch {
	case title == "" || utf8.RuneCountInString(title) > MaxNoteTitleRunes || strings.ContainsFunc(title, unicode.IsControl):
		return Note{}, invalid("title", "a note needs a title of 1 to "+strconv.Itoa(MaxNoteTitleRunes)+" characters on one line")
	case text == "" || utf8.RuneCountInString(text) > MaxNoteTextRunes || strings.ContainsRune(text, 0):
		return Note{}, invalid("text", "a note needs text of 1 to "+strconv.Itoa(MaxNoteTextRunes)+" characters")
	}
	return Note{title: title, text: text}, nil
}

func (n Note) Title() string { return n.title }

func (n Note) Text() string { return n.text }
