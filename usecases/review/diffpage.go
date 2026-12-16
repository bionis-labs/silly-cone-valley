package review

import (
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultPageLines = 300
	maxPageLines     = 600
	maxPageBytes     = 24000
)

func fileSection(text, path string) (string, bool) {
	header := "diff --git a/" + path + " b/" + path
	var section []string
	inside := false
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			inside = line == header
		}
		if inside {
			section = append(section, line)
		}
	}
	return strings.Join(section, "\n"), len(section) > 0
}

func pageOf(text string, offset, limit int) (DiffPage, error) {
	if offset < 0 || limit < 0 {
		return DiffPage{}, fmt.Errorf("%w: offset and limit cannot be negative", domain.ErrInvalid)
	}
	if limit == 0 {
		limit = defaultPageLines
	}
	limit = min(limit, maxPageLines)
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
		lines = nil
	}
	page := DiffPage{Offset: offset, Total: len(lines)}
	if offset >= len(lines) {
		return page, nil
	}
	var b strings.Builder
	for _, line := range lines[offset:min(offset+limit, len(lines))] {
		line = clipLine(line)
		if page.Lines > 0 && b.Len()+len(line)+1 > maxPageBytes {
			break
		}
		b.WriteString(line + "\n")
		page.Lines++
	}
	page.Text = b.String()
	page.More = offset+page.Lines < len(lines)
	return page, nil
}

func clipLine(line string) string {
	if len(line) <= maxPageBytes/4 {
		return line
	}
	return strings.ToValidUTF8(line[:maxPageBytes/4], "") + fmt.Sprintf(" [line cut at %d bytes]", maxPageBytes/4)
}
