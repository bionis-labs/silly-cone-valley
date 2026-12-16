package domain

import (
	"fmt"
	"strings"
	"unicode"
)

const maxStackedMarks = 3

func blankLooking(r rune) bool {
	return r == 0x2800 || r == 0xFFFC || r == 0x16FE4 || r == 0x1D159
}

func hiddenRune(r rune) bool {
	switch {
	case r == ' ':
		return false
	case r == '⏎', r == unicode.ReplacementChar, blankLooking(r), unicode.IsControl(r), unicode.In(r, unicode.Cf, unicode.Co, unicode.Cs, unicode.Zl, unicode.Zp, unicode.Zs),
		unicode.Is(unicode.Bidi_Control, r), unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r), unicode.Is(unicode.Variation_Selector, r):
		return true
	case r >= 0xFDD0 && r <= 0xFDEF, r&0xFFFE == 0xFFFE:
		return true
	}
	return false
}

func combiningMark(r rune) bool {
	return !hiddenRune(r) && unicode.In(r, unicode.Mn, unicode.Me)
}

func markRunEnd(runes []rune, from int) int {
	end := from
	for end < len(runes) && combiningMark(runes[end]) {
		end++
	}
	return end
}

func VisibleText(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '\r' && i+1 < len(runes) && runes[i+1] == '\n':
			i++
			b.WriteString(" ⏎ ")
		case r == '\n':
			b.WriteString(" ⏎ ")
		case r == ' ' && i > 0 && runes[i-1] == ' ':
			b.WriteString("<U+0020>")
		case r == '<' && i+2 < len(runes) && runes[i+1] == 'U' && runes[i+2] == '+':
			b.WriteString("<U+003C>")
		case combiningMark(r):
			end := markRunEnd(runes, i)
			stacked := end-i > maxStackedMarks
			for _, mark := range runes[i:end] {
				if stacked {
					fmt.Fprintf(&b, "<U+%04X>", mark)
					continue
				}
				b.WriteRune(mark)
			}
			i = end - 1
		case hiddenRune(r):
			fmt.Fprintf(&b, "<U+%04X>", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
