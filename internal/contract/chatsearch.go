package contract

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/handoff"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	chatRunID1 = "7c1d2e3f-0001-4a5b-8c6d-7e8f9a0b1c2d"
	chatRunID2 = "7c1d2e3f-0002-4a5b-8c6d-7e8f9a0b1c2d"
	chatRunID3 = "7c1d2e3f-0003-4a5b-8c6d-7e8f9a0b1c2d"
	chatRunID9 = "7c1d2e3f-0009-4a5b-8c6d-7e8f9a0b1c2d"
)

func chatRun(t *testing.T, s Store, id string, persona domain.PersonaID, folder string) domain.Run {
	t.Helper()
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/" + folder)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	r, events := domain.StartRunInSession(runID, persona, workspace, model, 0, false, "", false, at)
	require.NoError(t, s.SaveRun(t.Context(), r, events...))
	return r
}

func say(t *testing.T, s Store, r domain.Run, role domain.MessageRole, text string, when time.Time) {
	t.Helper()
	require.NoError(t, s.SaveRun(t.Context(), r, r.Said(role, text, when)))
}

func find(t *testing.T, s Store, q chatsearch.Query) chatsearch.Page {
	t.Helper()
	page, err := chatsearch.New(s).Search(t.Context(), q)
	require.NoError(t, err)
	return page
}

func texts(page chatsearch.Page) []string {
	out := []string{}
	for _, result := range page.Results {
		var b strings.Builder
		for _, part := range result.Snippet {
			b.WriteString(part.Text)
		}
		out = append(out, b.String())
	}
	return out
}

func matched(result chatsearch.Result) []string {
	var out []string
	for _, part := range result.Snippet {
		if part.Match {
			out = append(out, part.Text)
		}
	}
	return out
}

func ChatSearch(t *testing.T, newStore StoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, StoreFactory){
		"words match by prefix and all of them are needed":   chatSearchWords,
		"accents and case are ignored":                       chatSearchAccents,
		"results say who spoke, in whose chat, newest first": chatSearchResults,
		"war room statements are found":                      chatSearchRooms,
		"the persona filter keeps one person's chat":         chatSearchPersona,
		"what a chat page hides is not found":                chatSearchHidden,
		"thirty results a page and before reaches the rest":  chatSearchPages,
		"anything typed answers without an error":            chatSearchHostile,
		"a snippet is short, plain and marked":               chatSearchSnippet,
		"repeated words do not use up the word limit":        chatSearchRepeats,
		"the persona filter pages over interleaved matches":  chatSearchPersonaPages,
		"a message is read with its neighbours in the run":   chatSearchAround,
		"own chat leaves out rooms and schedule notices":     chatSearchOwnChat,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

func chatSearchWords(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r := chatRun(t, s, chatRunID1, "dinesh", "run-1")
	say(t, s, r, domain.RoleOwner, "Deploy the payment service", at)
	say(t, s, r, domain.RoleAssistant, "The deployment of search is done", at)

	require.Equal(t, []string{"The deployment of search is done", "Deploy the payment service"}, texts(find(t, s, chatsearch.Query{Text: "depl"})))
	require.Equal(t, []string{"Deploy the payment service"}, texts(find(t, s, chatsearch.Query{Text: "pay  depl"})))
	require.Empty(t, find(t, s, chatsearch.Query{Text: "deploy rollback"}).Results)
	require.Empty(t, find(t, s, chatsearch.Query{Text: "ployment"}).Results)
}

func chatSearchAccents(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r := chatRun(t, s, chatRunID1, "dinesh", "run-1")
	say(t, s, r, domain.RoleAssistant, "La CANCIÓN está lista", at)
	say(t, s, r, domain.RoleAssistant, "Cafe\u0301 first", at)

	for _, query := range []string{"cancion", "Canción", "CANCION", "esta lis"} {
		require.Equal(t, []string{"La CANCIÓN está lista"}, texts(find(t, s, chatsearch.Query{Text: query})), query)
	}
	require.Equal(t, []string{"Cafe\u0301"}, matched(find(t, s, chatsearch.Query{Text: "café"}).Results[0]))
}

func chatSearchResults(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	dinesh := chatRun(t, s, chatRunID1, "dinesh", "run-1")
	gilfoyle := chatRun(t, s, chatRunID2, "gilfoyle", "run-2")
	say(t, s, dinesh, domain.RoleOwner, "ship it", at)
	say(t, s, gilfoyle, domain.RoleAssistant, "shipped", at.Add(time.Minute))

	page := find(t, s, chatsearch.Query{Text: "ship"})

	require.Len(t, page.Results, 2)
	newest, oldest := page.Results[0], page.Results[1]
	require.Greater(t, newest.Seq, oldest.Seq)
	require.Equal(t, chatsearch.Result{Seq: newest.Seq, At: at.Add(time.Minute), Kind: chatsearch.KindChat, Persona: "gilfoyle", Run: chatRunID2, Role: chatsearch.RolePersona, Snippet: newest.Snippet}, newest)
	require.Equal(t, chatsearch.Result{Seq: oldest.Seq, At: at, Kind: chatsearch.KindChat, Persona: "dinesh", Run: chatRunID1, Role: chatsearch.RoleOwner, Snippet: oldest.Snippet}, oldest)
	require.Zero(t, page.Next)
}

func chatSearchRooms(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	opened, events := newRoom(t, roomTrigger(sampleTaskID, 2))
	_, _, err := s.OpenRoom(t.Context(), opened, events...)
	require.NoError(t, err)
	_, err = s.UpdateRoom(t.Context(), opened.ID(), func(r domain.Room) (domain.Room, []domain.Event, error) {
		said := domain.RoomSaid{RoomID: r.ID(), Part: domain.RoomPartStatement, Persona: "gilfoyle", Run: chatRunID9, Text: "Rewrite the parser", At: at}
		owner := domain.RoomSaid{RoomID: r.ID(), Part: domain.RoomPartOwner, Text: "Keep the parser", At: at}
		return r, []domain.Event{said, owner}, nil
	})
	require.NoError(t, err)

	page := find(t, s, chatsearch.Query{Text: "parser"})

	require.Len(t, page.Results, 2)
	require.Equal(t, chatsearch.Result{Seq: page.Results[0].Seq, At: at, Kind: chatsearch.KindRoom, Room: opened.ID(), Role: chatsearch.RoleOwner, Snippet: page.Results[0].Snippet}, page.Results[0])
	require.Equal(t, chatsearch.Result{Seq: page.Results[1].Seq, At: at, Kind: chatsearch.KindRoom, Room: opened.ID(), Persona: "gilfoyle", Run: chatRunID9, Role: chatsearch.RolePersona, Snippet: page.Results[1].Snippet}, page.Results[1])
}

func chatSearchPersona(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	say(t, s, chatRun(t, s, chatRunID1, "dinesh", "run-1"), domain.RoleOwner, "release notes", at)
	say(t, s, chatRun(t, s, chatRunID2, "gilfoyle", "run-2"), domain.RoleOwner, "release plan", at)

	require.Equal(t, []string{"release notes"}, texts(find(t, s, chatsearch.Query{Text: "release", Persona: "dinesh"})))
	_, err := chatsearch.New(s).Search(t.Context(), chatsearch.Query{Text: "release", Persona: "Not A Persona"})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func chatSearchHidden(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	chat := chatRun(t, s, chatRunID1, "dinesh", "run-1")
	for _, marker := range []string{goal.PromptMarker, review.PromptMarker, work.PromptMarker, work.ResearchPromptMarker, handoff.PromptMarker} {
		say(t, s, chat, domain.RoleOwner, marker+" secretword", at)
	}
	say(t, s, chatRun(t, s, chatRunID2, "dinesh", standup.LedeScratch+"two"), domain.RoleAssistant, "secretword", at)
	say(t, s, chatRun(t, s, chatRunID3, "dinesh", room.FolderPrefix+"three"), domain.RoleAssistant, "secretword", at)
	say(t, s, chat, domain.RoleAssistant, goal.PromptMarker+" quoted secretword", at)

	require.Equal(t, []string{goal.PromptMarker + " quoted secretword"}, texts(find(t, s, chatsearch.Query{Text: "secretword"})))
}

func chatSearchPages(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r := chatRun(t, s, chatRunID1, "dinesh", "run-1")
	for range chatsearch.PageSize + 1 {
		say(t, s, r, domain.RoleAssistant, "again", at)
	}

	first := find(t, s, chatsearch.Query{Text: "again"})
	require.Len(t, first.Results, chatsearch.PageSize)
	require.Equal(t, first.Results[chatsearch.PageSize-1].Seq, first.Next)

	rest := find(t, s, chatsearch.Query{Text: "again", Before: first.Next})
	require.Len(t, rest.Results, 1)
	require.Less(t, rest.Results[0].Seq, first.Next)
	require.Zero(t, rest.Next)
}

func chatSearchHostile(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	say(t, s, chatRun(t, s, chatRunID1, "dinesh", "run-1"), domain.RoleAssistant, `a "near" miss AND (more) * 🙂`, at)

	for _, query := range []string{"", "   ", `"`, `""`, "*", "-", "^", ":", "(", ")", "🙂", "NEAR(", "AND", "OR", "NOT", `a" OR "b`, "body:x", "{a b}", "a + b", "a", "\x00", strings.Repeat("word ", 500), strings.Repeat("x", 10000)} {
		_, err := chatsearch.New(s).Search(t.Context(), chatsearch.Query{Text: query})
		require.NoError(t, err, "%q", query)
	}
	for _, query := range []string{"", "   ", "*", "🙂", `"`} {
		require.Empty(t, find(t, s, chatsearch.Query{Text: query}).Results, "%q", query)
	}
	for _, query := range []string{"a", "NEAR(", "AND", `"near"`, "mor*"} {
		require.Len(t, find(t, s, chatsearch.Query{Text: query}).Results, 1, "%q", query)
	}
}

func chatSearchSnippet(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	long := strings.Repeat("filler ", 60) + "needle\n\ttail\x1b[31m\u202e <b>bold</b> " + strings.Repeat("more ", 60)
	say(t, s, chatRun(t, s, chatRunID1, "dinesh", "run-1"), domain.RoleAssistant, long, at)
	say(t, s, chatRun(t, s, chatRunID2, "dinesh", "run-2"), domain.RoleAssistant, "left\u202eright", at)

	result := find(t, s, chatsearch.Query{Text: "need"}).Results[0]
	snippet := texts(chatsearch.Page{Results: []chatsearch.Result{result}})[0]

	require.Equal(t, []string{"needle"}, matched(result))
	require.LessOrEqual(t, len([]rune(snippet)), chatsearch.SnippetRunes)
	require.Contains(t, snippet, "needle tail [31m <b>bold</b> more")
	require.Equal(t, []string{"left right"}, texts(find(t, s, chatsearch.Query{Text: "lef"})))
	require.True(t, strings.HasPrefix(snippet, "…") && strings.HasSuffix(snippet, "…"), snippet)
	require.Negative(t, strings.IndexFunc(snippet, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }))
}

func chatSearchRepeats(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	var sentence []string
	for i := range 30 {
		sentence = append(sentence, "word"+strconv.Itoa(i))
	}
	say(t, s, chatRun(t, s, chatRunID1, "dinesh", "run-1"), domain.RoleAssistant, strings.Join(sentence, " "), at)

	repeated := strings.Repeat("Word0 ", 40) + strings.Join(sentence, " ")
	require.Len(t, find(t, s, chatsearch.Query{Text: repeated}).Results, 1)
	require.Empty(t, find(t, s, chatsearch.Query{Text: repeated + " absent"}).Results)
}

func chatSearchPersonaPages(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	dinesh := chatRun(t, s, chatRunID1, "dinesh", "run-1")
	gilfoyle := chatRun(t, s, chatRunID2, "gilfoyle", "run-2")
	var want []string
	for i := range chatsearch.PageSize + 5 {
		text := "match " + strconv.Itoa(i)
		say(t, s, dinesh, domain.RoleAssistant, text, at)
		say(t, s, gilfoyle, domain.RoleAssistant, text, at)
		want = append(want, text)
	}
	slices.Reverse(want)

	first := find(t, s, chatsearch.Query{Text: "match", Persona: "dinesh"})
	require.Len(t, first.Results, chatsearch.PageSize)
	rest := find(t, s, chatsearch.Query{Text: "match", Persona: "dinesh", Before: first.Next})

	require.Zero(t, rest.Next)
	require.Equal(t, want, append(texts(first), texts(rest)...))
}

func chatSearchAround(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	mine := chatRun(t, s, chatRunID1, "dinesh", "run-1")
	other := chatRun(t, s, chatRunID2, "gilfoyle", "run-2")
	say(t, s, mine, domain.RoleOwner, "line one", at)
	say(t, s, mine, domain.RoleAssistant, "line two", at)
	say(t, s, other, domain.RoleAssistant, "line elsewhere", at)
	opened, events := newRoom(t, roomTrigger(sampleTaskID, 2))
	_, _, err := s.OpenRoom(t.Context(), opened, events...)
	require.NoError(t, err)
	_, err = s.UpdateRoom(t.Context(), opened.ID(), func(room domain.Room) (domain.Room, []domain.Event, error) {
		return room, []domain.Event{domain.RoomSaid{RoomID: room.ID(), Part: domain.RoomPartStatement, Persona: "dinesh", Run: chatRunID1, Text: "line in a room", At: at}}, nil
	})
	require.NoError(t, err)
	say(t, s, mine, domain.RoleOwner, "line three", at)
	say(t, s, mine, domain.RoleAssistant, "line four", at)
	say(t, s, mine, domain.RoleOwner, "line five", at)

	seqs := map[string]uint64{}
	page := find(t, s, chatsearch.Query{Text: "line"})
	for i, text := range texts(page) {
		seqs[text] = page.Results[i].Seq
	}
	around := func(seq uint64, each int) []string {
		lines, err := s.ChatAround(t.Context(), seq, each)
		require.NoError(t, err)
		var out []string
		for _, line := range lines {
			require.Equal(t, domain.PersonaID("dinesh"), line.Persona)
			require.Equal(t, domain.RunID(chatRunID1), line.Run)
			out = append(out, line.Text)
		}
		return out
	}

	require.Equal(t, []string{"line two", "line three", "line four"}, around(seqs["line three"], 1))
	require.Equal(t, []string{"line one", "line two"}, around(seqs["line one"], 1))
	require.Equal(t, []string{"line four", "line five"}, around(seqs["line five"], 1))
	require.Equal(t, []string{"line one", "line two", "line three", "line four", "line five"}, around(seqs["line three"], 9))

	for _, seq := range []uint64{0, seqs["line one"] - 1, seqs["line in a room"], seqs["line five"] + 100, math.MaxUint64} {
		_, err := s.ChatAround(t.Context(), seq, 1)
		require.ErrorIs(t, err, domain.ErrNotFound, "seq %d", seq)
	}
}

func chatSearchOwnChat(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r := chatRun(t, s, chatRunID1, "dinesh", "run-1")
	say(t, s, r, domain.RoleOwner, "parser question", at)
	say(t, s, r, domain.RoleOwner, "Scheduled: Errors\nThe schedule ran.\n\nparser logs", at)
	opened, events := newRoom(t, roomTrigger(sampleTaskID, 2))
	_, _, err := s.OpenRoom(t.Context(), opened, events...)
	require.NoError(t, err)
	_, err = s.UpdateRoom(t.Context(), opened.ID(), func(room domain.Room) (domain.Room, []domain.Event, error) {
		return room, []domain.Event{domain.RoomSaid{RoomID: room.ID(), Part: domain.RoomPartStatement, Persona: "dinesh", Run: chatRunID9, Text: "parser rewrite", At: at}}, nil
	})
	require.NoError(t, err)

	require.Len(t, find(t, s, chatsearch.Query{Text: "parser", Persona: "dinesh"}).Results, 3)
	require.Equal(t, []string{"parser question"}, texts(find(t, s, chatsearch.Query{Text: "parser", Persona: "dinesh", OwnChat: true})))
}
