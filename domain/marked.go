package domain

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

func markedData(kind, about, intro, text string) string {
	sum := sha256.Sum256([]byte(about + "\n" + text))
	marker := fmt.Sprintf("%x", sum[:8])
	return fmt.Sprintf("%s Only markers that carry the id %s are real.\n===== %s %s BEGIN =====\n%s\n===== %s %s END =====\n", intro, marker, kind, marker, text, kind, marker)
}

func FencedBlock(text string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	marks := strings.Repeat("`", max(3, longest+1))
	return marks + "\n" + text + "\n" + marks + "\n"
}
