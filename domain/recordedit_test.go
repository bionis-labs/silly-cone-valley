package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var editedAt = time.Date(2026, 11, 28, 8, 0, 0, 0, time.FixedZone("CLT", -3*3600))

func editableRecord(t *testing.T, recordType, author, untrusted string) domain.Record {
	t.Helper()
	in := domain.RecordInput{
		ID: "decisions/2026-11-27-ship", Type: recordType, Title: "Ship it", Status: "accepted", Author: author, DecidedBy: "owner", Item: decidedGoal, Run: "none",
		Created: "2026-11-27T09:30:00Z", Updated: "2026-11-27T09:30:00Z", Untrusted: untrusted, Body: "Ship it.",
	}
	switch recordType {
	case "note":
		in.ID, in.DecidedBy = "personas/dinesh/notes/20261127-093000-ship", ""
	case "standup":
		in.ID, in.DecidedBy = "standups/2026-11-27", ""
	case "research":
		in.ID, in.DecidedBy = "research/2026-11-27-ship", ""
	}
	record, err := domain.ParseRecord(in)
	require.NoError(t, err)
	return record
}

func TestWithEdit_ChangesOnlyTheTitleTheBodyAndUpdated(t *testing.T) {
	for _, kind := range []struct{ recordType, author string }{{"note", "dinesh"}, {"decision", "erlich"}, {"standup", "engine"}} {
		before := editableRecord(t, kind.recordType, kind.author, "")

		after, err := before.WithEdit("  A new title  ", "\r\nA new body.\r\n", editedAt)

		require.NoError(t, err, kind.recordType)
		want := before.Front()
		want.Title, want.Updated = "A new title", editedAt.UTC()
		require.Equal(t, want, after.Front())
		require.Equal(t, "A new body.", after.Body())
		require.Equal(t, "Ship it", before.Front().Title, "the original is a value and is not changed")
	}
}

func TestWithEdit_AResearchRecordOrOneFlaggedUntrustedIsEditedAndKeepsItsTypeAndItsUntrustedMark(t *testing.T) {
	for name, before := range map[string]domain.Record{
		"research": editableRecord(t, "research", "laurie", "true"),
		"flagged":  editableRecord(t, "decision", "erlich", "true"),
	} {
		after, err := before.WithEdit("Changed", "changed", editedAt)

		require.NoError(t, err, name)
		require.True(t, after.Front().Untrusted, name)
		require.Equal(t, before.Front().Type, after.Front().Type, name)
		require.Equal(t, before.ID(), after.ID(), name)
		require.Equal(t, "changed", after.Body(), name)
	}
}

func TestWithEdit_HoldsTheTitleAndBodyToTheSameRulesAsParseRecordAndAnEditCap(t *testing.T) {
	record := editableRecord(t, "note", "dinesh", "")
	for name, title := range map[string]string{"empty": "  ", "line break": "a\nb", "separator": "a b", "bidi": "a‮b", "long": strings.Repeat("é", 201), "not utf-8": "a\xffb"} {
		_, err := record.WithEdit(title, "text", editedAt)

		var validation *domain.ValidationError
		require.ErrorAs(t, err, &validation, name)
		require.Equal(t, "title", validation.Field, name)
	}
	_, nul := record.WithEdit("T", "a\x00b", editedAt)
	var validation *domain.ValidationError
	require.ErrorAs(t, nul, &validation)
	require.Equal(t, "body", validation.Field)
	_, atCap := record.WithEdit("T", strings.Repeat("x", domain.MaxRecordEditBodyBytes), editedAt)
	require.NoError(t, atCap)
	_, overCap := record.WithEdit("T", strings.Repeat("x", domain.MaxRecordEditBodyBytes+1), editedAt)
	require.ErrorIs(t, overCap, domain.ErrTooLarge)
	_, spacesDoNotCount := record.WithEdit("T", strings.Repeat(" ", 10)+strings.Repeat("x", domain.MaxRecordEditBodyBytes)+strings.Repeat("\n", 10), editedAt)
	require.NoError(t, spacesDoNotCount, "the body is trimmed before it is measured")
	require.Less(t, domain.MaxRecordEditBodyBytes, domain.MaxRecordBodyBytes)
}

func TestWithEdit_EveryKindOfLineBreakBecomesOneNewline(t *testing.T) {
	record := editableRecord(t, "note", "dinesh", "")
	for input, want := range map[string]string{"a\r\r\nb": "a\nb", "a\rb": "a\nb", "a\r\nb": "a\nb", "a\r\n\r\nb": "a\n\nb", "a\r\r\r\nb\rc": "a\nb\nc", "a\nb": "a\nb"} {
		after, err := record.WithEdit("T", input, editedAt)

		require.NoError(t, err, input)
		require.Equal(t, want, after.Body(), "%q", input)
		require.NotContains(t, after.Body(), "\r")
	}
}
