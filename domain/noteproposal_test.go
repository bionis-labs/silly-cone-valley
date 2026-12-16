package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var proposalAt = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

const proposalUUID = "11111111-1111-4111-8111-111111111111"

func aProposal(t *testing.T) domain.NoteProposal {
	t.Helper()
	note, err := domain.ParseNote("Reviews", "Ask for a failing test first.")
	require.NoError(t, err)
	p, events, err := domain.ProposeNote(proposalUUID, "gilfoyle", "run-1", note, proposalAt)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.NoteProposed{ProposalID: proposalUUID, PersonaID: "gilfoyle", RunID: "run-1", Title: "Reviews", Text: "Ask for a failing test first.", At: proposalAt}}, events)
	return p
}

func TestProposeNote_StartsPendingAndWritesNothingElse(t *testing.T) {
	p := aProposal(t)

	require.True(t, p.Pending())
	require.Equal(t, domain.ProposalPending, p.State())
	require.Equal(t, "Reviews", p.Note().Title())
	require.Empty(t, p.Record())
	require.True(t, p.DecidedAt().IsZero())
}

func TestProposeNote_RefusesWhatARecordCouldNotHold(t *testing.T) {
	cases := map[string]struct {
		id, persona, title, text string
	}{
		"a bidi mark in the title":  {proposalUUID, "gilfoyle", "Re‮views", "x"},
		"an id that is not a uuid":  {"not-a-uuid", "gilfoyle", "Reviews", "x"},
		"a persona that is not one": {proposalUUID, "Not A Persona", "Reviews", "x"},
	}
	for name, c := range cases {
		note, err := domain.ParseNote(c.title, c.text)
		if err != nil {
			continue
		}
		_, events, err := domain.ProposeNote(domain.ProposalID(c.id), domain.PersonaID(c.persona), "", note, proposalAt)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
		require.Empty(t, events, name)
	}
}

func TestNoteProposal_AcceptWritesOneEventAndAcceptingAgainChangesNothing(t *testing.T) {
	p := aProposal(t)

	accepted, events, err := p.Accept("personas/gilfoyle/notes/20261203-100000-reviews", proposalAt.Add(time.Minute))
	require.NoError(t, err)
	again, more, err := accepted.Accept("personas/gilfoyle/notes/other", proposalAt.Add(time.Hour))

	require.Equal(t, []domain.Event{domain.NoteAccepted{ProposalID: proposalUUID, PersonaID: "gilfoyle", RecordID: "personas/gilfoyle/notes/20261203-100000-reviews", At: proposalAt.Add(time.Minute)}}, events)
	require.NoError(t, err)
	require.Empty(t, more)
	require.Equal(t, accepted, again)
	require.Equal(t, domain.RecordID("personas/gilfoyle/notes/20261203-100000-reviews"), again.Record())
}

func TestNoteProposal_AcceptNeedsAValidRecordId(t *testing.T) {
	_, events, err := aProposal(t).Accept("", proposalAt)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, events)
}

func TestNoteProposal_AcceptAndRejectAreMutuallyExclusive(t *testing.T) {
	rejected, _, err := aProposal(t).Reject("Too vague.", proposalAt)
	require.NoError(t, err)
	accepted, _, err := aProposal(t).Accept("personas/gilfoyle/notes/x", proposalAt)
	require.NoError(t, err)

	_, events, acceptErr := rejected.Accept("personas/gilfoyle/notes/x", proposalAt)
	require.ErrorIs(t, acceptErr, domain.ErrConflict)
	require.Empty(t, events)
	_, events, rejectErr := accepted.Reject("", proposalAt)
	require.ErrorIs(t, rejectErr, domain.ErrConflict)
	require.Empty(t, events)
	require.Equal(t, domain.ProposalRejected, rejected.State())
	require.Equal(t, domain.ProposalAccepted, accepted.State())
}

func TestNoteProposal_RejectKeepsTheReasonOnceAndRejectingAgainChangesNothing(t *testing.T) {
	rejected, events, err := aProposal(t).Reject("  Too vague.  ", proposalAt)
	require.NoError(t, err)
	again, more, err := rejected.Reject("another", proposalAt.Add(time.Hour))

	require.Equal(t, []domain.Event{domain.NoteRejected{ProposalID: proposalUUID, PersonaID: "gilfoyle", Reason: "Too vague.", At: proposalAt}}, events)
	require.NoError(t, err)
	require.Empty(t, more)
	require.Equal(t, "Too vague.", again.Reason())
}

func TestParseProposalReason(t *testing.T) {
	cases := map[string]struct {
		in, want string
		ok       bool
	}{
		"none":               {"", "", true},
		"trimmed":            {"  nope ", "nope", true},
		"exactly the limit":  {strings.Repeat("é", domain.MaxProposalReasonRunes), strings.Repeat("é", domain.MaxProposalReasonRunes), true},
		"over the limit":     {strings.Repeat("é", domain.MaxProposalReasonRunes+1), "", false},
		"a line break":       {"a\nb", "", false},
		"a control mark":     {"a\x07b", "", false},
		"invalid utf-8 text": {"a\xffb", "", false},
	}
	for name, c := range cases {
		got, err := domain.ParseProposalReason(c.in)
		if c.ok {
			require.NoError(t, err, name)
			require.Equal(t, c.want, got, name)
		} else {
			require.ErrorIs(t, err, domain.ErrInvalid, name)
		}
	}
}

func TestCheckProposalRoom(t *testing.T) {
	cases := map[string]struct {
		own, total int
		refused    bool
	}{
		"empty":                     {0, 0, false},
		"one below the persona cap": {domain.MaxPendingProposalsPerPersona - 1, domain.MaxPendingProposalsPerPersona - 1, false},
		"at the persona cap":        {domain.MaxPendingProposalsPerPersona, domain.MaxPendingProposalsPerPersona, true},
		"one below the total cap":   {0, domain.MaxPendingProposals - 1, false},
		"at the total cap":          {0, domain.MaxPendingProposals, true},
	}
	for name, c := range cases {
		err := domain.CheckProposalRoom(c.own, c.total)
		if c.refused {
			require.ErrorIs(t, err, domain.ErrConflict, name)
			require.ErrorContains(t, err, "Carry on without a new note", name)
		} else {
			require.NoError(t, err, name)
		}
	}
}

func TestNoteProposal_SnapshotRoundTripsEveryState(t *testing.T) {
	pending := aProposal(t)
	accepted, _, _ := pending.Accept("personas/gilfoyle/notes/x", proposalAt.Add(time.Minute))
	rejected, _, _ := pending.Reject("No.", proposalAt.Add(time.Minute))

	for _, p := range []domain.NoteProposal{pending, accepted, rejected} {
		restored, err := domain.RestoreNoteProposal(p.Snapshot())
		require.NoError(t, err)
		require.Equal(t, p, restored)
	}
}

func TestRestoreNoteProposal_RefusesAStateThatContradictsItsFields(t *testing.T) {
	good := aProposal(t).Snapshot()
	accepted := good
	accepted.State = domain.ProposalAccepted
	withRecord := good
	withRecord.Record = "personas/gilfoyle/notes/x"
	unknown := good
	unknown.State = "done"
	decidedPending := good
	decidedPending.DecidedAt = proposalAt

	for name, s := range map[string]domain.NoteProposalSnapshot{"accepted with no record": accepted, "pending with a record": withRecord, "an unknown state": unknown, "pending with a decision time": decidedPending} {
		_, err := domain.RestoreNoteProposal(s)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestPersona_NotesModeFollowsTheTwoSwitchesAndOffWins(t *testing.T) {
	p := domain.Cast()[0]
	require.Equal(t, domain.NotesAtOnce, p.NotesMode())

	asking, events, err := p.SetNotes(true, true, proposalAt)
	require.NoError(t, err)
	require.Equal(t, domain.NotesProposed, asking.NotesMode())
	require.Equal(t, []domain.Event{domain.PersonaMemorySet{PersonaID: p.ID(), NotesEnabled: true, Proposals: true, At: proposalAt}}, events)

	off, _, err := asking.SetNotesEnabled(false, proposalAt)
	require.NoError(t, err)
	require.Equal(t, domain.NotesOff, off.NotesMode())
	require.True(t, off.NotesProposed(), "the choice to ask is kept while notes are off")
	back, _, err := off.SetNotesEnabled(true, proposalAt)
	require.NoError(t, err)
	require.Equal(t, domain.NotesProposed, back.NotesMode())

	same, none, err := asking.SetNotes(true, true, proposalAt)
	require.NoError(t, err)
	require.Empty(t, none)
	require.Equal(t, asking, same)
}
