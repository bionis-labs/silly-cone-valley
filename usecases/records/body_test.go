package records_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestBody_AnswersTheEntryAndTheBodyOfAWrittenRecordByteForByteWithoutAskingForItsHistory(t *testing.T) {
	r := newRig(t)
	r.start(t)
	view, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)

	content, err := r.svc.Body(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, researchBody(t), content.Body)
	require.Equal(t, domain.RecordResearch, content.Type)
	require.Equal(t, taskOneUUID, content.Item)
	require.Equal(t, view.Author, content.Author)
	require.NotEmpty(t, content.Author)
	require.Equal(t, view.Project, content.Project)
	require.NotEmpty(t, content.Project)
	require.Equal(t, domain.RecordAccepted, content.Status)
}

func TestBody_TheTypeAndTheItemAreThoseOfTheFileThatWasReadAndNotOfTheCatalogueEntryOfEarlier(t *testing.T) {
	r := newRig(t)
	r.start(t)
	view, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)
	file := r.v.files[view.ID+".md"]
	front := file.Front()
	swapped, err := domain.ParseRecord(domain.RecordInput{
		ID: view.ID, Type: "research", Title: "Retitled", Status: "accepted", Author: "laurie", Item: "22222222-2222-4222-8222-222222222222", Run: "none",
		Created: front.Created.Format(time.RFC3339), Updated: front.Updated.Format(time.RFC3339), Untrusted: "true", Body: "swapped after the catalogue was built",
	})
	require.NoError(t, err)
	r.v.mu.Lock()
	r.v.files[view.ID+".md"] = swapped
	r.v.mu.Unlock()

	content, err := r.svc.Body(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "22222222-2222-4222-8222-222222222222", content.Item, "the item that goes with the body that was returned")
	require.Equal(t, "swapped after the catalogue was built", content.Body)
}

func TestBody_AContextThatEndsWhileTheFileIsBeingReadIsItsErrorAndNotAnAnswer(t *testing.T) {
	r := newRig(t)
	r.start(t)
	view, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	r.v.onRead = cancel

	content, err := r.svc.Body(ctx, view.ID)

	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, content.Body)
}

func TestBody_AnIDThatIsNotARecordOfTheCatalogueOrNotAnIDAtAllIsNotFoundOrInvalid(t *testing.T) {
	r := newRig(t)
	r.start(t)
	_, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)

	_, err = r.svc.Body(t.Context(), "research/2026-11-27-nothing-here")
	require.ErrorIs(t, err, domain.ErrNotFound)
	for _, id := range []string{"", "../research/x", "research/2026-11-27-compare-rate-limit-libraries.md", "Research/2026-11-27-compare-rate-limit-libraries"} {
		_, err = r.svc.Body(t.Context(), id)

		require.ErrorIs(t, err, domain.ErrInvalid, id)
	}
	_, err = r.svc.Body(t.Context(), "research/2026-11-27-compare-rate-limit-libraries-2")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestBody_AFileTheVaultCannotParseIsNotFoundAndLeaksNoText(t *testing.T) {
	r := newRig(t)
	r.start(t)
	view, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)
	r.v.mu.Lock()
	r.v.broken[view.ID+".md"] = true
	r.v.raw[view.ID+".md"] = "SECRET raw text"
	r.v.mu.Unlock()

	content, err := r.svc.Body(t.Context(), view.ID)

	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Empty(t, content.Body)
}

func TestBody_AFileTheOwnerDeletedIsNotFound(t *testing.T) {
	r := newRig(t)
	r.start(t)
	view, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)
	r.v.remove(view.ID + ".md")

	_, err = r.svc.Body(t.Context(), view.ID)

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestBody_AFileThatSaysItIsANoteIsAnsweredAsANoteWhateverFolderItSitsIn(t *testing.T) {
	r := newRig(t)
	r.start(t)
	view, _, err := r.svc.WriteResearch(t.Context(), research(t))
	require.NoError(t, err)
	front := r.v.files[view.ID+".md"].Front()
	note, err := domain.ParseRecord(domain.RecordInput{
		ID: view.ID, Type: "note", Title: "Retitled", Status: "accepted", Author: "laurie", Item: "none", Run: "none",
		Created: front.Created.Format(time.RFC3339), Updated: front.Updated.Format(time.RFC3339), Body: "a note in the research folder",
	})
	require.NoError(t, err)
	r.v.mu.Lock()
	r.v.files[view.ID+".md"] = note
	r.v.mu.Unlock()

	content, err := r.svc.Body(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, domain.RecordNote, content.Type, "the type that goes with the body that was returned")
}
