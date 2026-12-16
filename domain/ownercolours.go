package domain

import (
	"encoding/hex"
	"strings"
)

type OwnerColours struct {
	primary string
	accent  string
}

func ParseOwnerColours(primary, accent string) (OwnerColours, error) {
	p, err := parseHexColour("primary", primary)
	if err != nil {
		return OwnerColours{}, err
	}
	a, err := parseHexColour("accent", accent)
	if err != nil {
		return OwnerColours{}, err
	}
	return OwnerColours{primary: p, accent: a}, nil
}

func (c OwnerColours) Primary() string { return c.primary }

func (c OwnerColours) Accent() string { return c.accent }

func parseHexColour(field, value string) (string, error) {
	digits, ok := strings.CutPrefix(value, "#")
	if _, err := hex.DecodeString(digits); err != nil || !ok || len(digits) != 6 {
		return "", invalid(field, "a colour is written as #rrggbb")
	}
	return strings.ToLower(value), nil
}
