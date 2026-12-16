package roster_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func TestSetJobTitle_StoresTheTitleWritesOneEventAndTheViewCarriesIt(t *testing.T) {
	svc, store, _ := teamService(t)

	view, err := svc.SetJobTitle(t.Context(), "celeste", "  Chief of Vibes ")

	require.NoError(t, err)
	require.Equal(t, "Chief of Vibes", view.JobTitle)
	list, err := svc.List(t.Context())
	require.NoError(t, err)
	var found string
	for _, p := range list.Personas {
		if p.ID == "celeste" {
			found = p.JobTitle
		}
	}
	require.Equal(t, "Chief of Vibes", found)
	entries, err := store.After(t.Context(), 15, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2, "the creation and the title")
	require.Equal(t, domain.PersonaTitleSet{PersonaID: "celeste", JobTitle: mustTitleOf(t, "Chief of Vibes"), At: entries[1].Event.OccurredAt()}, entries[1].Event)
}

func mustTitleOf(t *testing.T, s string) domain.JobTitle {
	t.Helper()
	title, err := domain.ParseJobTitle(s)
	require.NoError(t, err)
	return title
}

func TestSetJobTitle_ABlankTitleClearsItAndTheSameTitleTwiceWritesOnce(t *testing.T) {
	svc, store, _ := teamService(t)
	_, err := svc.SetJobTitle(t.Context(), "celeste", "Chief of Vibes")
	require.NoError(t, err)
	_, err = svc.SetJobTitle(t.Context(), "celeste", "Chief of Vibes")
	require.NoError(t, err)

	cleared, err := svc.SetJobTitle(t.Context(), "celeste", "   ")

	require.NoError(t, err)
	require.Empty(t, cleared.JobTitle)
	entries, err := store.After(t.Context(), 15, 10)
	require.NoError(t, err)
	require.Len(t, entries, 3, "creation, title, cleared")
}

func TestSetJobTitle_TitlesThePackPeopleAndTheHostAndNeverChangesAName(t *testing.T) {
	svc, _, _ := teamService(t)

	for _, id := range []string{"richard", "erlich"} {
		before, err := svc.Get(t.Context(), id)
		require.NoError(t, err)
		view, err := svc.SetJobTitle(t.Context(), id, "Head of Snacks")
		require.NoError(t, err, id)
		require.Equal(t, "Head of Snacks", view.JobTitle, id)
		require.Equal(t, before.Name, view.Name, id)
		require.False(t, view.Custom, id)
	}
}

func TestSetJobTitle_RefusesWithASentenceAndWritesNothing(t *testing.T) {
	svc, store, _ := teamService(t)

	for name, in := range map[string]string{
		"too long":   "A title that is far too long to fit on a desk nameplate",
		"joiner":     "Chief\u200dVibes",
		"hidden":     "Chief\u202eVibes",
		"two spaces": "Chief  Vibes",
	} {
		_, err := svc.SetJobTitle(t.Context(), "richard", in)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	_, unknown := svc.SetJobTitle(t.Context(), "nobody", "Chief of Vibes")
	require.ErrorIs(t, unknown, domain.ErrNotFound)
	_, badID := svc.SetJobTitle(t.Context(), "Not An Id", "Chief of Vibes")
	require.ErrorIs(t, badID, domain.ErrInvalid)

	entries, err := store.After(t.Context(), 15, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1, "only the creation")
}

func TestSetDeskProps_StoresTheChoiceInThePickersOrderAndTheSameChoiceTwiceWritesOnce(t *testing.T) {
	svc, store, _ := teamService(t)

	view, err := svc.SetDeskProps(t.Context(), "celeste", []string{"books", "plant"})
	require.NoError(t, err)
	require.Equal(t, []string{"plant", "books"}, view.DeskProps)
	_, err = svc.SetDeskProps(t.Context(), "celeste", []string{"plant", "books"})
	require.NoError(t, err)

	cleared, err := svc.SetDeskProps(t.Context(), "celeste", nil)
	require.NoError(t, err)
	require.Empty(t, cleared.DeskProps)
	entries, err := store.After(t.Context(), 15, 10)
	require.NoError(t, err)
	require.Len(t, entries, 3, "creation, props, cleared")
	require.IsType(t, domain.PersonaPropsSet{}, entries[1].Event)
}

func TestSetDeskProps_DressesThePackPeopleAndTheHost(t *testing.T) {
	svc, _, _ := teamService(t)
	for _, id := range []string{"richard", "erlich"} {
		view, err := svc.SetDeskProps(t.Context(), id, []string{"mug"})
		require.NoError(t, err, id)
		require.Equal(t, []string{"mug"}, view.DeskProps, id)
	}
}

func TestSetDeskProps_RefusesUnknownDuplicateAndTooManyAndWritesNothing(t *testing.T) {
	svc, store, _ := teamService(t)

	for name, in := range map[string][]string{
		"unknown":   {"rocket"},
		"duplicate": {"mug", "mug"},
		"five":      {"plant", "mug", "lamp", "figurine", "frame"},
	} {
		_, err := svc.SetDeskProps(t.Context(), "richard", in)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	_, unknown := svc.SetDeskProps(t.Context(), "nobody", []string{"mug"})
	require.ErrorIs(t, unknown, domain.ErrNotFound)

	entries, err := store.After(t.Context(), 15, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestATitleAndPropsSurviveSendingSomeoneHomeAndHiringThemBack(t *testing.T) {
	svc, _, _ := teamService(t)
	_, err := svc.SetJobTitle(t.Context(), "dinesh", "Chief of Vibes")
	require.NoError(t, err)
	_, err = svc.SetDeskProps(t.Context(), "dinesh", []string{"lamp"})
	require.NoError(t, err)

	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	list, err := svc.List(t.Context())
	require.NoError(t, err)
	var away *string
	for _, h := range list.Hirable {
		if h.ID == "dinesh" {
			title := h.JobTitle
			away = &title
			require.Equal(t, []string{"lamp"}, h.DeskProps, "the hire list carries them too")
		}
	}
	require.NotNil(t, away)
	require.Equal(t, "Chief of Vibes", *away)

	back, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	require.Equal(t, "Chief of Vibes", back.JobTitle)
	require.Equal(t, []string{"lamp"}, back.DeskProps)
}
