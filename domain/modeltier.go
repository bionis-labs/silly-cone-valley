package domain

import "strings"

type ModelTier struct{ value string }

var (
	ModelTierNone = ModelTier{}
	ModelTierFast = ModelTier{value: "fast"}
	ModelTierDeep = ModelTier{value: "deep"}
)

func ParseModelTier(s string) (ModelTier, error) {
	switch s {
	case "fast":
		return ModelTierFast, nil
	case "deep":
		return ModelTierDeep, nil
	}
	return ModelTierNone, invalid("tier", "must be fast or deep")
}

func RestoreModelTier(s string) (ModelTier, error) {
	if s == "" {
		return ModelTierNone, nil
	}
	return ParseModelTier(s)
}

func (t ModelTier) String() string { return t.value }

func ParseModelName(s string) (Model, error) {
	if s == "" || len(s) > maxModelLength || !isModelNameStart(s[0]) || strings.ContainsFunc(s, func(r rune) bool { return !isModelNameRune(r) }) {
		return Model{}, invalid("model", "must be 1 to 64 letters, digits, dots, dashes, underscores or square brackets, starting with a letter or a digit")
	}
	return Model{value: s}, nil
}

func RestoreModelName(s string) Model {
	name, err := ParseModelName(s)
	if err != nil {
		return Model{}
	}
	return name
}

func (m Model) Set() bool { return m.value != "" }

func isModelNameStart(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func isModelNameRune(r rune) bool {
	return r < 0x80 && isModelNameStart(byte(r)) || strings.ContainsRune(".-_[]", r)
}

func (t ModelTier) Set() bool { return t != ModelTierNone }

type ModelSetting struct {
	Model    string
	Explicit bool
}

type ModelGroup string

const (
	ModelGroupHost     ModelGroup = "host"
	ModelGroupBuilder  ModelGroup = "builder"
	ModelGroupReviewer ModelGroup = "reviewer"
	ModelGroupFast     ModelGroup = "fast"
	ModelGroupDeep     ModelGroup = "deep"
)

func ModelGroupOf(role Role) ModelGroup {
	switch role {
	case RoleHost:
		return ModelGroupHost
	case RoleReviewer:
		return ModelGroupReviewer
	}
	return ModelGroupBuilder
}

func (g ModelGroup) SettingKey() string {
	if g == "" {
		return ""
	}
	return "model_" + string(g)
}

type ModelTable struct {
	Host     ModelSetting
	Builder  ModelSetting
	Reviewer ModelSetting
	Fast     ModelSetting
	Deep     ModelSetting
}

func (t ModelTable) Of(group ModelGroup) ModelSetting {
	switch group {
	case ModelGroupHost:
		return t.Host
	case ModelGroupReviewer:
		return t.Reviewer
	case ModelGroupFast:
		return t.Fast
	case ModelGroupDeep:
		return t.Deep
	}
	return t.Builder
}

func (t ModelTier) group() ModelGroup {
	if t == ModelTierFast {
		return ModelGroupFast
	}
	return ModelGroupDeep
}

type ModelSource string

const (
	ModelFromPersona ModelSource = "persona"
	ModelFromRole    ModelSource = "role"
	ModelFromDefault ModelSource = "default"
)

type EffectiveModel struct {
	Model   string
	Source  ModelSource
	Setting ModelGroup
}

func ResolveModel(name Model, tier ModelTier, role Role, table ModelTable) EffectiveModel {
	if name.Set() {
		return EffectiveModel{Model: name.String(), Source: ModelFromPersona}
	}
	if tier.Set() {
		group := tier.group()
		return EffectiveModel{Model: table.Of(group).Model, Source: ModelFromPersona, Setting: group}
	}
	group := ModelGroupOf(role)
	setting := table.Of(group)
	source := ModelFromDefault
	if setting.Explicit {
		source = ModelFromRole
	}
	return EffectiveModel{Model: setting.Model, Source: source, Setting: group}
}

func ChooseRunModel(name Model, tier ModelTier, planned string, pinned bool, table ModelTable) string {
	if pinned {
		return planned
	}
	if name.Set() {
		return name.String()
	}
	if !tier.Set() {
		return planned
	}
	if model := table.Of(tier.group()).Model; model != "" {
		return model
	}
	return planned
}
