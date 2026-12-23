package settings_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
)

func defaults() settings.Facts {
	return settings.Facts{
		Models:         settings.Models{Host: "opus", Builder: "sonnet", Reviewer: "opus", Fast: "haiku", Deep: "opus"},
		Windows:        settings.Windows{Builder: 200000},
		BuilderMemory:  true,
		ReviewerMemory: true,
		BuilderCompact: true,
		Breakers:       true,
		Standup:        settings.Standup{At: 9 * 60},
		Team:           "host",
		LogLevel:       "INFO",
	}
}

func valuesOf(entries []settings.Entry) map[string]string {
	values := map[string]string{}
	for _, e := range entries {
		values[e.Variable] = e.Value
	}
	return values
}

var closedList = []string{
	"SCV_MODEL_HOST", "SCV_MODEL_BUILDER", "SCV_MODEL_REVIEWER", "SCV_MODEL_FAST", "SCV_MODEL_DEEP",
	"SCV_WINDOW_HOST", "SCV_WINDOW_BUILDER", "SCV_WINDOW_REVIEWER",
	"SCV_BUILDER_MEMORY", "SCV_REVIEWER_MEMORY", "SCV_RESEARCH_MEMORY", "SCV_BUILDER_COMPACT",
	"SCV_BREAKERS",
	"SCV_CHROME",
	"SCV_CLI_UPDATES",
	"SCV_SKILL_UPDATES",
	"SCV_STANDUP_AT", "SCV_QUIET_HOURS", "SCV_STANDUP_LEDE",
	"SCV_MAX_LIVE",
	"SCV_TEAM", "SCV_DEFAULT_RUNTIME",
	"SCV_LOG_LEVEL",
}

func TestEntries_HoldTheClosedListOfVariablesAndNoOther(t *testing.T) {
	var got []string
	keys := map[string]bool{}
	for _, e := range settings.New(defaults(), nil).Entries() {
		got = append(got, e.Variable)
		require.NotEmpty(t, e.Group, e.Variable)
		require.NotEmpty(t, e.Label, e.Variable)
		require.False(t, keys[e.Key], "key %s is unique", e.Key)
		keys[e.Key] = true
	}

	require.Equal(t, closedList, got)
}

func TestEntries_StateEveryValueTheWayTheOwnerWouldSetIt(t *testing.T) {
	tests := []struct {
		name   string
		change func(*settings.Facts)
		want   map[string]string
	}{
		{"the defaults", func(*settings.Facts) {}, map[string]string{
			"SCV_MODEL_HOST": "opus", "SCV_MODEL_FAST": "haiku", "SCV_WINDOW_HOST": "The CLI's own window", "SCV_WINDOW_BUILDER": "200000 tokens",
			"SCV_BUILDER_MEMORY": "on", "SCV_RESEARCH_MEMORY": "off", "SCV_BREAKERS": "on", "SCV_CHROME": "off", "SCV_CLI_UPDATES": "off", "SCV_SKILL_UPDATES": "off",
			"SCV_STANDUP_AT": "09:00", "SCV_QUIET_HOURS": "none", "SCV_STANDUP_LEDE": "on", "SCV_TEAM": "host", "SCV_LOG_LEVEL": "info",
			"SCV_MAX_LIVE": "no limit",
		}},
		{"everything changed", func(f *settings.Facts) {
			f.Models.Host = "sonnet"
			f.Windows.Host = 150000
			f.BuilderMemory, f.ReviewerMemory, f.ResearchMemory, f.BuilderCompact = false, false, true, false
			f.Breakers = false
			f.Chrome = true
			f.CLIUpdates = true
			f.SkillUpdates = true
			f.Standup = settings.Standup{At: 7*60 + 5, NoLede: true, Quiet: true, QuietFrom: 22 * 60, QuietTo: 6*60 + 30}
			f.Team = "full"
			f.LogLevel = "DEBUG"
			f.MaxLive = 6
		}, map[string]string{
			"SCV_MODEL_HOST": "sonnet", "SCV_WINDOW_HOST": "150000 tokens", "SCV_BUILDER_MEMORY": "off", "SCV_REVIEWER_MEMORY": "off",
			"SCV_RESEARCH_MEMORY": "on", "SCV_BUILDER_COMPACT": "off", "SCV_BREAKERS": "off", "SCV_CHROME": "on", "SCV_CLI_UPDATES": "on", "SCV_SKILL_UPDATES": "on",
			"SCV_STANDUP_AT": "07:05", "SCV_QUIET_HOURS": "22:00-06:30", "SCV_STANDUP_LEDE": "off", "SCV_TEAM": "full", "SCV_LOG_LEVEL": "debug",
			"SCV_MAX_LIVE": "6",
		}},
		{"standups off", func(f *settings.Facts) { f.Standup.Off = true }, map[string]string{"SCV_STANDUP_AT": "off"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			facts := defaults()
			tt.change(&facts)

			got := valuesOf(settings.New(facts, nil).Entries())

			for variable, want := range tt.want {
				require.Equal(t, want, got[variable], variable)
			}
		})
	}
}

func TestEntries_ChromeIsAnEditableBrowserSettingAfterSafety(t *testing.T) {
	entries := settings.New(defaults(), nil).Entries()

	at := slices.IndexFunc(entries, func(e settings.Entry) bool { return e.Key == "chrome" })

	require.Positive(t, at)
	require.Equal(t, "Safety", entries[at-1].Group)
	require.Equal(t, settings.Entry{Group: "Browser", Key: "chrome", Label: "Use my Chrome", Value: "off", Variable: "SCV_CHROME", Source: settings.FromDefault, Editable: true, Input: "off"}, entries[at])
}

func TestEntries_UpdatingTheCLIsIsAnEditableSettingAfterTheBrowser(t *testing.T) {
	facts := defaults()
	facts.CLIUpdates = true
	entries := settings.New(facts, nil).Entries()

	at := slices.IndexFunc(entries, func(e settings.Entry) bool { return e.Key == "cli_updates" })

	require.Positive(t, at)
	require.Equal(t, "Browser", entries[at-1].Group)
	require.Equal(t, settings.Entry{Group: "Updates", Key: "cli_updates", Label: "Update CLIs automatically", Value: "on", Variable: "SCV_CLI_UPDATES", Source: settings.FromDefault, Editable: true, Input: "on"}, entries[at])
}

func TestEntries_UpdatingTheSkillsIsAnEditableSettingAfterTheCLIs(t *testing.T) {
	facts := defaults()
	facts.SkillUpdates = true
	entries := settings.New(facts, nil).Entries()

	at := slices.IndexFunc(entries, func(e settings.Entry) bool { return e.Key == "skill_updates" })

	require.Positive(t, at)
	require.Equal(t, "cli_updates", entries[at-1].Key)
	require.Equal(t, settings.Entry{Group: "Updates", Key: "skill_updates", Label: "Update skills automatically", Value: "on", Variable: "SCV_SKILL_UPDATES", Source: settings.FromDefault, Editable: true, Input: "on"}, entries[at])
}
