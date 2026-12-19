package domain

import (
	"encoding/hex"
	"slices"
	"strings"
)

var ownerThemes = []string{"system", "night", "daylight"}

type OwnerColours struct {
	primary string
	accent  string
	theme   string
}

func ParseOwnerColours(primary, accent, theme string) (OwnerColours, error) {
	p, err := parseHexColour("primary", primary)
	if err != nil {
		return OwnerColours{}, err
	}
	a, err := parseHexColour("accent", accent)
	if err != nil {
		return OwnerColours{}, err
	}
	if !slices.Contains(ownerThemes, theme) {
		return OwnerColours{}, invalid("theme", "a theme is system, night or daylight")
	}
	return OwnerColours{primary: p, accent: a, theme: theme}, nil
}

func (c OwnerColours) Primary() string { return c.primary }

func (c OwnerColours) Accent() string { return c.accent }

func (c OwnerColours) Theme() string { return c.theme }

func parseHexColour(field, value string) (string, error) {
	digits, ok := strings.CutPrefix(value, "#")
	if _, err := hex.DecodeString(digits); err != nil || !ok || len(digits) != 6 {
		return "", invalid(field, "a colour is written as #rrggbb")
	}
	return strings.ToLower(value), nil
}
