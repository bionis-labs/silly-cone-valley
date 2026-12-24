package chatsearch

import (
	"strings"
	"unicode"
)

const maxTerms = 32

var accented = map[rune]string{
	'a': "àáâãäåāăąǎǟǡǻȁȃȧḁạảấầẩẫậắằẳẵặ",
	'b': "ḃḅḇ",
	'c': "çćĉċčḉ",
	'd': "ďḋḍḏḑḓ",
	'e': "èéêëēĕėęěȅȇȩḕḗḙḛḝẹẻẽếềểễệ",
	'f': "ḟ",
	'g': "ĝğġģǧǵḡ",
	'h': "ĥȟḣḥḧḩḫẖ",
	'i': "ìíîïĩīĭįǐȉȋḭḯỉị",
	'j': "ĵǰ",
	'k': "ķǩḱḳḵ",
	'l': "ĺļľḷḹḻḽ",
	'm': "ḿṁṃ",
	'n': "ñńņňǹṅṇṉṋ",
	'o': "òóôõöōŏőơǒǫǭȍȏȫȭȯȱṍṏṑṓọỏốồổỗộớờởỡợ",
	'p': "ṕṗ",
	'r': "ŕŗřȑȓṙṛṝṟ",
	's': "śŝşšșṡṣṥṧṩ",
	't': "ţťțṫṭṯṱẗ",
	'u': "ùúûüũūŭůűųưǔǖǘǚǜȕȗṳṵṷṹṻụủứừửữự",
	'v': "ṽṿ",
	'w': "ŵẁẃẅẇẉẘ",
	'x': "ẋẍ",
	'y': "ýÿŷȳẏẙỳỵỷỹ",
	'z': "źżžẑẓẕ",
}

var unaccented = func() map[rune]rune {
	out := map[rune]rune{}
	for base, variants := range accented {
		for _, r := range variants {
			out[r] = base
		}
	}
	return out
}()

type Word struct {
	Start, End int
	Text       string
}

func Words(text []rune) []Word {
	var out []Word
	start := -1
	for i, r := range text {
		inside := unicode.In(r, unicode.L, unicode.N, unicode.Co) || start >= 0 && unicode.Is(unicode.Mn, r)
		switch {
		case inside && start < 0:
			start = i
		case !inside && start >= 0:
			out = append(out, Word{Start: start, End: i, Text: string(text[start:i])})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, Word{Start: start, End: len(text), Text: string(text[start:])})
	}
	return out
}

func Fold(word string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		r = unicode.ToLower(r)
		if base, ok := unaccented[r]; ok {
			return base
		}
		return r
	}, word)
}

func terms(query string) []string {
	var out []string
	seen := map[string]bool{}
	for _, word := range Words([]rune(query)) {
		if folded := Fold(word.Text); len(out) < maxTerms && !seen[folded] {
			seen[folded] = true
			out = append(out, word.Text)
		}
	}
	return out
}
