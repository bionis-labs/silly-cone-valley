package domain

import (
	"maps"
	"slices"
	"strconv"
	"time"
)

type LiveSettings struct {
	Models       ModelTable
	MaxLive      int
	NoBreakers   bool
	Chrome       bool
	CLIUpdates   bool
	SkillUpdates bool

	DefaultRuntime RuntimeKind
}

type LiveKey string

const (
	LiveModelFast LiveKey = "model_fast"
	LiveModelDeep LiveKey = "model_deep"
	LiveMaxLive   LiveKey = "max_live"
	LiveBreakers  LiveKey = "breakers"
	LiveChrome    LiveKey = "chrome"

	LiveCLIUpdates     LiveKey = "cli_updates"
	LiveSkillUpdates   LiveKey = "skill_updates"
	LiveDefaultRuntime LiveKey = "default_runtime"
)

var liveKeys = []LiveKey{LiveModelFast, LiveModelDeep, LiveMaxLive, LiveBreakers, LiveChrome, LiveCLIUpdates, LiveSkillUpdates, LiveDefaultRuntime}

func LiveKeys() []LiveKey { return slices.Clone(liveKeys) }

func ParseLiveKey(s string) (LiveKey, error) {
	if key := LiveKey(s); slices.Contains(liveKeys, key) {
		return key, nil
	}
	return "", invalid("key", "must be model_fast, model_deep, max_live, breakers, chrome, cli_updates, skill_updates or default_runtime")
}

func ParseLiveValue(key LiveKey, raw string) (string, error) {
	switch key {
	case LiveModelFast, LiveModelDeep:
		name, err := ParseModelName(raw)
		return name.String(), err
	case LiveMaxLive:
		runs, err := strconv.Atoi(raw)
		if err != nil || runs < 0 {
			return "", invalid("value", "must be 0 (no limit) or a whole number of runs")
		}
		return strconv.Itoa(runs), nil
	case LiveBreakers, LiveChrome, LiveCLIUpdates, LiveSkillUpdates:
		if raw != "on" && raw != "off" {
			return "", invalid("value", "must be on or off")
		}
		return raw, nil
	case LiveDefaultRuntime:
		kind, err := ParseRuntimeKind(raw)
		return string(kind), err
	}
	return "", invalid("key", "must be model_fast, model_deep, max_live, breakers, chrome, cli_updates, skill_updates or default_runtime")
}

type LiveOverrides struct{ values map[LiveKey]string }

func NewLiveOverrides(values map[string]string) (LiveOverrides, error) {
	o := LiveOverrides{}
	for raw, value := range values {
		key, err := ParseLiveKey(raw)
		if err != nil {
			return LiveOverrides{}, err
		}
		if o, err = o.With(key, &value); err != nil {
			return LiveOverrides{}, err
		}
	}
	return o, nil
}

type SettingsChanged struct {
	Key  LiveKey
	From string
	To   string
	At   time.Time
}

func (SettingsChanged) EventName() string { return "settings.changed" }

func (e SettingsChanged) OccurredAt() time.Time { return e.At }

func (o LiveOverrides) Change(key LiveKey, raw *string, at time.Time) (LiveOverrides, []SettingsChanged, error) {
	next, err := o.With(key, raw)
	if err != nil {
		return o, nil, err
	}
	from, _ := o.Value(key)
	to, _ := next.Value(key)
	if from == to {
		return o, nil, nil
	}
	return next, []SettingsChanged{{Key: key, From: from, To: to, At: at}}, nil
}

func (o LiveOverrides) With(key LiveKey, raw *string) (LiveOverrides, error) {
	next := maps.Clone(o.values)
	if raw == nil {
		delete(next, key)
		return LiveOverrides{values: next}, nil
	}
	value, err := ParseLiveValue(key, *raw)
	if err != nil {
		return o, err
	}
	if next == nil {
		next = map[LiveKey]string{}
	}
	next[key] = value
	return LiveOverrides{values: next}, nil
}

func (o LiveOverrides) Value(key LiveKey) (string, bool) {
	value, ok := o.values[key]
	return value, ok
}

func (o LiveOverrides) Values() map[string]string {
	out := make(map[string]string, len(o.values))
	for key, value := range o.values {
		out[string(key)] = value
	}
	return out
}

func (o LiveOverrides) Apply(base LiveSettings) LiveSettings {
	if model, ok := o.values[LiveModelFast]; ok {
		base.Models.Fast = ModelSetting{Model: model, Explicit: true}
	}
	if model, ok := o.values[LiveModelDeep]; ok {
		base.Models.Deep = ModelSetting{Model: model, Explicit: true}
	}
	if runs, ok := o.values[LiveMaxLive]; ok {
		base.MaxLive, _ = strconv.Atoi(runs)
	}
	if kind, ok := o.values[LiveDefaultRuntime]; ok {
		base.DefaultRuntime = RuntimeKind(kind)
	}
	if breakers, ok := o.values[LiveBreakers]; ok {
		base.NoBreakers = breakers == "off"
	}
	if chrome, ok := o.values[LiveChrome]; ok {
		base.Chrome = chrome == "on"
	}
	if updates, ok := o.values[LiveCLIUpdates]; ok {
		base.CLIUpdates = updates == "on"
	}
	if updates, ok := o.values[LiveSkillUpdates]; ok {
		base.SkillUpdates = updates == "on"
	}
	return base
}
