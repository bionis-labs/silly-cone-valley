package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseClaudeVersion_ReadsTheFirstWordOfWhatTheCLIPrints(t *testing.T) {
	for output, want := range map[string]string{
		"2.1.332 (Claude Code)":      "2.1.332",
		"2.1.332 (Claude Code)\n":    "2.1.332",
		"  10.20.300  ":              "10.20.300",
		"0.0.0":                      "0.0.0",
		"2.1.333\n(Claude Code)\r\n": "2.1.333",
	} {
		v, err := domain.ParseClaudeVersion(output)

		require.NoError(t, err, output)
		require.Equal(t, want, v.String(), output)
	}
}

func TestParseClaudeVersion_RefusesAnythingThatIsNotThreeNumbers(t *testing.T) {
	for _, output := range []string{
		"", "   ", "\n", "claude", "2.1", "2.1.", ".1.2", "2..3", "2.1.3.4", "2.1.x", "v2.1.332", "2.1.332-beta", "2.1.+3", "+2.1.3", "-2.1.3", "2.-1.3", "2.1.-3", "a.b.c", "2,1,332", "Claude Code 2.1.332", "99999999999999999999.1.1",
	} {
		_, err := domain.ParseClaudeVersion(output)

		require.Error(t, err, output)
	}
}

func TestClaudeVersion_CompareOrdersByMajorThenMinorThenPatch(t *testing.T) {
	parse := func(s string) domain.ClaudeVersion {
		v, err := domain.ParseClaudeVersion(s)
		require.NoError(t, err)
		return v
	}
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"2.1.332", "2.1.332", 0},
		{"2.1.331", "2.1.332", -1},
		{"2.1.333", "2.1.332", 1},
		{"2.2.0", "2.1.332", 1},
		{"3.0.0", "2.1.332", 1},
		{"2.0.999", "2.1.0", -1},
		{"1.9.9", "2.0.0", -1},
		{"2.1.9", "2.1.10", -1},
	} {
		require.Equal(t, c.want, parse(c.a).Compare(parse(c.b)), c.a+" vs "+c.b)
		require.Equal(t, -c.want, parse(c.b).Compare(parse(c.a)), c.b+" vs "+c.a)
	}
}

func TestJudgeRuntime_EveryStateAndWhetherItBlocks(t *testing.T) {
	for name, c := range map[string]struct {
		probe  domain.RuntimeProbe
		state  domain.RuntimeState
		blocks bool
		found  string
		reason string
	}{
		"the tested release, signed in":        {domain.RuntimeProbe{VersionOutput: "2.1.332 (Claude Code)", SignIn: domain.SignedIn}, domain.RuntimeOK, false, "2.1.332", ""},
		"a later patch of the tested minor":    {domain.RuntimeProbe{VersionOutput: "2.1.333 (Claude Code)", SignIn: domain.SignedIn}, domain.RuntimeOK, false, "2.1.333", ""},
		"a far later patch of the minor":       {domain.RuntimeProbe{VersionOutput: "2.1.999", SignIn: domain.SignedIn}, domain.RuntimeOK, false, "2.1.999", ""},
		"signed in is unknown":                 {domain.RuntimeProbe{VersionOutput: "2.1.332", SignIn: domain.SignInUnknown}, domain.RuntimeOK, false, "2.1.332", ""},
		"a newer minor":                        {domain.RuntimeProbe{VersionOutput: "2.2.0", SignIn: domain.SignedIn}, domain.RuntimeNewerMinor, false, "2.2.0", ""},
		"a newer major with the tested minor":  {domain.RuntimeProbe{VersionOutput: "3.1.0", SignIn: domain.SignedIn}, domain.RuntimeNewerMinor, false, "3.1.0", ""},
		"a newer major":                        {domain.RuntimeProbe{VersionOutput: "3.0.0", SignIn: domain.SignedIn}, domain.RuntimeNewerMinor, false, "3.0.0", ""},
		"a newer minor, signed in unknown":     {domain.RuntimeProbe{VersionOutput: "2.2.0"}, domain.RuntimeNewerMinor, false, "2.2.0", ""},
		"missing":                              {domain.RuntimeProbe{Missing: true}, domain.RuntimeMissing, true, "", "Claude Code was not found"},
		"missing wins over any other fact":     {domain.RuntimeProbe{Missing: true, VersionOutput: "2.1.332", SignIn: domain.SignedOut}, domain.RuntimeMissing, true, "", "Claude Code was not found"},
		"one patch too old":                    {domain.RuntimeProbe{VersionOutput: "2.1.331 (Claude Code)", SignIn: domain.SignedIn}, domain.RuntimeTooOld, true, "2.1.331", "Claude Code 2.1.331 is older than 2.1.332"},
		"an older minor":                       {domain.RuntimeProbe{VersionOutput: "2.0.999", SignIn: domain.SignedIn}, domain.RuntimeTooOld, true, "2.0.999", "Claude Code 2.0.999 is older than 2.1.332"},
		"an older major":                       {domain.RuntimeProbe{VersionOutput: "1.9.9", SignIn: domain.SignedIn}, domain.RuntimeTooOld, true, "1.9.9", "Claude Code 1.9.9 is older than 2.1.332"},
		"too old wins over signed out":         {domain.RuntimeProbe{VersionOutput: "2.1.331", SignIn: domain.SignedOut}, domain.RuntimeTooOld, true, "2.1.331", "Claude Code 2.1.331 is older than 2.1.332"},
		"garbage output":                       {domain.RuntimeProbe{VersionOutput: "command not found: claude", SignIn: domain.SignedIn}, domain.RuntimeUnknownVersion, true, "", "Claude Code printed a version this app cannot read (command not found: claude)"},
		"empty output":                         {domain.RuntimeProbe{VersionOutput: "", SignIn: domain.SignedIn}, domain.RuntimeUnknownVersion, true, "", "the version of Claude Code could not be read"},
		"unknown version wins over signed out": {domain.RuntimeProbe{VersionOutput: "?", SignIn: domain.SignedOut}, domain.RuntimeUnknownVersion, true, "", "Claude Code printed a version this app cannot read (?)"},
		"signed out":                           {domain.RuntimeProbe{VersionOutput: "2.1.332", SignIn: domain.SignedOut}, domain.RuntimeNotSignedIn, true, "2.1.332", "Claude Code is not signed in"},
		"signed out on a newer minor":          {domain.RuntimeProbe{VersionOutput: "2.2.0", SignIn: domain.SignedOut}, domain.RuntimeNotSignedIn, true, "2.2.0", "Claude Code is not signed in"},
	} {
		check := domain.JudgeRuntime(c.probe)

		require.Equal(t, c.state, check.State(), name)
		require.Equal(t, c.blocks, check.Blocks(), name)
		require.Equal(t, c.found, check.Found(), name)
		require.Equal(t, c.reason, check.Reason(), name)
		require.True(t, check.Checked(), name)
	}
}

func TestRuntimeCheck_TheZeroValueIsUncheckedAndBlocks(t *testing.T) {
	var check domain.RuntimeCheck

	require.False(t, check.Checked())
	require.True(t, check.Blocks())
	require.Equal(t, "the Claude Code check has not run yet", check.Reason())
	require.Empty(t, check.Found())
}

func TestClaudeVersions_TheMinimumIsTheOldestReleaseShownToHonourThePlainSetupAndTheTestedOneIsTheLatestRun(t *testing.T) {
	require.Equal(t, "2.1.332", domain.MinimumClaude.String())
	require.Equal(t, "2.1.335", domain.TestedClaude.String())
}

func TestJudgeRuntime_AVersionItCannotReadCarriesOnlyTheFirstLineAsPlainAsciiCutShort(t *testing.T) {
	for name, c := range map[string]struct{ output, printed string }{
		"a suffix":                 {"2.1.333-beta (Claude Code)\n", "2.1.333-beta (Claude Code)"},
		"a line before the number": {"Update available!\n2.1.333 (Claude Code)\n", "Update available!"},
		"blank lines first":        {"\n\n  \nnot a version\nsecond\n", "not a version"},
		"control and non-ASCII":    {"v2\x1b[31m.1\u00e9\u202e.3\x00\n", "v2[31m.1.3"},
		"cut to forty":             {strings.Repeat("x", 100), strings.Repeat("x", 40)},
		"nothing at all":           {"\n \t\n", ""},
	} {
		check := domain.JudgeRuntime(domain.RuntimeProbe{VersionOutput: c.output})

		require.Equal(t, domain.RuntimeUnknownVersion, check.State(), name)
		require.Equal(t, c.printed, check.Printed(), name)
		if c.printed == "" {
			require.Equal(t, "the version of Claude Code could not be read", check.Reason(), name)
		} else {
			require.Equal(t, "Claude Code printed a version this app cannot read ("+c.printed+")", check.Reason(), name)
		}
	}
}

func TestJudgeRuntime_OnlyAnUnreadableVersionPrintsAnything(t *testing.T) {
	for _, output := range []string{"2.1.332", "2.1.331", "2.2.0"} {
		require.Empty(t, domain.JudgeRuntime(domain.RuntimeProbe{VersionOutput: output, SignIn: domain.SignedOut}).Printed(), output)
	}
}

func TestJudgeRuntime_RemembersTheBinaryAndWhetherTheLoginWasSeen(t *testing.T) {
	signedIn := domain.JudgeRuntime(domain.RuntimeProbe{Binary: "/opt/homebrew/bin/claude", VersionOutput: "2.1.332", SignIn: domain.SignedIn})
	unknown := domain.JudgeRuntime(domain.RuntimeProbe{Binary: "claude", VersionOutput: "2.1.332"})
	missing := domain.JudgeRuntime(domain.RuntimeProbe{Binary: "claude", Missing: true})

	require.Equal(t, "/opt/homebrew/bin/claude", signedIn.Binary())
	require.True(t, signedIn.SignedIn())
	require.Equal(t, "claude", unknown.Binary())
	require.False(t, unknown.SignedIn(), "a login nobody saw is not a positive one")
	require.Equal(t, "claude", missing.Binary())
	require.False(t, missing.SignedIn())
}

func TestCodexModelFor_ATierPicksTheListedModelOrLeavesCodexItsDefault(t *testing.T) {
	free := []domain.ListedModel{{ID: "gpt-6-luna", Default: true}, {ID: "gpt-5.6-luna"}}
	paid := []domain.ListedModel{{ID: "gpt-6.2-sol", Default: true}, {ID: "gpt-6.2-astra"}, {ID: "gpt-6.1-terra"}, {ID: "gpt-6-luna"}}
	cases := []struct {
		name   string
		tier   domain.ModelTier
		models []domain.ListedModel
		want   string
	}{
		{"no tier takes terra", domain.ModelTierNone, paid, "gpt-6.1-terra"},
		{"fast takes luna", domain.ModelTierFast, paid, "gpt-6-luna"},
		{"deep takes sol, never astra", domain.ModelTierDeep, paid, "gpt-6.2-sol"},
		{"fast on a free account takes luna", domain.ModelTierFast, free, "gpt-6-luna"},
		{"deep with no sol falls to terra", domain.ModelTierDeep, []domain.ListedModel{{ID: "gpt-6.1-terra"}, {ID: "gpt-6-luna"}}, "gpt-6.1-terra"},
		{"deep with no sol or terra falls to luna", domain.ModelTierDeep, free, "gpt-6-luna"},
		{"no tier with no terra falls to luna", domain.ModelTierNone, free, "gpt-6-luna"},
		{"nothing listed leaves the default", domain.ModelTierFast, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, domain.CodexModelFor(c.tier, c.models))
		})
	}
}

func TestCodexModelFor_ThePickIsTheNewestVersionOfTheFamily(t *testing.T) {
	models := []domain.ListedModel{{ID: "gpt-6.1-sol"}, {ID: "gpt-6.2-sol"}, {ID: "gpt-6-sol"}}
	require.Equal(t, "gpt-6.2-sol", domain.CodexModelFor(domain.ModelTierDeep, models))
}

func TestClaudeFallbacks_AMissingModelFallsOneFamilyDownThroughAliases(t *testing.T) {
	require.Equal(t, []string{"sonnet", "haiku"}, domain.ClaudeFallbacks("opus"))
	require.Equal(t, []string{"sonnet", "haiku"}, domain.ClaudeFallbacks("claude-opus-5-5"))
	require.Equal(t, []string{"haiku"}, domain.ClaudeFallbacks("sonnet"))
	require.Empty(t, domain.ClaudeFallbacks("haiku"))
}

func TestAntigravityModelFor_CarbonIsDeepNeonIsMidAndHydrogenIsFastWithTheNewestVersionAtMediumEffort(t *testing.T) {
	all := []domain.ListedModel{{ID: "gemini-4-neon-high"}, {ID: "gemini-4-neon-medium"}, {ID: "gemini-4-carbon-medium"}, {ID: "gemini-4-carbon-high"}, {ID: "gemini-4-hydrogen-medium"}, {ID: "gemini-pro-orchestrator-neon"}, {ID: "claude-opus-5-5-medium"}}
	cases := []struct {
		name   string
		tier   domain.ModelTier
		models []domain.ListedModel
		want   string
	}{
		{"deep is carbon", domain.ModelTierDeep, all, "gemini-4-carbon-medium"},
		{"mid is neon", domain.ModelTierNone, all, "gemini-4-neon-medium"},
		{"fast is hydrogen", domain.ModelTierFast, all, "gemini-4-hydrogen-medium"},
		{"deep without carbon falls to neon", domain.ModelTierDeep, []domain.ListedModel{{ID: "gemini-4-neon-medium"}, {ID: "gemini-4-hydrogen-medium"}}, "gemini-4-neon-medium"},
		{"deep with only hydrogen falls to hydrogen", domain.ModelTierDeep, []domain.ListedModel{{ID: "gemini-4-hydrogen-low"}}, "gemini-4-hydrogen-low"},
		{"mid without neon falls to hydrogen", domain.ModelTierNone, []domain.ListedModel{{ID: "gemini-4-hydrogen-medium"}}, "gemini-4-hydrogen-medium"},
		{"a family without a medium effort takes what it has", domain.ModelTierFast, []domain.ListedModel{{ID: "gemini-4-hydrogen-xhigh"}, {ID: "gemini-4-neon-medium"}}, "gemini-4-hydrogen-xhigh"},
		{"the newest version wins", domain.ModelTierDeep, []domain.ListedModel{{ID: "gemini-4-carbon-medium"}, {ID: "gemini-5-carbon-medium"}, {ID: "gemini-4-neon-medium"}}, "gemini-5-carbon-medium"},
		{"the orchestrator and other vendors are never picked", domain.ModelTierNone, []domain.ListedModel{{ID: "gemini-pro-orchestrator-neon"}, {ID: "claude-sonnet-5-5-medium"}}, ""},
		{"nothing listed", domain.ModelTierDeep, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, domain.AntigravityModelFor(c.tier, c.models))
		})
	}
}

func TestJudgeRuntime_AnotherRuntimeNeedsOnlyAReadableVersionAndASignIn(t *testing.T) {
	check := domain.JudgeRuntime(domain.RuntimeProbe{Kind: domain.RuntimeAntigravity, VersionOutput: "1.5.30", SignIn: domain.SignedOut})
	require.Equal(t, domain.RuntimeNotSignedIn, check.State())
	require.Equal(t, "Antigravity is not signed in", check.Reason())
	require.Equal(t, domain.RuntimeOK, domain.JudgeRuntime(domain.RuntimeProbe{Kind: domain.RuntimeAntigravity, VersionOutput: "1.5.30", SignIn: domain.SignedIn}).State())
	require.Equal(t, "Antigravity was not found", domain.JudgeRuntime(domain.RuntimeProbe{Kind: domain.RuntimeAntigravity, Missing: true}).Reason())
}
