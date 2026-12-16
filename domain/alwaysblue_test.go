package domain_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var blueDay = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func catches(spec string) []domain.CatchInput {
	var out []domain.CatchInput
	for field := range strings.FieldsSeq(spec) {
		who, colour, _ := strings.Cut(field, ":")
		out = append(out, domain.CatchInput{Persona: who, Colour: map[string]string{"b": "blue", "y": "yellow"}[colour]})
	}
	return out
}

func game(t *testing.T, id string, players []string, spec string) domain.Game {
	t.Helper()
	g, err := domain.ParseGame(id, players, catches(spec))
	require.NoError(t, err)
	return g
}

func record(t *testing.T, b domain.Board, g domain.Game) domain.Board {
	t.Helper()
	next, got, err := b.Record(g, blueDay)
	require.NoError(t, err)
	require.True(t, got.New)
	return next
}

func TestParseGame_RefusesEveryBrokenGame(t *testing.T) {
	two := []string{"dinesh", "gilfoyle"}
	many := func(n int) string { return strings.Repeat("dinesh:b ", n-1) + "dinesh:y" }
	for name, tc := range map[string]struct {
		id      string
		players []string
		spec    string
		field   string
	}{
		"one player":           {"g1", []string{"dinesh"}, "dinesh:b", "players"},
		"five players":         {"g1", []string{"a", "b", "c", "d", "e"}, "a:b", "players"},
		"no players":           {"g1", nil, "dinesh:b", "players"},
		"a player twice":       {"g1", []string{"dinesh", "dinesh"}, "dinesh:b", "players"},
		"a bad player id":      {"g1", []string{"Dinesh", "gilfoyle"}, "gilfoyle:b", "players"},
		"not a player":         {"g1", two, "richard:b", "catches"},
		"a blue after yellow":  {"g1", two, "dinesh:y gilfoyle:b", "catches"},
		"a yellow in middle":   {"g1", two, "dinesh:b gilfoyle:y dinesh:b", "catches"},
		"two yellows":          {"g1", two, "dinesh:y gilfoyle:y", "catches"},
		"201 catches":          {"g1", two, many(201), "catches"},
		"empty":                {"g1", two, "", "catches"},
		"a bad colour":         {"g1", two, "dinesh:g", "catches"},
		"a bad catcher id":     {"g1", two, "DINESH:b", "catches"},
		"an empty game id":     {"", two, "dinesh:b", "game_id"},
		"a game id too long":   {strings.Repeat("a", 65), two, "dinesh:b", "game_id"},
		"a game id with a /":   {"a/b", two, "dinesh:b", "game_id"},
		"a game id with ..":    {"..", two, "dinesh:b", "game_id"},
		"a game id with space": {"a b", two, "dinesh:b", "game_id"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ParseGame(tc.id, tc.players, catches(tc.spec))
			require.ErrorIs(t, err, domain.ErrInvalid)
			validation, ok := errors.AsType[*domain.ValidationError](err)
			require.True(t, ok)
			require.Equal(t, tc.field, validation.Field)
		})
	}
}

func TestParseGame_AcceptsTheEdgesOfARealGame(t *testing.T) {
	for name, tc := range map[string]struct {
		players []string
		spec    string
		streak  int
	}{
		"the first ball is yellow":  {[]string{"dinesh", "gilfoyle"}, "gilfoyle:y", 0},
		"players left, last blue":   {[]string{"dinesh", "gilfoyle"}, "gilfoyle:b dinesh:b", 2},
		"four players":              {[]string{"a", "b", "c", "d"}, "a:b b:b c:b d:y", 3},
		"a player who never caught": {[]string{"dinesh", "gilfoyle", "jared"}, "dinesh:b gilfoyle:y", 1},
		"200 catches":               {[]string{"dinesh", "gilfoyle"}, strings.Repeat("dinesh:b ", 199) + "gilfoyle:y", 199},
	} {
		t.Run(name, func(t *testing.T) {
			g := game(t, "550e8400-e29b-41d4-a716-446655440000", tc.players, tc.spec)
			require.Equal(t, tc.streak, g.Streak())
		})
	}
}

func TestBoardRecord_ScoresAGameFromItsCatches(t *testing.T) {
	players := []string{"dinesh", "gilfoyle", "jared"}
	g := game(t, "g1", players, "dinesh:b gilfoyle:b dinesh:b jared:y")

	board := record(t, domain.EmptyBoard(), g)

	require.Equal(t, 1, board.Games())
	require.Equal(t, 3, board.Blue())
	require.Equal(t, 1, board.Yellow())
	longest, any := board.Longest()
	require.True(t, any)
	require.Equal(t, 3, longest.Streak)
	require.Equal(t, []domain.PersonaID{"dinesh", "gilfoyle", "jared"}, longest.Players)
	require.Equal(t, blueDay, longest.At)
	require.Equal(t, map[domain.PersonaID]domain.PersonaRecord{
		"dinesh":   {Best: 2, Games: 1, Blue: 2, Yellow: 0},
		"gilfoyle": {Best: 1, Games: 1, Blue: 1, Yellow: 0},
		"jared":    {Best: 0, Games: 1, Blue: 0, Yellow: 1},
	}, board.Snapshot().Personas)
}

func TestBoardRecord_ABestKeepsTheMaxOfAPlayersOwnBlueCatchesAndTheLongestKeepsTheFirstOfATie(t *testing.T) {
	players := []string{"dinesh", "gilfoyle"}
	long := game(t, "long", players, "dinesh:b gilfoyle:b dinesh:b gilfoyle:y")
	short := game(t, "short", players, "dinesh:b gilfoyle:y")
	tied := game(t, "tied", []string{"dinesh", "jared"}, "jared:b dinesh:b jared:b dinesh:y")

	board := record(t, domain.EmptyBoard(), long)
	board = record(t, board, short)
	board, got, err := board.Record(tied, blueDay.Add(time.Hour))

	require.NoError(t, err)

	require.True(t, got.New)
	require.Equal(t, 3, board.Games())
	standings := board.Snapshot().Personas
	require.Equal(t, 2, standings["dinesh"].Best)
	require.Equal(t, 3, standings["dinesh"].Games)
	require.Equal(t, 2, standings["gilfoyle"].Yellow)
	require.Equal(t, 1, standings["dinesh"].Yellow)
	require.Equal(t, domain.PersonaRecord{Best: 2, Games: 1, Blue: 2}, standings["jared"])
	longest, _ := board.Longest()
	require.Equal(t, 3, longest.Streak)
	require.Equal(t, []domain.PersonaID{"dinesh", "gilfoyle"}, longest.Players, "a tie does not replace the first game that reached it")
	require.Equal(t, blueDay, longest.At)
}

func TestBoardRecord_ALongerGameReplacesTheLongestWithItsPlayersAndTime(t *testing.T) {
	first := game(t, "a", []string{"dinesh", "gilfoyle"}, "dinesh:b gilfoyle:y")
	second := game(t, "b", []string{"jared", "richard"}, "jared:b richard:b jared:y")
	later := blueDay.Add(2 * time.Hour)

	board := record(t, domain.EmptyBoard(), first)
	board, _, err := board.Record(second, later)
	require.NoError(t, err)

	longest, _ := board.Longest()
	require.Equal(t, 2, longest.Streak)
	require.Equal(t, []domain.PersonaID{"jared", "richard"}, longest.Players)
	require.Equal(t, later, longest.At)
}

func TestBoardRecord_ASecondPostOfTheSameGameChangesNothing(t *testing.T) {
	g := game(t, "same", []string{"dinesh", "gilfoyle"}, "dinesh:b gilfoyle:y")
	board := record(t, domain.EmptyBoard(), g)

	again, got, err := board.Record(g, blueDay.Add(time.Hour))

	require.NoError(t, err)

	require.False(t, got.New)
	require.Equal(t, board, again)
}

func TestBoardRecord_ARememberedIdIsIgnoredOnlyForTheLast200Games(t *testing.T) {
	players := []string{"dinesh", "gilfoyle"}
	board := domain.EmptyBoard()
	for i := range 201 {
		board = record(t, board, game(t, fmt.Sprintf("game-%d", i), players, "dinesh:b gilfoyle:y"))
	}

	require.Len(t, board.Snapshot().Seen, 200)
	require.False(t, board.Seen("game-0"), "the oldest id was forgotten")
	require.True(t, board.Seen("game-1"))
	require.True(t, board.Seen("game-200"))
	require.Equal(t, domain.GameID("game-1"), board.Snapshot().Seen[0], "the newest 200 are kept in order")

	_, forgotten, err := board.Record(game(t, "game-0", players, "dinesh:b gilfoyle:y"), blueDay)
	require.NoError(t, err)
	require.True(t, forgotten.New, "an id older than the last 200 is counted again")
	_, remembered, err := board.Record(game(t, "game-1", players, "dinesh:b gilfoyle:y"), blueDay)
	require.NoError(t, err)
	require.False(t, remembered.New)
}

func TestBoardRecord_KeepsAtMost64PersonasAndEvictsTheWeakestByTheRankingRule(t *testing.T) {
	board := domain.EmptyBoard()
	for i := range 32 {
		pair := []string{fmt.Sprintf("p%02da", i), fmt.Sprintf("p%02db", i)}
		board = record(t, board, game(t, fmt.Sprintf("seed-%d", i), pair, fmt.Sprintf("%s:b %s:b %s:y", pair[0], pair[1], pair[0])))
	}
	require.Len(t, board.Snapshot().Personas, 64)

	newcomers := []string{"zz-new-a", "zz-new-b"}
	next, got, err := board.Record(game(t, "extra", newcomers, "zz-new-a:b zz-new-b:y"), blueDay)
	require.NoError(t, err)

	require.True(t, got.New)
	require.Len(t, next.Snapshot().Personas, 64)
	require.ElementsMatch(t, []domain.PersonaID{"zz-new-a", "zz-new-b"}, got.Evicted, "the newcomers have no better a best and the same games, and the names that sort last go first")
	for _, id := range got.Evicted {
		require.NotContains(t, next.Snapshot().Personas, id)
	}
	games, _ := next.Longest()
	require.Equal(t, 2, games.Streak)
	require.Equal(t, 33, next.Games(), "an evicted persona's game still counts for the office")
}

func TestBoardRecord_EvictionBreaksTiesByGamesThenByNameLastFirst(t *testing.T) {
	board := domain.EmptyBoard()
	for i := range 32 {
		pair := []string{fmt.Sprintf("p%02da", i), fmt.Sprintf("p%02db", i)}
		board = record(t, board, game(t, fmt.Sprintf("seed-%d", i), pair, fmt.Sprintf("%s:b %s:b %s:y", pair[0], pair[1], pair[0])))
	}
	veteran := []string{"p00a", "p00b"}
	board = record(t, board, game(t, "again", veteran, "p00a:b p00b:b p00a:y"))

	next, got, err := board.Record(game(t, "x", []string{"aaa", "bbb"}, "aaa:b bbb:b aaa:y"), blueDay)
	require.NoError(t, err)

	require.ElementsMatch(t, []domain.PersonaID{"p31b", "p31a"}, got.Evicted, "equal best: fewer games go first, then the names that sort last")
	require.Contains(t, next.Snapshot().Personas, domain.PersonaID("aaa"))
	require.Contains(t, next.Snapshot().Personas, domain.PersonaID("bbb"))
}

func TestBoardRanking_OrdersByBestThenGamesThenName(t *testing.T) {
	board := domain.EmptyBoard()
	board = record(t, board, game(t, "1", []string{"b", "c"}, "b:b c:b b:y"))
	board = record(t, board, game(t, "2", []string{"a", "d"}, "a:b a:b a:y"))
	board = record(t, board, game(t, "3", []string{"e", "f"}, "e:b f:y"))
	board = record(t, board, game(t, "4", []string{"f", "g"}, "f:b g:y"))
	board = record(t, board, game(t, "5", []string{"b", "h"}, "b:b h:y"))

	var order []string
	for _, s := range board.Ranking() {
		order = append(order, s.Persona.String())
	}

	require.Equal(t, []string{"a", "b", "f", "c", "e", "d", "g", "h"}, order)
}

func TestRestoreBoard_RoundTripsASnapshotAndRefusesEveryInconsistency(t *testing.T) {
	good := record(t, domain.EmptyBoard(), game(t, "g", []string{"dinesh", "gilfoyle"}, "dinesh:b gilfoyle:y")).Snapshot()
	back, err := domain.RestoreBoard(good)
	require.NoError(t, err)
	require.Equal(t, good, back.Snapshot())
	empty, err := domain.RestoreBoard(domain.EmptyBoard().Snapshot())
	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), empty)

	for name, change := range map[string]func(*domain.BoardSnapshot){
		"another version":        func(s *domain.BoardSnapshot) { s.Version = 2 },
		"negative games":         func(s *domain.BoardSnapshot) { s.Games = -1 },
		"huge blue":              func(s *domain.BoardSnapshot) { s.Blue = 1 << 50 },
		"more yellow than games": func(s *domain.BoardSnapshot) { s.Yellow = 2 },
		"a persona id":           func(s *domain.BoardSnapshot) { s.Personas["Bad Id"] = domain.PersonaRecord{Best: 1, Games: 1} },
		"a persona with no game": func(s *domain.BoardSnapshot) { s.Personas["jared"] = domain.PersonaRecord{} },
		"a best over longest":    func(s *domain.BoardSnapshot) { s.Personas["jared"] = domain.PersonaRecord{Best: 9, Games: 1} },
		"more blue than counted": func(s *domain.BoardSnapshot) { s.Personas["jared"] = domain.PersonaRecord{Games: 1, Blue: 50} },
		"games with no longest":  func(s *domain.BoardSnapshot) { s.Longest = domain.LongestGame{} },
		"a longest of one":       func(s *domain.BoardSnapshot) { s.Longest.Players = []domain.PersonaID{"dinesh"} },
		"a duplicate seen id":    func(s *domain.BoardSnapshot) { s.Seen = []domain.GameID{"g", "g"} },
		"a bad seen id":          func(s *domain.BoardSnapshot) { s.Seen = []domain.GameID{"a/b"} },
		"too many seen ids": func(s *domain.BoardSnapshot) {
			for i := range 201 {
				s.Seen = append(s.Seen, domain.GameID(fmt.Sprintf("x%d", i)))
			}
		},
		"too many personas": func(s *domain.BoardSnapshot) {
			for i := range 65 {
				s.Personas[domain.PersonaID(fmt.Sprintf("p%d", i))] = domain.PersonaRecord{Games: 1}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := record(t, domain.EmptyBoard(), game(t, "g", []string{"dinesh", "gilfoyle"}, "dinesh:b gilfoyle:y")).Snapshot()
			change(&s)
			_, err := domain.RestoreBoard(s)
			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestBoardRecord_RefusesAGameWithNoTimeAndChangesNothing(t *testing.T) {
	board := domain.EmptyBoard()

	next, got, err := board.Record(game(t, "g", []string{"dinesh", "gilfoyle"}, "dinesh:b gilfoyle:y"), time.Time{})

	require.ErrorIs(t, err, domain.ErrNoGameTime)
	require.False(t, got.New)
	require.Equal(t, board, next)
}

func TestBoardRecord_RefusesAGameThatWouldPassTheLargestCountAndEveryBoardItWritesRestores(t *testing.T) {
	const limit = 1_000_000_000
	players := []domain.PersonaID{"dinesh", "gilfoyle"}
	full := func(games, blue, yellow int) domain.Board {
		board, err := domain.RestoreBoard(domain.BoardSnapshot{
			Version: domain.BoardVersion, Games: games, Blue: blue, Yellow: yellow,
			Longest:  domain.LongestGame{Streak: 2, Players: players, At: blueDay},
			Personas: map[domain.PersonaID]domain.PersonaRecord{"dinesh": {Best: 2, Games: 1, Blue: 1}},
		})
		require.NoError(t, err)
		return board
	}
	oneGame := game(t, "next", []string{"dinesh", "gilfoyle"}, "dinesh:b gilfoyle:b dinesh:y")
	for name, board := range map[string]domain.Board{
		"games": full(limit, 5, 1),
		"blue":  full(10, limit-1, 1),
	} {
		t.Run(name, func(t *testing.T) {
			next, got, err := board.Record(oneGame, blueDay)

			require.ErrorIs(t, err, domain.ErrBoardAtItsLimit)
			require.False(t, got.New)
			require.Equal(t, board, next)
		})
	}
	edge := full(limit-1, limit-2, limit-1)
	next, got, err := edge.Record(oneGame, blueDay)
	require.NoError(t, err)
	require.True(t, got.New)
	_, err = domain.RestoreBoard(next.Snapshot())
	require.NoError(t, err, "a board at the very limit still reads back")
}

func TestBoardRecord_ABestIsAPlayersOwnBlueCatchesInOneGameNotTheWholeStreak(t *testing.T) {
	g := game(t, "g", []string{"a", "b", "c"}, "a:b b:b c:b a:b b:b c:y")

	board := record(t, domain.EmptyBoard(), g)

	personas := board.Snapshot().Personas
	require.Equal(t, 2, personas["a"].Best)
	require.Equal(t, 2, personas["b"].Best)
	require.Equal(t, 1, personas["c"].Best, "the thrower of the yellow keeps the one blue they threw")
	require.Equal(t, 1, personas["c"].Yellow)
	longest, _ := board.Longest()
	require.Equal(t, 5, longest.Streak, "the longest game is still the whole streak")
	require.Equal(t, 2, g.BlueBy("a"))
	require.Equal(t, 0, g.BlueBy("zed"))
}

func TestBoardRecord_NoBestIsEverMoreThanTheLongestGameAndTheBoardAlwaysRestores(t *testing.T) {
	ids := []string{"a", "b", "c", "d"}
	board := domain.EmptyBoard()
	for i := range 300 {
		players := ids[:2+i%3]
		var spec strings.Builder
		for turn := range (i*7)%9 + 1 {
			fmt.Fprintf(&spec, "%s:b ", players[turn%len(players)])
		}
		spec.WriteString(players[(i*5)%len(players)] + ":y")
		board = record(t, board, game(t, fmt.Sprintf("g%d", i), players, spec.String()))
		snapshot := board.Snapshot()
		for id, r := range snapshot.Personas {
			require.LessOrEqual(t, r.Best, snapshot.Longest.Streak, "%s after game %d", id, i)
		}
		_, err := domain.RestoreBoard(snapshot)
		require.NoError(t, err, "game %d", i)
	}
}

func TestBoardRecord_ABestRestoredFromAnEarlierBoardIsKeptUntilReset(t *testing.T) {
	old, err := domain.RestoreBoard(domain.BoardSnapshot{
		Version: domain.BoardVersion, Games: 1, Blue: 3, Yellow: 1,
		Longest:  domain.LongestGame{Streak: 3, Players: []domain.PersonaID{"dinesh", "gilfoyle"}, At: blueDay},
		Personas: map[domain.PersonaID]domain.PersonaRecord{"dinesh": {Best: 3, Games: 1, Blue: 2, Yellow: 0}, "gilfoyle": {Best: 3, Games: 1, Blue: 1, Yellow: 1}},
		Seen:     []domain.GameID{"old"},
	})
	require.NoError(t, err)

	board := record(t, old, game(t, "new", []string{"dinesh", "gilfoyle"}, "dinesh:b gilfoyle:y"))

	require.Equal(t, 3, board.Snapshot().Personas["dinesh"].Best, "an earlier team figure stays as it was")
	require.Equal(t, 3, board.Snapshot().Personas["gilfoyle"].Best)
}
