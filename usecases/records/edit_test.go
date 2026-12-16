package records_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const noteName = "20261127-093000-limits"

func editRig(t *testing.T) (rig, string, string) {
	t.Helper()
	r := newRig(t)
	id := r.note(t, noteName, "Limits", "See [[decisions/2026-11-27-ship]].", morning)
	r.v.plant(t, decisionInput("decisions/2026-11-27-ship", "Ship it", "Ship.", morning))
	r.start(t)
	return r, id, r.hash(t, id)
}

func (r rig) hash(t *testing.T, id string) string {
	t.Helper()
	detail, err := r.svc.Get(t.Context(), id)
	require.NoError(t, err)
	return detail.BaseHash
}

func TestEdit_ChangesTheTitleAndTheBodyBumpsUpdatedAndCommitsAsTheOwner(t *testing.T) {
	r, id, hash := editRig(t)
	r.clock.Advance(3 * time.Hour)
	r.h.revs = []records.Revision{{Commit: someCommit, At: morning.Add(3 * time.Hour), Author: "owner", Subject: "owner: edited Limits, revised"}}

	edited, err := r.svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: hash, Title: "Limits, revised", Body: "A new body."})

	require.NoError(t, err)
	require.Equal(t, id, edited.ID)
	require.Equal(t, morning.Add(3*time.Hour), edited.Updated)
	require.NotEqual(t, hash, edited.BaseHash)
	require.Equal(t, &r.h.revs[0], edited.Revision)
	require.Equal(t, []records.Commit{{ID: domain.RecordID(id), Author: "owner", Subject: "owner: edited Limits, revised", Item: "none", Run: "none"}}, r.h.commits)
	require.Equal(t, []records.Replacement{{Title: "Limits, revised", Body: "A new body.", Updated: morning.Add(3 * time.Hour)}}, r.v.replaced)
	detail, err := r.svc.Get(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, "Limits, revised", detail.Record.Title)
	require.Equal(t, "A new body.", detail.Body)
	require.Equal(t, edited.BaseHash, detail.BaseHash)
	require.Empty(t, detail.Links, "the link of the old body is gone")
}

func TestEdit_TheCatalogueFollowsTheNewBodiesLinksAndBacklinks(t *testing.T) {
	r, id, hash := editRig(t)
	before, err := r.svc.Get(t.Context(), "decisions/2026-11-27-ship")
	require.NoError(t, err)
	require.Len(t, before.Backlinks, 1)

	_, err = r.svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: hash, Title: "Limits", Body: "No link now."})

	require.NoError(t, err)
	after, err := r.svc.Get(t.Context(), "decisions/2026-11-27-ship")
	require.NoError(t, err)
	require.Empty(t, after.Backlinks)
}

func TestEdit_TheOwnerEditsAResearchRecordAndItStaysUntrustedWithItsSourcesAndTheirOpenedFlags(t *testing.T) {
	r := newRig(t)
	body := comparisonBody(t)
	plantResearch(t, r, reportID, body)
	r.start(t)
	detail, err := r.svc.Get(t.Context(), reportID)
	require.NoError(t, err)
	require.True(t, detail.Editable)
	require.NotEmpty(t, detail.Sources)
	edited := "The owner checked the claims.\n\n" + body[strings.Index(body, "## Sources"):]

	_, err = r.svc.Edit(t.Context(), records.EditInput{ID: reportID, BaseHash: detail.BaseHash, Title: "Compared, checked", Body: edited})

	require.NoError(t, err)
	after, err := r.svc.Get(t.Context(), reportID)
	require.NoError(t, err)
	require.True(t, after.Record.Untrusted)
	require.Equal(t, string(domain.RecordResearch), after.Record.Type)
	require.Equal(t, detail.Sources, after.Sources)
	require.Len(t, r.h.commits, 1)
}

func TestEdit_ARecordFlaggedUntrustedThatIsNotResearchIsEditedAndKeepsTheFlag(t *testing.T) {
	r := newRig(t)
	in := decisionInput("decisions/2026-11-27-flagged", "Flagged", "words", morning)
	in.Untrusted = "true"
	r.v.plant(t, in)
	r.start(t)

	_, err := r.svc.Edit(t.Context(), records.EditInput{ID: in.ID, BaseHash: r.hash(t, in.ID), Title: "Changed", Body: "changed"})

	require.NoError(t, err)
	after, err := r.svc.Get(t.Context(), in.ID)
	require.NoError(t, err)
	require.True(t, after.Record.Untrusted)
}

func TestEdit_AnUnreadableRecordIsReadOnlyAndAMissingOneIsNotFound(t *testing.T) {
	r := newRig(t)
	r.v.broken["decisions/2026-11-27-broken.md"] = true
	r.start(t)

	_, broken := r.svc.Edit(t.Context(), records.EditInput{ID: "decisions/2026-11-27-broken", BaseHash: strings.Repeat("a", 64), Title: "T", Body: "b"})
	_, missing := r.svc.Edit(t.Context(), records.EditInput{ID: "decisions/2026-11-27-gone", BaseHash: strings.Repeat("a", 64), Title: "T", Body: "b"})

	var readOnly *records.ReadOnlyError
	require.ErrorAs(t, broken, &readOnly)
	require.Equal(t, records.ReasonUnreadable, readOnly.Reason)
	require.ErrorIs(t, missing, domain.ErrNotFound)
	require.Empty(t, r.v.replaced)
}

func TestEdit_AChangedFileIsAConflictThatCarriesTheCurrentVersionAndTheCatalogueKeepsTheOldEntry(t *testing.T) {
	r, id, hash := editRig(t)
	r.v.plantAt(t, id+".md", noteInput(id, "Limits by hand", "dinesh", "typed elsewhere", morning.Add(time.Minute)))

	_, err := r.svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: hash, Title: "Mine", Body: "my text"})

	var conflict *records.EditConflict
	require.ErrorAs(t, err, &conflict)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, "typed elsewhere", conflict.Record.Body())
	require.NotEqual(t, hash, conflict.Hash)
	require.Empty(t, r.v.replaced)
	require.Empty(t, r.h.commits)
}

func TestEdit_AFailedCommitStillSavesAndTheAnswerSaysWhy(t *testing.T) {
	r, id, hash := editRig(t)
	r.h.fail = &records.CommitFailure{Reason: "git is busy", Cause: errors.New("index.lock")}

	edited, err := r.svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: hash, Title: "Limits", Body: "saved anyway"})

	require.NoError(t, err)
	require.Equal(t, "git is busy", edited.Uncommitted)
	require.Nil(t, edited.Revision)
	require.Len(t, r.v.replaced, 1)
	detail, err := r.svc.Get(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, "saved anyway", detail.Body)
}

func TestEdit_BadInputIsRefusedWithItsFieldBeforeTheVaultIsTouched(t *testing.T) {
	r, id, hash := editRig(t)
	for field, in := range map[string]records.EditInput{
		"id":        {ID: "decisions/../x", BaseHash: hash, Title: "T", Body: "b"},
		"base_hash": {ID: id, BaseHash: hash[:63], Title: "T", Body: "b"},
		"title":     {ID: id, BaseHash: hash, Title: "one\ntwo", Body: "b"},
		"body":      {ID: id, BaseHash: hash, Title: "T", Body: "a\x00b"},
	} {
		_, err := r.svc.Edit(t.Context(), in)

		var validation *domain.ValidationError
		require.ErrorAs(t, err, &validation, field)
		require.Equal(t, field, validation.Field)
	}
	_, tooBig := r.svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: hash, Title: "T", Body: strings.Repeat("x", domain.MaxRecordEditBodyBytes+1)})
	require.ErrorIs(t, tooBig, domain.ErrTooLarge)
	require.Empty(t, r.v.replaced)
	require.Empty(t, r.h.commits)
}

func TestEdit_ABodyOfExactlyTheCapIsSavedAndWindowsLineEndingsBecomeNewlines(t *testing.T) {
	r, id, hash := editRig(t)

	edited, err := r.svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: hash, Title: "Limits", Body: strings.Repeat("x", domain.MaxRecordEditBodyBytes)})
	require.NoError(t, err)
	_, err = r.svc.Edit(t.Context(), records.EditInput{ID: id, BaseHash: edited.BaseHash, Title: "Limits", Body: "one\r\ntwo\r\n"})

	require.NoError(t, err)
	detail, err := r.svc.Get(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, "one\ntwo", detail.Body)
}
