package domain

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func boundedText(field, s string, most int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > most || strings.ContainsRune(s, 0) {
		return "", invalid(field, "must be 1 to "+strconv.Itoa(most)+" characters without a NUL character")
	}
	return s, nil
}

func hasDuplicates[T cmp.Ordered](values []T) bool {
	sorted := slices.Sorted(slices.Values(values))
	return len(slices.Compact(sorted)) != len(sorted)
}
