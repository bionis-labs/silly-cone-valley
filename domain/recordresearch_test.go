package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func researchInput() domain.RecordInput {
	return domain.RecordInput{
		ID: "research/2026-11-27-rate-limit-libraries", Type: "research", Title: "Compare rate-limit libraries", Status: "accepted", Author: "laurie",
		Item: "5a1c3e7b-2d4f-4a60-9b8c-1e2f3a4b5c6d", Run: runUUID, Project: projectUUID, Untrusted: "true",
		Created: "2026-11-27T09:30:00Z", Updated: "2026-11-27T09:30:00Z", Body: "> body",
	}
}

func TestParseRecord_AResearchRecordIsWrittenByAPersonaForATaskAndKeepsItsUntrustedMark(t *testing.T) {
	record, err := domain.ParseRecord(researchInput())

	require.NoError(t, err)
	front := record.Front()
	require.Equal(t, domain.RecordResearch, front.Type)
	require.True(t, front.Untrusted)
	require.Equal(t, domain.RecordAuthor("laurie"), front.Author)
	require.Equal(t, "5a1c3e7b-2d4f-4a60-9b8c-1e2f3a4b5c6d", front.Item)
}

func TestParseRecord_AResearchRecordTheOwnerEditedToLoseItsUntrustedMarkStaysReadableAndIsNotUntrusted(t *testing.T) {
	for name, value := range map[string]string{"absent": "", "false": "false"} {
		in := researchInput()
		in.Untrusted = value

		record, err := domain.ParseRecord(in)

		require.NoError(t, err, name)
		require.False(t, record.Front().Untrusted, name)
	}
}

func TestParseRecord_AnUntrustedValueThatIsNeitherTrueNorFalseIsRefusedSoATypoNeverReadsAsTrusted(t *testing.T) {
	for _, value := range []string{"yes", "True", "1", "untrusted", "true\nauthor: owner"} {
		in := researchInput()
		in.Untrusted = value

		_, err := domain.ParseRecord(in)

		var bad *domain.ValidationError
		require.ErrorAs(t, err, &bad, value)
		require.Equal(t, "untrusted", bad.Field, value)
	}
}

func TestParseRecord_TheRulesOfAResearchRecord(t *testing.T) {
	cases := map[string]struct {
		mutate func(*domain.RecordInput)
		field  string
	}{
		"written by the owner":  {func(in *domain.RecordInput) { in.Author = "owner" }, "author"},
		"written by the engine": {func(in *domain.RecordInput) { in.Author = "engine" }, "author"},
		"no item":               {func(in *domain.RecordInput) { in.Item = "none" }, "item"},
		"an item that is empty": {func(in *domain.RecordInput) { in.Item = "" }, "item"},
		"a lede":                {func(in *domain.RecordInput) { in.LedeBy = "laurie" }, "lede_by"},
	}
	for name, c := range cases {
		in := researchInput()
		c.mutate(&in)

		_, err := domain.ParseRecord(in)

		var bad *domain.ValidationError
		require.ErrorAs(t, err, &bad, name)
		require.Equal(t, c.field, bad.Field, name)
	}
}

func TestParseRecord_AnOtherTypeKeepsAnUntrustedMarkTheOwnerGaveItAndOldRecordsHaveNone(t *testing.T) {
	marked := noteInput()
	marked.Untrusted = "true"

	record, err := domain.ParseRecord(marked)

	require.NoError(t, err)
	require.True(t, record.Front().Untrusted)
	old, err := domain.ParseRecord(noteInput())
	require.NoError(t, err)
	require.False(t, old.Front().Untrusted)
}

func TestRecordID_AResearchIDLivesInTheResearchFolderAndHasTheTypeResearch(t *testing.T) {
	id, err := domain.ParseRecordID("research/2026-11-27-rate-limit-libraries")

	require.NoError(t, err)
	require.Equal(t, domain.RecordResearch, id.Type())
	require.Equal(t, "research/2026-11-27-rate-limit-libraries.md", id.Path())
	require.Equal(t, "research", domain.RecordFolder(domain.RecordResearch, "laurie"))
	require.Contains(t, domain.RecordRootFolders(), "research")
	_, err = domain.ParseRecordID("Research/2026-11-27-x")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRecordRootFolders_ListsTheOldFoldersInTheirOldOrderThenResearchAndKnowledge(t *testing.T) {
	require.Equal(t, []string{"personas", "decisions", "standups", "research", "knowledge"}, domain.RecordRootFolders())
}

func TestNewRecordID_AResearchRecordIsNamedForTheLocalDateAndTheTitle(t *testing.T) {
	santiago := time.FixedZone("CLST", -3*3600)
	late := time.Date(2026, 11, 27, 23, 30, 5, 0, santiago)

	id := domain.NewRecordID(domain.RecordResearch, "laurie", late, "Compare 3 Go rate-limit libraries!")
	bare := domain.NewRecordID(domain.RecordResearch, "laurie", late, "日本語")

	require.Equal(t, "research/2026-11-27-compare-3-go-rate-limit-libraries", id.String())
	require.Equal(t, "research/2026-11-27-research", bare.String())
	_, err := domain.ParseRecordID(id.String())
	require.NoError(t, err)
}

func TestParseRecordType_AcceptsResearchAndNamesAllFiveInItsRefusal(t *testing.T) {
	got, err := domain.ParseRecordType("research")
	require.NoError(t, err)
	require.Equal(t, domain.RecordResearch, got)

	_, err = domain.ParseRecordType("memo")

	var bad *domain.ValidationError
	require.ErrorAs(t, err, &bad)
	require.Equal(t, "must be note, decision, standup, research or knowledge", bad.Reason)
}
