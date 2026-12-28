package httpapi

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestHostCommands_ExistAndNeverIncludeAGuardedOne(t *testing.T) {
	for _, name := range hostCommands {
		require.Contains(t, allCommands(), name)
		require.NotEmpty(t, allCommands()[name].shape, name)
		require.False(t, domain.IsGuarded(name), name)
	}
}

func TestHostDesk_RefusesWhatStaysTheOwners(t *testing.T) {
	desk := NewHostDesk(Options{})
	for _, name := range []string{
		"approval.decide", "confirmation.decide", "ask.answer", "goal.approve", "goal.ship", "task.approve", "phone.pair_allow", "phone.remove",
		"persona.set_chrome", "persona.set_setup", "settings.set", "appearance.set", "project.set_auto_approval", "github.set", "no.such",
	} {
		_, err := desk.Change(t.Context(), name, []byte(`{}`))

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.ErrorContains(t, err, "not something the host can change", name)
	}
}

func TestHostDesk_AWrongPayloadIsAnsweredWithTheRightOne(t *testing.T) {
	_, err := NewHostDesk(Options{}).Change(t.Context(), "persona.hire", []byte(`{"who":"dinesh"}`))

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, `payload must be {"persona_id": "..."`)
}

func TestHostDesk_ReadsTheCommandsAndTheChoices(t *testing.T) {
	desk := NewHostDesk(Options{})

	commands, err := desk.Read(t.Context(), "commands", "")
	require.NoError(t, err)
	require.Contains(t, string(commands), `"persona.set_role":`)
	choices, err := desk.Read(t.Context(), "choices", "")
	require.NoError(t, err)
	for _, part := range []string{`"mohawk"`, `"plant"`, `"reviewer"`, `"goethe"`} {
		require.Contains(t, string(choices), part)
	}

	_, err = desk.Read(t.Context(), "phones", "")
	require.ErrorContains(t, err, "page is one of")
	_, err = desk.Read(t.Context(), "persona", "")
	require.ErrorContains(t, err, "needs an id")
}
