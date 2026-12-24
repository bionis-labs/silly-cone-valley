package linecomments

import (
	"strconv"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type lineRef struct {
	path string
	side string
	line int
}

func linesOf(diff string) map[lineRef]string {
	lines := map[lineRef]string{}
	var oldPath, newPath string
	var oldLine, newLine, oldLeft, newLeft int
	for row := range strings.SplitSeq(diff, "\n") {
		if oldLeft > 0 || newLeft > 0 {
			text := strings.TrimSuffix(row, "\r")
			marker := byte(' ')
			if text != "" {
				marker, text = text[0], text[1:]
			}
			if marker == ' ' || marker == '-' {
				lines[lineRef{oldPath, domain.LineOnOldSide, oldLine}] = text
				oldLine, oldLeft = oldLine+1, oldLeft-1
			}
			if marker == ' ' || marker == '+' {
				lines[lineRef{newPath, domain.LineOnNewSide, newLine}] = text
				newLine, newLeft = newLine+1, newLeft-1
			}
			continue
		}
		if name, ok := strings.CutPrefix(row, "--- "); ok {
			oldPath = sidePath(name, "a/")
		} else if name, ok := strings.CutPrefix(row, "+++ "); ok {
			newPath = sidePath(name, "b/")
			if newPath == "" {
				newPath = oldPath
			}
			if oldPath == "" {
				oldPath = newPath
			}
		} else if ranges, ok := strings.CutPrefix(row, "@@ -"); ok {
			before, after, _ := strings.Cut(ranges, " +")
			after, _, _ = strings.Cut(after, " @@")
			oldLine, oldLeft = span(before)
			newLine, newLeft = span(after)
		}
	}
	return lines
}

func sidePath(name, prefix string) string {
	name = strings.TrimRight(name, "\t\r")
	if unquoted, err := strconv.Unquote(name); err == nil && strings.HasPrefix(name, `"`) {
		name = unquoted
	}
	if name == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(name, prefix)
}

func span(text string) (start, count int) {
	first, rest, counted := strings.Cut(text, ",")
	start, _ = strconv.Atoi(first)
	count = 1
	if counted {
		count, _ = strconv.Atoi(rest)
	}
	return start, count
}
