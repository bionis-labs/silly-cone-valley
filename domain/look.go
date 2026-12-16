package domain

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"
)

const MaxLookAccessories = 8

var (
	lookStyles = []string{
		"slick", "part", "messy", "spiky", "buzz", "bald", "balding", "quiff", "fringe", "curtains", "curly", "bowl",
		"afro", "flattop", "undercut", "pixie", "shaggy", "bob", "bobpart", "mullet", "emo", "sidebangs", "shoulder", "long", "wavy", "waist", "emolong",
		"ponytail", "pigtails", "braid", "dreads", "sidepony", "bun", "spacebuns", "topknot", "mohawk", "beanie", "cap", "hood",
		"bandana",
	}
	lookOutfits = []string{
		"tee", "hoodie", "ziphoodie", "blazer", "cardigan", "flannel", "vest", "bomber", "turtleneck", "shirt", "polo", "vneck", "sweater", "labcoat", "trackjacket", "apron", "overalls", "tank",
	}
	lookPatterns    = []string{"none", "stripes", "pinstripe", "plaid", "checks"}
	lookBottoms     = []string{"pants", "shorts", "skirt", "miniskirt"}
	lookSplits      = []string{"fb", "lr", "ms", "mixed"}
	lookAccessories = []string{
		"glasses", "round", "shades", "monocle", "3d", "vr", "stubble", "mustache", "goatee", "beard",
		"longbeard", "sideburns", "mask", "bandaid", "blush", "eyepatch", "fawkes", "headset", "mic", "headphones", "headband",
		"earrings", "tie", "bowtie", "scarf", "badge", "necklace", "watch", "print", "emblem", "backpack",
		"brows", "freckles", "cape", "scoutcape", "wings", "tail", "pin", "catears", "bunnyears", "horns", "halo",
		"crown", "antenna", "partyhat", "tophat", "hairbow", "flower", "girhood", "pikachuhood", "strawhat",
	}
)

func LookStyles() []string { return slices.Clone(lookStyles) }

func LookOutfits() []string { return slices.Clone(lookOutfits) }

func LookPatterns() []string { return slices.Clone(lookPatterns) }

func LookBottoms() []string { return slices.Clone(lookBottoms) }

func LookSplits() []string { return slices.Clone(lookSplits) }

func LookAccessories() []string { return slices.Clone(lookAccessories) }

type LookParts struct {
	Skin        string
	Hair        string
	Hair2       string
	Style       string
	Shirt       string
	Outfit      string
	Pattern     string
	Accent      string
	Under       string
	Bottom      string
	Pants       string
	Shoes       string
	Frame       string
	Beard       string
	Beard2      string
	HairSplit   string
	BeardSplit  string
	Accessories []string

	AccessoryColours map[string]string
}

type Look struct{ parts LookParts }

type lookColour struct {
	label    string
	value    func(*LookParts) *string
	required bool
}

var lookColours = []lookColour{
	{"Skin colour", func(p *LookParts) *string { return &p.Skin }, true},
	{"Hair colour", func(p *LookParts) *string { return &p.Hair }, true},
	{"Second hair colour", func(p *LookParts) *string { return &p.Hair2 }, false},
	{"Shirt colour", func(p *LookParts) *string { return &p.Shirt }, true},
	{"Accent colour", func(p *LookParts) *string { return &p.Accent }, false},
	{"Under-layer colour", func(p *LookParts) *string { return &p.Under }, false},
	{"Trousers colour", func(p *LookParts) *string { return &p.Pants }, false},
	{"Shoe colour", func(p *LookParts) *string { return &p.Shoes }, false},
	{"Frame colour", func(p *LookParts) *string { return &p.Frame }, false},
	{"Beard colour", func(p *LookParts) *string { return &p.Beard }, false},
	{"Second beard colour", func(p *LookParts) *string { return &p.Beard2 }, false},
}

type lookChoice struct {
	label    string
	value    func(*LookParts) *string
	allowed  []string
	required bool
}

var lookChoices = []lookChoice{
	{"Hair style", func(p *LookParts) *string { return &p.Style }, lookStyles, true},
	{"Outfit", func(p *LookParts) *string { return &p.Outfit }, lookOutfits, false},
	{"Pattern", func(p *LookParts) *string { return &p.Pattern }, lookPatterns, false},
	{"Bottom", func(p *LookParts) *string { return &p.Bottom }, lookBottoms, false},
	{"Hair split", func(p *LookParts) *string { return &p.HairSplit }, lookSplits, false},
	{"Beard split", func(p *LookParts) *string { return &p.BeardSplit }, lookSplits, false},
}

const maxStoredLookAccessories = 64

func ParseLook(in LookParts) (Look, error) { return buildLook(in, true) }

func RestoreLook(in LookParts) (Look, error) { return buildLook(in, false) }

func buildLook(in LookParts, listed bool) (Look, error) {
	look := LookParts{}
	for _, c := range lookColours {
		raw := strings.TrimSpace(*c.value(&in))
		if raw == "" {
			if c.required {
				return Look{}, invalid("look", c.label+" is needed.")
			}
			continue
		}
		if !isHexColour(raw) {
			return Look{}, invalid("look", c.label+" must look like #aabbcc.")
		}
		*c.value(&look) = strings.ToLower(raw)
	}
	for _, c := range lookChoices {
		raw := strings.TrimSpace(*c.value(&in))
		if raw == "" {
			if c.required {
				return Look{}, invalid("look", c.label+" is needed.")
			}
			continue
		}
		if listed && !slices.Contains(c.allowed, raw) || !listed && !isPieceID(raw) {
			return Look{}, invalid("look", fmt.Sprintf("%s %s is not one the figure has.", c.label, quotedPiece(raw)))
		}
		*c.value(&look) = raw
	}
	acc, err := accessoriesOf(in.Accessories, listed)
	if err != nil {
		return Look{}, err
	}
	look.Accessories = acc
	colours, err := accessoryColoursOf(in.AccessoryColours, acc, listed)
	if err != nil {
		return Look{}, err
	}
	look.AccessoryColours = colours
	return Look{parts: look}, nil
}

func accessoryColoursOf(in map[string]string, picked []string, listed bool) (map[string]string, error) {
	var kept map[string]string
	for _, id := range picked {
		raw, ok := in[id]
		if !ok {
			continue
		}
		raw = strings.TrimSpace(raw)
		if !isHexColour(raw) {
			if listed {
				return nil, invalid("look", fmt.Sprintf("The colour of accessory %s must look like #aabbcc.", quotedPiece(id)))
			}
			continue
		}
		if kept == nil {
			kept = map[string]string{}
		}
		kept[id] = strings.ToLower(raw)
	}
	return kept, nil
}

func accessoriesOf(acc []string, listed bool) ([]string, error) {
	if listed && len(acc) > MaxLookAccessories {
		return nil, invalid("look", fmt.Sprintf("Pick at most %d accessories.", MaxLookAccessories))
	}
	if !listed && len(acc) > maxStoredLookAccessories {
		return nil, invalid("look", "Too many accessories.")
	}
	kept := make([]string, 0, len(acc))
	for i, id := range acc {
		if listed && !slices.Contains(lookAccessories, id) || !listed && !isPieceID(id) {
			return nil, invalid("look", fmt.Sprintf("Accessory %s is not one the figure has.", quotedPiece(id)))
		}
		if slices.Contains(acc[:i], id) {
			if listed {
				return nil, invalid("look", fmt.Sprintf("Accessory %s is listed twice.", quotedPiece(id)))
			}
			continue
		}
		kept = append(kept, id)
	}
	slices.SortStableFunc(kept, func(a, b string) int { return cmp.Compare(accessoryRank(a), accessoryRank(b)) })
	return kept, nil
}

func accessoryRank(id string) int {
	if i := slices.Index(lookAccessories, id); i >= 0 {
		return i
	}
	return len(lookAccessories)
}

func isPieceID(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func quotedPiece(s string) string {
	if utf8.RuneCountInString(s) > 24 {
		s = string([]rune(s)[:24]) + "..."
	}
	return fmt.Sprintf("%q", s)
}

func isHexColour(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func (l Look) IsZero() bool { return l.parts.Skin == "" }

func (l Look) Parts() LookParts {
	parts := l.parts
	parts.Accessories = slices.Clone(l.parts.Accessories)
	parts.AccessoryColours = maps.Clone(l.parts.AccessoryColours)
	return parts
}

func (l Look) Equal(other Look) bool { return reflect.DeepEqual(l.parts, other.parts) }
