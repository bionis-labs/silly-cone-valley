package domain

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	AutoApprovalRule     = "project auto-approval"
	defaultAutoItems     = 12
	defaultAutoHold      = 30 * time.Second
	maxAutoHold          = time.Hour
	maxAutoTitleEcho     = 60
	autoApprovalNotePart = "Approved automatically by "
)

var sizeRank = map[Size]int{SizeS: 1, SizeM: 2, SizeL: 3, SizeXL: 4}

var kindOrder = []TaskKind{KindCode, KindDocument, KindResearch}

type AutoApprovalSettingsInput struct {
	On          bool
	MaxItems    int
	MaxSize     string
	Kinds       []string
	HoldSeconds int
}

type AutoApprovalSettings struct {
	on       bool
	maxItems int
	maxSize  Size
	kinds    []TaskKind
	hold     time.Duration
}

func DefaultAutoApproval() AutoApprovalSettings {
	return AutoApprovalSettings{on: true, maxItems: defaultAutoItems, maxSize: SizeL, kinds: slices.Clone(kindOrder), hold: defaultAutoHold}
}

func ParseAutoApprovalSettings(in AutoApprovalSettingsInput) (AutoApprovalSettings, error) {
	if in.MaxItems < 1 || in.MaxItems > maxPlanItems {
		return AutoApprovalSettings{}, invalid("max_items", "must be 1 to "+strconv.Itoa(maxPlanItems))
	}
	if longest := int(maxAutoHold / time.Second); in.HoldSeconds < 0 || in.HoldSeconds > longest {
		return AutoApprovalSettings{}, invalid("hold_seconds", "must be 0 to "+strconv.Itoa(longest))
	}
	hold := time.Duration(in.HoldSeconds) * time.Second
	size, err := ParseSize(in.MaxSize)
	if err != nil {
		return AutoApprovalSettings{}, invalid("max_size", "must be S, M or L")
	}
	switch {
	case len(in.Kinds) == 0 && in.On:
		return AutoApprovalSettings{}, invalid("kinds", "pick at least one kind, or turn auto-approval off")
	case len(in.Kinds) == 0:
		return AutoApprovalSettings{}, invalid("kinds", "pick at least one kind, so the limits are ready when auto-approval is turned on")
	}
	var kinds []TaskKind
	for _, text := range in.Kinds {
		kind, err := ParseTaskKind(text)
		switch {
		case text == "" || err != nil:
			return AutoApprovalSettings{}, invalid("kinds", "must be code, document or research")
		case slices.Contains(kinds, kind):
			return AutoApprovalSettings{}, invalid("kinds", "names "+text+" twice")
		}
		kinds = append(kinds, kind)
	}
	slices.SortFunc(kinds, func(a, b TaskKind) int { return slices.Index(kindOrder, a) - slices.Index(kindOrder, b) })
	return AutoApprovalSettings{on: in.On, maxItems: in.MaxItems, maxSize: size, kinds: kinds, hold: hold}, nil
}

func (s AutoApprovalSettings) On() bool { return s.on }

func (s AutoApprovalSettings) MaxItems() int { return s.maxItems }

func (s AutoApprovalSettings) MaxSize() Size { return s.maxSize }

func (s AutoApprovalSettings) Kinds() []TaskKind { return slices.Clone(s.kinds) }

func (s AutoApprovalSettings) Hold() time.Duration { return s.hold }

func (s AutoApprovalSettings) KeepingHoldOf(current AutoApprovalSettings) AutoApprovalSettings {
	s.hold = current.hold
	return s
}

func (s AutoApprovalSettings) Same(other AutoApprovalSettings) bool {
	return s.on == other.on && s.maxItems == other.maxItems && s.maxSize == other.maxSize && slices.Equal(s.kinds, other.kinds) && s.hold == other.hold
}

func (s AutoApprovalSettings) Input() AutoApprovalSettingsInput {
	kinds := make([]string, len(s.kinds))
	for i, kind := range s.kinds {
		kinds[i] = kind.String()
	}
	return AutoApprovalSettingsInput{On: s.on, MaxItems: s.maxItems, MaxSize: s.maxSize.String(), Kinds: kinds, HoldSeconds: int(s.hold / time.Second)}
}

func WidensAutoApproval(before, after AutoApprovalSettings) bool {
	switch {
	case !after.on:
		return false
	case !before.on, after.maxItems > before.maxItems, sizeRank[after.maxSize] > sizeRank[before.maxSize]:
		return true
	}
	return slices.ContainsFunc(after.kinds, func(kind TaskKind) bool { return !slices.Contains(before.kinds, kind) })
}

type AutoApprovalCase struct {
	Plan      PlanInput
	Settings  AutoApprovalSettings
	FirstPlan bool
	Replan    bool
	Floor     []Persona
}

type AutoApprovalVerdict struct {
	checked bool
	reason  string
	hold    time.Duration
}

func (v AutoApprovalVerdict) Checked() bool { return v.checked }

func (v AutoApprovalVerdict) Qualifies() bool { return v.checked && v.reason == "" }

func (v AutoApprovalVerdict) Reason() string { return v.reason }

func AutoApproval(c AutoApprovalCase) AutoApprovalVerdict {
	return AutoApprovalVerdict{checked: true, reason: firstAutoApprovalRefusal(c), hold: c.Settings.hold}
}

func firstAutoApprovalRefusal(c AutoApprovalCase) string {
	switch {
	case !c.Settings.on:
		return "Auto-approval is off for this project"
	case c.FirstPlan:
		return "This is the first plan for this project, and the first plan always waits for you"
	case c.Replan:
		return "This plan was made again after you sent one back, and a plan made again always waits for you"
	}
	plan, err := ParsePlan(c.Plan)
	if err != nil {
		return "The plan did not pass validation"
	}
	if missing := missingHires(plan.TeamNeeds(), c.Floor); len(missing) > 0 {
		return teamNeedRefusal(missing[0], c.Floor)
	}
	return itemsRefusal(planWords, plan.Items(), c.Settings, c.Floor)
}

type refusalWords struct{ subject, noun string }

var (
	planWords      = refusalWords{subject: "The plan", noun: "plan"}
	amendmentWords = refusalWords{subject: "The change", noun: "change"}
)

func itemsRefusal(words refusalWords, items []PlanItem, settings AutoApprovalSettings, floor []Persona) string {
	if len(items) > settings.maxItems {
		return fmt.Sprintf("%s has %d items; this project allows up to %d", words.subject, len(items), settings.maxItems)
	}
	for _, item := range items {
		if sizeRank[item.Size()] > sizeRank[settings.maxSize] {
			return fmt.Sprintf("%s is size %s; this project allows up to %s", echoTitle(item), item.Size(), settings.maxSize)
		}
	}
	for _, item := range items {
		if !slices.Contains(settings.kinds, item.Kind()) {
			return fmt.Sprintf("%s is a %s task; this project allows only %s", echoTitle(item), item.Kind(), kindList(settings.kinds))
		}
	}
	for _, item := range items {
		if heldBy(floor, item.Role()) == 0 {
			return fmt.Sprintf("%s has %s task and nobody on the floor is %s; hiring is your call, so the %s waits for you", words.subject, item.Role().Indefinite(), item.Role().Indefinite(), words.noun)
		}
	}
	for _, item := range items {
		for _, consult := range item.Review().Consults() {
			if heldBy(floor, consult.Role()) == 0 {
				return fmt.Sprintf("%s asks %s for a consult and nobody on the floor is %s; hiring is your call, so the %s waits for you", echoTitle(item), consult.Role().Indefinite(), consult.Role().Indefinite(), words.noun)
			}
		}
	}
	return ""
}

func teamNeedRefusal(need TeamNeed, floor []Persona) string {
	return fmt.Sprintf("The plan asks for %d %s and the floor has %d; hiring is your call, so the plan waits for you", need.count, plural(need.role.String(), need.count), heldBy(floor, need.role))
}

func plural(word string, n int) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

func echoTitle(item PlanItem) string {
	return strconv.Quote(strings.TrimSpace(ClipRunes(FlatLine(item.Contract().Title().String()), maxAutoTitleEcho)))
}

func kindList(kinds []TaskKind) string {
	names := make([]string, len(kinds))
	for i, kind := range kinds {
		names[i] = kind.String()
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func AutoApprovalNote(plan Plan, host Name) string {
	items := plan.Items()
	sizes := make([]string, len(items))
	for i, item := range items {
		sizes[i] = item.Size().String()
	}
	count, sized := strconv.Itoa(len(items))+" items", "sizes"
	if len(items) == 1 {
		count, sized = "1 item", "size"
	}
	return fmt.Sprintf("%s%s: %s, %s %s, rule: %s", autoApprovalNotePart, host, count, sized, strings.Join(sizes, " "), AutoApprovalRule)
}

func AmendmentApproval(added []PlanItem, settings AutoApprovalSettings, floor []Persona) AutoApprovalVerdict {
	reason := "Auto-approval is off for this project"
	if settings.on {
		reason = itemsRefusal(amendmentWords, added, settings, floor)
	}
	return AutoApprovalVerdict{checked: true, reason: reason, hold: settings.hold}
}
