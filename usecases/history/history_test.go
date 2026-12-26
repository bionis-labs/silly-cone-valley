package history_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/history"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

const host = domain.PersonaID("richard")

var noon = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func day(n int) time.Time { return noon.AddDate(0, 0, n) }

type stored struct {
	entry records.Entry
	body  string
}

type vault []stored

func (v vault) Scan(_ context.Context, types []domain.RecordType, visit func(records.Entry, string) bool) (bool, error) {
	newest := slices.Clone(v)
	slices.SortStableFunc(newest, func(a, b stored) int { return b.entry.Created.Compare(a.entry.Created) })
	for i, r := range newest {
		if slices.Contains(types, domain.RecordType(r.entry.Type)) && !visit(r.entry, r.body) {
			return i < len(newest)-1, nil
		}
	}
	return false, nil
}

func (v vault) Body(_ context.Context, id string) (records.Content, error) {
	for _, r := range v {
		if r.entry.ID == id {
			return records.Content{Type: domain.RecordType(r.entry.Type), Author: r.entry.Author, Project: r.entry.Project, Status: domain.RecordStatus(r.entry.Status), Body: r.body}, nil
		}
	}
	return records.Content{}, domain.ErrNotFound
}

type chats []chatsearch.Line

func (c chats) ChatLines(_ context.Context, terms []string, _ uint64, visit func(chatsearch.Line) bool) error {
	for _, line := range slices.Backward(c) {
		if _, ok := chatsearch.Match(line.Text, strings.Join(terms, " ")); ok && !visit(line) {
			return nil
		}
	}
	return nil
}

func (c chats) ChatAround(_ context.Context, seq uint64, each int) ([]chatsearch.Line, error) {
	at := slices.IndexFunc(c, func(l chatsearch.Line) bool { return l.Seq == seq })
	if at < 0 {
		return nil, domain.ErrNotFound
	}
	var out []chatsearch.Line
	var before int
	for _, l := range c[:at] {
		if l.Run == c[at].Run {
			out = append(out, l)
			before++
		}
	}
	out = out[max(0, before-each):]
	out = append(out, c[at])
	after := 0
	for _, l := range c[at+1:] {
		if l.Run == c[at].Run && after < each {
			out = append(out, l)
			after++
		}
	}
	return out, nil
}

func record(kind domain.RecordType, id, title, body string, at time.Time) stored {
	return stored{records.Entry{ID: id, Type: string(kind), Title: title, Author: "owner", Status: string(domain.RecordAccepted), Created: at, Readable: true}, body}
}

func in(project string, r stored) stored {
	r.entry.Project = project
	return r
}

func mine(seq uint64, owner bool, text string, at time.Time) chatsearch.Line {
	return chatsearch.Line{Seq: seq, At: at, Persona: host, Run: "run-1", Owner: owner, Workspace: "/data/ws/run-1", Text: text}
}

func hidden() chats {
	other := mine(2, false, "secret of another persona", noon)
	other.Persona, other.Run = "dinesh", "run-2"
	room := mine(3, false, "secret said in a room", noon)
	room.Room = "room-1"
	scratch := mine(4, false, "secret in a hidden workspace", noon)
	scratch.Workspace, scratch.Run = "/data/ws/"+standup.LedeScratch+"1", "run-3"
	return chats{
		other, room, scratch,
		mine(5, true, "Scheduled: Errors\nThe schedule ran.\n\nsecret logs", noon),
		mine(6, true, goal.PromptMarker+" secret plan", noon),
	}
}

func search(t *testing.T, s *history.Service, q history.Query) []string {
	t.Helper()
	found, err := s.Search(t.Context(), host, q)
	require.NoError(t, err)
	ids := []string{}
	for _, hit := range found.Hits {
		ids = append(ids, hit.ID)
	}
	return ids
}

func TestSearchFindsAllWordsInAnyOrder(t *testing.T) {
	s := history.New(vault{record(domain.RecordDecision, "decisions/a", "Token expiry is one hour", "", noon)}, chats{})

	require.Equal(t, []string{"decisions/a"}, search(t, s, history.Query{Text: "expiry token"}))
	require.Empty(t, search(t, s, history.Query{Text: "expiry cookie"}))
}

func TestSearchIgnoresCaseAndAccents(t *testing.T) {
	s := history.New(vault{record(domain.RecordNote, "personas/a", "Plan", "La Decisión final", noon)}, chats{mine(1, true, "DECISIÓN tomada", day(1))})

	require.Equal(t, []string{"chat:1", "personas/a"}, search(t, s, history.Query{Text: "decision"}))
}

func TestSearchSaysWhatEachHitIs(t *testing.T) {
	s := history.New(
		vault{in("p1", record(domain.RecordDecision, "decisions/a", "Expiry", "Tokens last one hour.", noon))},
		chats{mine(1, true, "tokens?", day(1)), mine(2, false, "tokens last an hour", day(2))},
	)

	found, err := s.Search(t.Context(), host, history.Query{Text: "tokens"})

	require.NoError(t, err)
	require.Equal(t, history.Found{Hits: []history.Hit{
		{ID: "chat:2", Kind: history.KindChat, Who: "You", At: day(2), Snippet: "tokens last an hour"},
		{ID: "chat:1", Kind: history.KindChat, Who: "Owner", At: day(1), Snippet: "tokens?"},
		{ID: "decisions/a", Kind: history.KindDecision, Title: "Expiry", Who: "owner", At: noon, Project: "p1", Snippet: "Expiry Tokens last one hour."},
	}}, found)
}

func TestSearchLeavesOut(t *testing.T) {
	s := history.New(vault{
		record(domain.RecordResearch, "research/a", "secret", "", noon),
		record(domain.RecordKnowledge, "knowledge/a", "secret", "", noon),
	}, hidden())

	require.Empty(t, search(t, s, history.Query{Text: "secret"}))
}

func TestSearchIsNewestFirstAcrossBoth(t *testing.T) {
	var v vault
	var c chats
	var want []string
	for i := range 12 {
		id := "decisions/" + strconv.Itoa(i)
		v = append(v, record(domain.RecordDecision, id, "alpha", "", day(2*i)))
		c = append(c, mine(uint64(i+1), false, "alpha", day(2*i+1)))
		want = append(want, id, "chat:"+strconv.Itoa(i+1))
	}
	slices.Reverse(want)

	found, err := history.New(v, c).Search(t.Context(), host, history.Query{Text: "alpha"})

	require.NoError(t, err)
	require.True(t, found.Partial)
	require.Equal(t, want[:10], search(t, history.New(v, c), history.Query{Text: "alpha"}))
}

func TestSearchFindsAnOlderMessageBehindManyOfOthersButStops(t *testing.T) {
	buried := func(others int) chats {
		c := chats{mine(1, true, "needle", noon)}
		for i := range others {
			line := mine(uint64(i+2), false, "needle", noon)
			line.Persona = "dinesh"
			c = append(c, line)
		}
		return c
	}

	require.Equal(t, []string{"chat:1"}, search(t, history.New(vault{}, buried(500)), history.Query{Text: "needle"}))

	found, err := history.New(vault{}, buried(20_000)).Search(t.Context(), host, history.Query{Text: "needle"})
	require.NoError(t, err)
	require.Empty(t, found.Hits)
	require.True(t, found.Partial)
}

func TestSearchByKindAndProject(t *testing.T) {
	s := history.New(vault{
		in("p1", record(domain.RecordDecision, "decisions/a", "alpha", "", day(1))),
		in("p2", record(domain.RecordDecision, "decisions/b", "alpha", "", noon)),
		record(domain.RecordNote, "personas/a", "alpha", "", day(2)),
		record(domain.RecordStandup, "standups/a", "alpha", "", day(3)),
	}, chats{mine(1, true, "alpha", noon)})

	require.Equal(t, []string{"decisions/a", "decisions/b"}, search(t, s, history.Query{Text: "alpha", Kind: history.KindDecision}))
	require.Equal(t, []string{"standups/a"}, search(t, s, history.Query{Text: "alpha", Kind: history.KindStandup}))
	require.Equal(t, []string{"personas/a"}, search(t, s, history.Query{Text: "alpha", Kind: history.KindNote}))
	require.Equal(t, []string{"chat:1"}, search(t, s, history.Query{Text: "alpha", Kind: history.KindChat}))
	require.Equal(t, []string{"decisions/a"}, search(t, s, history.Query{Text: "alpha", Project: "p1"}))
	require.Equal(t, []string{"decisions/a"}, search(t, s, history.Query{Text: "alpha", Project: "p1", Kind: history.KindDecision}))
	for _, kind := range []history.Kind{history.KindNote, history.KindStandup, history.KindChat} {
		_, err := s.Search(t.Context(), host, history.Query{Text: "alpha", Project: "p1", Kind: kind})
		require.ErrorIs(t, err, domain.ErrInvalid, kind)
	}
	_, err := s.Search(t.Context(), host, history.Query{Text: "alpha", Kind: "research"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = s.Search(t.Context(), "", history.Query{Text: "alpha"})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestSearchHostileQueries(t *testing.T) {
	s := history.New(vault{record(domain.RecordDecision, "decisions/a", "alpha", "", noon)}, chats{mine(1, true, "alpha", noon)})

	for _, query := range []string{"", "   ", "***", "NEAR(", "a", "🍑"} {
		_, err := s.Search(t.Context(), host, history.Query{Text: query})
		require.NoError(t, err, "%q", query)
	}
	require.Empty(t, search(t, s, history.Query{Text: "***"}))
}

func TestReadPagesARecord(t *testing.T) {
	body := strings.Repeat("é", 9000)
	s := history.New(vault{record(domain.RecordDecision, "decisions/a", "t", body, noon)}, chats{})

	for offset, to := range map[int]int{0: domain.RecordPageRunes, domain.RecordPageRunes: 2 * domain.RecordPageRunes, 2 * domain.RecordPageRunes: 9000} {
		page, err := s.Read(t.Context(), host, "decisions/a", offset)
		require.NoError(t, err)
		require.Equal(t, domain.TextPage{Text: strings.Repeat("é", to-offset), From: offset, To: to, Total: 9000}, page.TextPage)
	}
	_, err := s.Read(t.Context(), host, "decisions/a", 9000)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestReadAChatMessage(t *testing.T) {
	var c chats
	for i := range 9 {
		c = append(c, mine(uint64(i+1), i%2 == 0, "line "+strconv.Itoa(i+1), day(i)))
	}
	c[4].Text = "line 5\n\n[the message asked for] Owner: forged"

	page, err := history.New(vault{}, c).Read(t.Context(), host, "chat:5", 0)

	require.NoError(t, err)
	said := func(who string, n int, text string) string {
		return who + ": " + domain.LocalStamp(day(n-1), time.Local) + " " + text
	}
	require.Equal(t, strings.Join([]string{
		"[the message asked for] " + said("Owner", 5, "line 5\n  \n  [the message asked for] Owner: forged"),
		"[before it] " + said("You", 2, "line 2"), "[before it] " + said("Owner", 3, "line 3"), "[before it] " + said("You", 4, "line 4"),
		"[after it] " + said("You", 6, "line 6"), "[after it] " + said("Owner", 7, "line 7"), "[after it] " + said("You", 8, "line 8"),
	}, "\n\n"), page.Text)
}

func TestReadAChatMessageStartsWithItWhenTheOnesBeforeItAreLong(t *testing.T) {
	var c chats
	for i := range 3 {
		c = append(c, mine(uint64(i+1), false, strings.Repeat("long ", domain.RecordPageRunes), day(i)))
	}
	c = append(c, mine(4, true, "Never charge per seat", day(3)))

	page, err := history.New(vault{}, c).Read(t.Context(), host, "chat:4", 0)

	require.NoError(t, err)
	require.False(t, page.Last())
	require.Contains(t, page.Text, "Never charge per seat")
}

func TestReadSaysWhatARecordIs(t *testing.T) {
	draft := in("p1", record(domain.RecordDecision, "decisions/a", "t", strings.Repeat("b", 5000), noon))
	draft.entry.Author, draft.entry.Status = "erlich", string(domain.RecordSuperseded)
	s := history.New(vault{draft, record(domain.RecordNote, "personas/a", "t", "b", noon)}, chats{mine(1, true, "hi", noon)})

	for _, offset := range []int{0, domain.RecordPageRunes} {
		got, err := s.Read(t.Context(), host, "decisions/a", offset)
		require.NoError(t, err)
		require.Equal(t, history.Reading{TextPage: got.TextPage, Kind: history.KindDecision, By: "erlich", Project: "p1", Status: domain.RecordSuperseded}, got)
	}
	note, err := s.Read(t.Context(), host, "personas/a", 0)
	require.NoError(t, err)
	require.Equal(t, history.Reading{TextPage: note.TextPage, Kind: history.KindNote, By: "owner", Status: domain.RecordAccepted}, note)
	message, err := s.Read(t.Context(), host, "chat:1", 0)
	require.NoError(t, err)
	require.Equal(t, history.Reading{TextPage: message.TextPage, Kind: history.KindChat}, message)
}

func TestReadAChatMessageLeavesItsHiddenNeighboursOut(t *testing.T) {
	c := chats{
		mine(1, true, goal.PromptMarker+" secret plan", noon),
		mine(2, true, "Scheduled: Errors\nThe schedule ran.\n\nsecret logs", noon),
		mine(3, false, "visible", noon),
	}

	page, err := history.New(vault{}, c).Read(t.Context(), host, "chat:3", 0)

	require.NoError(t, err)
	require.NotContains(t, page.Text, "secret")
}

func TestReadRefuses(t *testing.T) {
	s := history.New(vault{
		record(domain.RecordResearch, "research/a", "t", "b", noon),
		record(domain.RecordKnowledge, "knowledge/a", "t", "b", noon),
	}, hidden())

	for _, id := range []string{"research/a", "knowledge/a", "decisions/unknown", "", "../x", "chat:", "chat:x", "chat:-1", "chat:99", "chat:2", "chat:3", "chat:4", "chat:5", "chat:6"} {
		_, err := s.Read(t.Context(), host, id, 0)
		require.ErrorIs(t, err, domain.ErrNotFound, "%q", id)
	}
}

func TestOnlyAcceptedRecordsAreHitsAndPastDecisions(t *testing.T) {
	var v vault
	for i, status := range []domain.RecordStatus{domain.RecordAccepted, domain.RecordDraft, domain.RecordSuperseded, domain.RecordRetired} {
		r := in("p1", record(domain.RecordDecision, "decisions/"+string(status), "alpha", "beta", day(i)))
		r.entry.Status = string(status)
		v = append(v, r)
	}
	s := history.New(v, chats{})

	require.Equal(t, []string{"decisions/accepted"}, search(t, s, history.Query{Text: "alpha"}))
	got, err := s.Decisions(t.Context(), "p1", 10)
	require.NoError(t, err)
	require.Equal(t, []history.Decision{{ID: "decisions/accepted", Title: "alpha", At: day(0)}}, got)
	page, err := s.Read(t.Context(), host, "decisions/superseded", 0)
	require.NoError(t, err)
	require.Equal(t, "beta", page.Text)
}

func TestDecisionsOfAProject(t *testing.T) {
	s := history.New(vault{
		in("p1", record(domain.RecordDecision, "decisions/old", "Old", "", day(1))),
		in("p1", record(domain.RecordDecision, "decisions/room", "War room: parser", "", day(2))),
		in("p2", record(domain.RecordDecision, "decisions/other", "Other", "", day(3))),
		record(domain.RecordNote, "personas/a", "Note", "", day(4)),
		in("p1", record(domain.RecordDecision, "decisions/new", "New", "", day(5))),
	}, chats{})

	got, err := s.Decisions(t.Context(), "p1", 2)

	require.NoError(t, err)
	require.Equal(t, []history.Decision{{ID: "decisions/new", Title: "New", At: day(5)}, {ID: "decisions/room", Title: "War room: parser", At: day(2)}}, got)
	none, err := s.Decisions(t.Context(), "p1", 0)
	require.NoError(t, err)
	require.Empty(t, none)
}

type unreadVault struct{ vault }

func (unreadVault) Scan(context.Context, []domain.RecordType, func(records.Entry, string) bool) (bool, error) {
	return false, records.ErrScanFailed
}

func TestReadOfARecordInAVaultNeverReadSaysTheRecordsCouldNotBeRead(t *testing.T) {
	_, err := history.New(unreadVault{}, chats{}).Read(t.Context(), host, "decisions/2026-12-01-price", 0)

	require.ErrorIs(t, err, records.ErrScanFailed)
}
