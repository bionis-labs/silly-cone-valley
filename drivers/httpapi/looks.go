package httpapi

import (
	"bytes"
	"encoding/json/jsontext"

	"golang.org/x/text/unicode/norm"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type lookDTO struct {
	Skin       string            `json:"skin"`
	Hair       string            `json:"hair"`
	Hair2      string            `json:"hair2,omitempty"`
	Style      string            `json:"style"`
	Shirt      string            `json:"shirt"`
	Outfit     string            `json:"outfit,omitempty"`
	Pattern    string            `json:"pattern,omitempty"`
	Accent     string            `json:"accent,omitempty"`
	Under      string            `json:"under,omitempty"`
	Bottom     string            `json:"bottom,omitempty"`
	Pants      string            `json:"pants,omitempty"`
	Shoes      string            `json:"shoes,omitempty"`
	Frame      string            `json:"frame,omitempty"`
	Beard      string            `json:"beard,omitempty"`
	Beard2     string            `json:"beard2,omitempty"`
	HairSplit  string            `json:"hair_split,omitempty"`
	BeardSplit string            `json:"beard_split,omitempty"`
	Acc        []string          `json:"acc"`
	AccColours map[string]string `json:"acc_colours,omitempty"`
}

type personaLookSetData struct {
	PersonaID string   `json:"persona_id"`
	Look      *lookDTO `json:"look"`
}

func lookDTOOf(l domain.Look) *lookDTO {
	if l.IsZero() {
		return nil
	}
	p := l.Parts()
	return &lookDTO{Skin: p.Skin, Hair: p.Hair, Hair2: p.Hair2, Style: p.Style, Shirt: p.Shirt, Outfit: p.Outfit, Pattern: p.Pattern, Accent: p.Accent, Under: p.Under, Bottom: p.Bottom, Pants: p.Pants, Shoes: p.Shoes, Frame: p.Frame, Beard: p.Beard, Beard2: p.Beard2, HairSplit: p.HairSplit, BeardSplit: p.BeardSplit, Acc: p.Accessories, AccColours: p.AccessoryColours}
}

func lookPartsOf(raw jsontext.Value) (*domain.LookParts, error) {
	switch trimmed := bytes.TrimSpace(raw); {
	case len(trimmed) == 0:
		return nil, &domain.ValidationError{Field: "look", Reason: "Send a look, or null to remove it."}
	case string(trimmed) == "null":
		return nil, nil
	}
	var d lookDTO
	if err := decodeStrict(raw, &d); err != nil {
		return nil, &domain.ValidationError{Field: "look", Reason: "The look must be an object with skin, hair, style and shirt, or null."}
	}
	return &domain.LookParts{Skin: d.Skin, Hair: d.Hair, Hair2: d.Hair2, Style: d.Style, Shirt: d.Shirt, Outfit: d.Outfit, Pattern: d.Pattern, Accent: d.Accent, Under: d.Under, Bottom: d.Bottom, Pants: d.Pants, Shoes: d.Shoes, Frame: d.Frame, Beard: d.Beard, Beard2: d.Beard2, HairSplit: d.HairSplit, BeardSplit: d.BeardSplit, Accessories: d.Acc, AccessoryColours: d.AccColours}, nil
}

func titleRef(t domain.JobTitle) *string {
	if t.IsZero() {
		return nil
	}
	text := t.String()
	return &text
}

func titleOf(raw jsontext.Value) (string, error) {
	switch trimmed := bytes.TrimSpace(raw); {
	case len(trimmed) == 0:
		return "", &domain.ValidationError{Field: "title", Reason: "Send a title, or null to remove it."}
	case string(trimmed) == "null":
		return "", nil
	}
	var title string
	if err := decodeStrict(raw, &title); err != nil {
		return "", &domain.ValidationError{Field: "title", Reason: "The title must be text, or null."}
	}
	return norm.NFC.String(title), nil
}

func propsOf(raw jsontext.Value) ([]string, error) {
	switch trimmed := bytes.TrimSpace(raw); {
	case len(trimmed) == 0:
		return nil, &domain.ValidationError{Field: "props", Reason: "Send a list of props, or null to remove them."}
	case string(trimmed) == "null":
		return nil, nil
	}
	var ids []string
	if err := decodeStrict(raw, &ids); err != nil {
		return nil, &domain.ValidationError{Field: "props", Reason: "The props must be a list of prop ids, or null."}
	}
	return ids, nil
}
