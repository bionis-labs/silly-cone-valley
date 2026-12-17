package domain

import (
	"strings"
	"unicode/utf8"
)

const (
	maxSlugLength = 48
	idLabelLength = 8
)

var accentFold = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ñ", "n", "ç", "c", "ß", "ss",
)

func slugOf(text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	var b strings.Builder
	gap := true
	for _, r := range accentFold.Replace(strings.ToLower(first)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			gap = false
		case !gap:
			b.WriteByte('-')
			gap = true
		}
	}
	slug := strings.TrimSuffix(b.String(), "-")
	if len(slug) <= maxSlugLength {
		return slug
	}
	slug = slug[:maxSlugLength]
	if cut := strings.LastIndexByte(slug, '-'); cut > 0 && utf8.RuneCountInString(slug[:cut]) >= 8 {
		slug = slug[:cut]
	}
	return strings.Trim(slug, "-")
}

func goalBranchOf(id GoalID, brief Brief) Branch {
	slug := slugOf(brief.String())
	if slug == "" {
		return id.Branch()
	}
	label := string(id)
	if len(label) > idLabelLength {
		label = label[:idLabelLength]
	}
	branch, err := ParseBranch(branchPrefix + slug + "-" + label)
	if err != nil {
		return id.Branch()
	}
	return branch
}
