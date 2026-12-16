package domain

import "slices"

const MaxDeskProps = 4

type DeskProp string

const (
	PropPlant    DeskProp = "plant"
	PropMug      DeskProp = "mug"
	PropLamp     DeskProp = "lamp"
	PropFigurine DeskProp = "figurine"
	PropFrame    DeskProp = "frame"
	PropStickers DeskProp = "stickers"
	PropBooks    DeskProp = "books"
)

var deskPropList = []DeskProp{PropPlant, PropMug, PropLamp, PropFigurine, PropFrame, PropStickers, PropBooks}

func DeskPropList() []DeskProp { return slices.Clone(deskPropList) }

type DeskProps struct{ ids []DeskProp }

func ParseDeskProps(ids []string) (DeskProps, error) {
	if len(ids) > MaxDeskProps {
		return DeskProps{}, invalid("props", "A desk holds at most 4 props.")
	}
	chosen := make([]DeskProp, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(deskPropList, DeskProp(id)) {
			return DeskProps{}, invalid("props", "That is not one of the desk props.")
		}
		if slices.Contains(chosen, DeskProp(id)) {
			return DeskProps{}, invalid("props", "A desk prop can be picked once.")
		}
		chosen = append(chosen, DeskProp(id))
	}
	slices.SortFunc(chosen, func(a, b DeskProp) int { return slices.Index(deskPropList, a) - slices.Index(deskPropList, b) })
	return DeskProps{ids: nilIfEmpty(chosen)}, nil
}

const maxStoredDeskProps = 16

func RestoreDeskProps(ids []string) DeskProps {
	kept := make([]DeskProp, 0, len(ids))
	for _, id := range ids {
		if len(kept) == maxStoredDeskProps {
			break
		}
		if slugShaped(id) && !slices.Contains(kept, DeskProp(id)) {
			kept = append(kept, DeskProp(id))
		}
	}
	return DeskProps{ids: nilIfEmpty(kept)}
}

func slugShaped(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for _, r := range s {
		if !isIDRune(r) {
			return false
		}
	}
	return true
}

func (p DeskProps) IDs() []string {
	if len(p.ids) == 0 {
		return nil
	}
	out := make([]string, len(p.ids))
	for i, id := range p.ids {
		out[i] = string(id)
	}
	return out
}

func (p DeskProps) Len() int { return len(p.ids) }

func (p DeskProps) Equal(other DeskProps) bool { return slices.Equal(p.ids, other.ids) }
