package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func models(explicit ...string) domain.ModelTable {
	set := func(name string) bool {
		for _, e := range explicit {
			if e == name {
				return true
			}
		}
		return false
	}
	return domain.ModelTable{
		Host:     domain.ModelSetting{Model: "opus", Explicit: set("host")},
		Builder:  domain.ModelSetting{Model: "sonnet", Explicit: set("builder")},
		Reviewer: domain.ModelSetting{Model: "opus", Explicit: set("reviewer")},
		Fast:     domain.ModelSetting{Model: "haiku", Explicit: set("fast")},
		Deep:     domain.ModelSetting{Model: "opus-deep", Explicit: set("deep")},
	}
}

func TestParseModelTier_AcceptsFastAndDeepOnly(t *testing.T) {
	for _, ok := range []string{"fast", "deep"} {
		tier, err := domain.ParseModelTier(ok)
		require.NoError(t, err)
		require.Equal(t, ok, tier.String())
		require.True(t, tier.Set())
	}
	for _, bad := range []string{"", "default", "Fast", "DEEP", "slow", " fast", "fast ", "opus"} {
		_, err := domain.ParseModelTier(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, "%q", bad)
	}
	none, err := domain.RestoreModelTier("")
	require.NoError(t, err)
	require.False(t, none.Set())
	_, err = domain.RestoreModelTier("medium")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestResolveModel_PersonaThenRoleThenDefault(t *testing.T) {
	cases := []struct {
		name     string
		tier     domain.ModelTier
		role     domain.Role
		table    domain.ModelTable
		model    string
		source   domain.ModelSource
		setting  domain.ModelGroup
		settingK string
	}{
		{"a fast tier wins over the role", domain.ModelTierFast, domain.RoleReviewer, models("reviewer"), "haiku", domain.ModelFromPersona, domain.ModelGroupFast, "model_fast"},
		{"a deep tier wins over the role", domain.ModelTierDeep, domain.RoleBuilder, models("builder"), "opus-deep", domain.ModelFromPersona, domain.ModelGroupDeep, "model_deep"},
		{"a tier wins even when nothing else was set", domain.ModelTierDeep, domain.RoleHost, models(), "opus-deep", domain.ModelFromPersona, domain.ModelGroupDeep, "model_deep"},
		{"the host uses the host setting when the owner set it", domain.ModelTierNone, domain.RoleHost, models("host"), "opus", domain.ModelFromRole, domain.ModelGroupHost, "model_host"},
		{"the host uses the default when nothing was set", domain.ModelTierNone, domain.RoleHost, models(), "opus", domain.ModelFromDefault, domain.ModelGroupHost, "model_host"},
		{"the reviewer follows the reviewer setting", domain.ModelTierNone, domain.RoleReviewer, models("reviewer", "builder"), "opus", domain.ModelFromRole, domain.ModelGroupReviewer, "model_reviewer"},
		{"a builder follows the builder setting", domain.ModelTierNone, domain.RoleBuilder, models("builder"), "sonnet", domain.ModelFromRole, domain.ModelGroupBuilder, "model_builder"},
		{"the architect shares the builder group", domain.ModelTierNone, domain.RoleArchitect, models(), "sonnet", domain.ModelFromDefault, domain.ModelGroupBuilder, "model_builder"},
		{"a role with no job of its own shares the builder group", domain.ModelTierNone, domain.RoleLegal, models("builder"), "sonnet", domain.ModelFromRole, domain.ModelGroupBuilder, "model_builder"},
		{"the researcher shares the builder group", domain.ModelTierNone, domain.RoleResearcher, models(), "sonnet", domain.ModelFromDefault, domain.ModelGroupBuilder, "model_builder"},
		{"another role's setting does not count", domain.ModelTierNone, domain.RoleBuilder, models("host", "reviewer"), "sonnet", domain.ModelFromDefault, domain.ModelGroupBuilder, "model_builder"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := domain.ResolveModel(domain.Model{}, c.tier, c.role, c.table)

			require.Equal(t, domain.EffectiveModel{Model: c.model, Source: c.source, Setting: c.setting}, got)
			require.Equal(t, c.settingK, got.Setting.SettingKey())
		})
	}
}

func TestChooseRunModel_ThePersonasTierReplacesThePlannedModelUnlessTheEnginePinnedIt(t *testing.T) {
	table := models()
	cases := []struct {
		name    string
		tier    domain.ModelTier
		planned string
		pinned  bool
		want    string
	}{
		{"no tier keeps the planned model", domain.ModelTierNone, "sonnet", false, "sonnet"},
		{"a fast tier replaces it", domain.ModelTierFast, "sonnet", false, "haiku"},
		{"a deep tier replaces it", domain.ModelTierDeep, "haiku", false, "opus-deep"},
		{"a pinned model is never replaced by a fast tier", domain.ModelTierFast, "opus", true, "opus"},
		{"a pinned model is never replaced by a deep tier", domain.ModelTierDeep, "haiku", true, "haiku"},
		{"a tier fills in a run that planned no model", domain.ModelTierDeep, "", false, "opus-deep"},
		{"no tier and no plan stays empty so the caller's default applies", domain.ModelTierNone, "", false, ""},
	}
	for _, c := range cases {
		require.Equal(t, c.want, domain.ChooseRunModel(domain.Model{}, c.tier, c.planned, c.pinned, table), c.name)
	}
	require.Equal(t, "sonnet", domain.ChooseRunModel(domain.Model{}, domain.ModelTierDeep, "sonnet", false, domain.ModelTable{}), "a table with no model for the tier leaves the planned one")
}

func TestPersona_SetModelWritesOneEventWithBothSidesAndNothingWhenUnchanged(t *testing.T) {
	_, celeste := withCeleste(t)
	require.False(t, celeste.ModelTier().Set())

	deep, events, err := celeste.SetModel(domain.ModelTierDeep, domain.Model{}, teamAt)
	require.NoError(t, err)
	require.Equal(t, domain.ModelTierDeep, deep.ModelTier())
	require.Equal(t, []domain.Event{domain.PersonaModelSet{PersonaID: "celeste", To: domain.ModelTierDeep, At: teamAt}}, events)
	require.False(t, celeste.ModelTier().Set(), "the original is not changed")

	_, again, err := deep.SetModel(domain.ModelTierDeep, domain.Model{}, teamAt)
	require.NoError(t, err)
	require.Empty(t, again)

	fast, events, err := deep.SetModel(domain.ModelTierFast, domain.Model{}, teamAt)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.PersonaModelSet{PersonaID: "celeste", From: domain.ModelTierDeep, To: domain.ModelTierFast, At: teamAt}}, events)

	cleared, events, err := fast.SetModel(domain.ModelTierNone, domain.Model{}, teamAt)
	require.NoError(t, err)
	require.False(t, cleared.ModelTier().Set())
	require.Equal(t, []domain.Event{domain.PersonaModelSet{PersonaID: "celeste", From: domain.ModelTierFast, At: teamAt}}, events)
}

func TestParseModelName_TakesOnlyTheClosedShapeSoANameIsNeverAFlagOrShellText(t *testing.T) {
	for _, good := range []string{"haiku", "opus", "claude-sonnet-4-5-20250929", "opus[1m]", "us.anthropic.claude-opus-4_1", "0x", strings.Repeat("a", 64)} {
		name, err := domain.ParseModelName(good)
		require.NoError(t, err, good)
		require.Equal(t, good, name.String())
		require.Equal(t, name, domain.RestoreModelName(good))
	}
	for _, bad := range []string{"", "-p", "--model", ".x", "_x", "[x", "]x", "opus 4", " opus", "opus\t", "opus\n", "a/b", "a\\b", "a;b", "$(x)", "`x`", "a'b", "a\"b", "é", "ｏｐｕｓ", "a\u200bb", strings.Repeat("a", 65)} {
		_, err := domain.ParseModelName(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, "%q", bad)
		require.False(t, domain.RestoreModelName(bad).Set(), "a stored name of another shape reads as none: %q", bad)
	}
}

func TestResolveModel_ANamedModelWinsOverTheTierAndTheRole(t *testing.T) {
	name := domain.RestoreModelName("claude-haiku-4-5")

	got := domain.ResolveModel(name, domain.ModelTierDeep, domain.RoleBuilder, models("builder"))

	require.Equal(t, domain.EffectiveModel{Model: "claude-haiku-4-5", Source: domain.ModelFromPersona}, got)
	require.Empty(t, got.Setting.SettingKey(), "a named model comes from no engine setting")
}

func TestChooseRunModel_ANamedModelReplacesThePlannedModelUnlessTheEnginePinnedIt(t *testing.T) {
	name := domain.RestoreModelName("claude-haiku-4-5")

	require.Equal(t, "claude-haiku-4-5", domain.ChooseRunModel(name, domain.ModelTierNone, "sonnet", false, models()))
	require.Equal(t, "claude-haiku-4-5", domain.ChooseRunModel(name, domain.ModelTierDeep, "", false, models()))
	require.Equal(t, "opus", domain.ChooseRunModel(name, domain.ModelTierNone, "opus", true, models()), "a pinned model stays")
}

func TestPersona_ANamedModelAndATierAreAlternativesAndBothAtOnceIsRefused(t *testing.T) {
	_, celeste := withCeleste(t)
	name := domain.RestoreModelName("claude-haiku-4-5")

	deep, _, err := celeste.SetModel(domain.ModelTierDeep, domain.Model{}, teamAt)
	require.NoError(t, err)
	named, events, err := deep.SetModel(domain.ModelTierNone, name, teamAt)
	require.NoError(t, err)
	require.Equal(t, name, named.ModelName())
	require.False(t, named.ModelTier().Set())
	require.Equal(t, []domain.Event{domain.PersonaModelSet{PersonaID: "celeste", From: domain.ModelTierDeep, Name: name, At: teamAt}}, events)
	_, again, err := named.SetModel(domain.ModelTierNone, name, teamAt)
	require.NoError(t, err)
	require.Empty(t, again)

	_, _, both := celeste.SetModel(domain.ModelTierFast, name, teamAt)
	require.ErrorIs(t, both, domain.ErrInvalid)

	restored, err := domain.RestorePersona(named.Snapshot())
	require.NoError(t, err)
	require.Equal(t, named, restored)
}

func TestPersona_AnyPersonaMayHaveATierIncludingTheHostAndAPackPersona(t *testing.T) {
	team, _ := withCeleste(t)
	for _, p := range team {
		changed, events, err := p.SetModel(domain.ModelTierFast, domain.Model{}, teamAt)
		require.NoError(t, err, p.ID())
		require.Len(t, events, 1, p.ID())
		require.Equal(t, domain.ModelTierFast, changed.ModelTier(), p.ID())
	}
}

func TestPersona_SetNotesEnabledWritesOneEventAndNothingWhenUnchanged(t *testing.T) {
	_, celeste := withCeleste(t)
	require.True(t, celeste.NotesEnabled(), "notes are on until the owner switches them off")

	_, same, err := celeste.SetNotesEnabled(true, teamAt)
	require.NoError(t, err)
	require.Empty(t, same)

	off, events, err := celeste.SetNotesEnabled(false, teamAt)
	require.NoError(t, err)
	require.False(t, off.NotesEnabled())
	require.Equal(t, []domain.Event{domain.PersonaMemorySet{PersonaID: "celeste", NotesEnabled: false, At: teamAt}}, events)

	on, events, err := off.SetNotesEnabled(true, teamAt)
	require.NoError(t, err)
	require.True(t, on.NotesEnabled())
	require.Equal(t, []domain.Event{domain.PersonaMemorySet{PersonaID: "celeste", NotesEnabled: true, At: teamAt}}, events)
}

func TestPersona_TheTierAndTheNotesSwitchSurviveASnapshotRoundTrip(t *testing.T) {
	_, celeste := withCeleste(t)
	deep, _, _ := celeste.SetModel(domain.ModelTierDeep, domain.Model{}, teamAt)
	quiet, _, _ := deep.SetNotesEnabled(false, teamAt)

	restored, err := domain.RestorePersona(quiet.Snapshot())

	require.NoError(t, err)
	require.Equal(t, quiet, restored)
	require.Equal(t, domain.ModelTierDeep, restored.ModelTier())
	require.False(t, restored.NotesEnabled())
}
