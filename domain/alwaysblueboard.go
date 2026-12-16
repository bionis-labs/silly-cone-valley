package domain

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"time"
)

const (
	BoardVersion     = 1
	MaxBoardPersonas = 64
	MaxSeenGames     = 200
	maxBoardCount    = 1_000_000_000
)

var (
	ErrBoardAtItsLimit = errors.New("the Always Blue board has reached the largest count it can keep, reset it to go on")
	ErrNoGameTime      = errors.New("a game needs the time it ended")
)

type PersonaRecord struct {
	Best   int
	Games  int
	Blue   int
	Yellow int
}

type LongestGame struct {
	Streak  int
	Players []PersonaID
	At      time.Time
}

type Standing struct {
	Persona PersonaID
	PersonaRecord
}

type BoardSnapshot struct {
	Version  int
	Games    int
	Blue     int
	Yellow   int
	Longest  LongestGame
	Personas map[PersonaID]PersonaRecord
	Seen     []GameID
}

type Recorded struct {
	New     bool
	Evicted []PersonaID
}

type Board struct {
	games    int
	blue     int
	yellow   int
	longest  LongestGame
	personas map[PersonaID]PersonaRecord
	seen     []GameID
}

func EmptyBoard() Board { return Board{personas: map[PersonaID]PersonaRecord{}} }

func RestoreBoard(s BoardSnapshot) (Board, error) {
	if s.Version != BoardVersion {
		return Board{}, invalid("version", "is not a version of the board this engine reads")
	}
	if err := checkTotals(s); err != nil {
		return Board{}, err
	}
	if err := checkLongest(s); err != nil {
		return Board{}, err
	}
	if err := checkPersonas(s); err != nil {
		return Board{}, err
	}
	if err := checkSeen(s.Seen); err != nil {
		return Board{}, err
	}
	longest := s.Longest
	longest.Players = slices.Clone(longest.Players)
	longest.At = longest.At.UTC()
	return Board{
		games: s.Games, blue: s.Blue, yellow: s.Yellow, longest: longest,
		personas: maps.Clone(s.Personas), seen: slices.Clone(s.Seen),
	}.withPersonas(), nil
}

func (b Board) withPersonas() Board {
	if b.personas == nil {
		b.personas = map[PersonaID]PersonaRecord{}
	}
	return b
}

func inBounds(values ...int) bool {
	for _, v := range values {
		if v < 0 || v > maxBoardCount {
			return false
		}
	}
	return true
}

func checkTotals(s BoardSnapshot) error {
	switch {
	case !inBounds(s.Games, s.Blue, s.Yellow):
		return invalid("totals", "has a count out of range")
	case s.Yellow > s.Games:
		return invalid("yellow", "is more than the games played")
	case s.Games == 0 && (s.Blue != 0 || len(s.Personas) != 0):
		return invalid("games", "is zero but the board has catches or personas")
	}
	return nil
}

func checkLongest(s BoardSnapshot) error {
	l := s.Longest
	if s.Games == 0 {
		if l.Streak != 0 || len(l.Players) != 0 || !l.At.IsZero() {
			return invalid("longest", "is set on a board with no games")
		}
		return nil
	}
	switch {
	case l.Streak < 0 || l.Streak > MaxGameCatches:
		return invalid("longest", "has a streak out of range")
	case l.At.IsZero():
		return invalid("longest", "has no time")
	case len(l.Players) < MinGamePlayers || len(l.Players) > MaxGamePlayers:
		return invalid("longest", "needs two to four players")
	case hasDuplicates(l.Players):
		return invalid("longest", "has a player twice")
	}
	for _, p := range l.Players {
		if _, err := ParsePersonaID(p.String()); err != nil {
			return invalid("longest", "has an invalid persona id")
		}
	}
	return nil
}

func checkPersonas(s BoardSnapshot) error {
	if len(s.Personas) > MaxBoardPersonas {
		return invalid("personas", "has more entries than the board keeps")
	}
	for id, r := range s.Personas {
		if _, err := ParsePersonaID(id.String()); err != nil {
			return invalid("personas", "has an invalid persona id")
		}
		switch {
		case !inBounds(r.Best, r.Games, r.Blue, r.Yellow):
			return invalid("personas", "has a count out of range")
		case r.Games < 1 || r.Games > s.Games:
			return invalid("personas", "has a games count that no game explains")
		case r.Best > s.Longest.Streak:
			return invalid("personas", "has a best streak longer than the longest game")
		case r.Blue > s.Blue || r.Yellow > min(r.Games, s.Yellow):
			return invalid("personas", "has more catches than the board counted")
		}
	}
	return nil
}

func checkSeen(seen []GameID) error {
	if len(seen) > MaxSeenGames {
		return invalid("seen", "has more game ids than the board keeps")
	}
	for _, id := range seen {
		if _, err := ParseGameID(id.String()); err != nil {
			return err
		}
	}
	if hasDuplicates(seen) {
		return invalid("seen", "has a game id twice")
	}
	return nil
}

func (b Board) Snapshot() BoardSnapshot {
	longest := b.longest
	longest.Players = slices.Clone(longest.Players)
	return BoardSnapshot{
		Version: BoardVersion, Games: b.games, Blue: b.blue, Yellow: b.yellow, Longest: longest,
		Personas: maps.Clone(b.personas), Seen: slices.Clone(b.seen),
	}
}

func (b Board) Games() int { return b.games }

func (b Board) Blue() int { return b.blue }

func (b Board) Yellow() int { return b.yellow }

func (b Board) Longest() (LongestGame, bool) {
	longest := b.longest
	longest.Players = slices.Clone(longest.Players)
	return longest, b.games > 0
}

func (b Board) Seen(id GameID) bool { return slices.Contains(b.seen, id) }

func (b Board) Record(g Game, at time.Time) (Board, Recorded, error) {
	if g.id == "" || len(g.catches) == 0 || b.Seen(g.id) {
		return b, Recorded{}, nil
	}
	if at.IsZero() {
		return b, Recorded{}, ErrNoGameTime
	}
	streak := g.Streak()
	if !inBounds(b.games+1, b.blue+streak, b.yellow+len(g.catches)-streak) {
		return b, Recorded{}, ErrBoardAtItsLimit
	}
	next := b
	next.personas = maps.Clone(b.personas)
	if next.personas == nil {
		next.personas = map[PersonaID]PersonaRecord{}
	}
	for _, p := range g.players {
		r := next.personas[p]
		r.Games++
		r.Best = max(r.Best, g.BlueBy(p))
		next.personas[p] = r
	}
	for _, c := range g.catches {
		r := next.personas[c.Persona]
		if c.Colour == ColourBlue {
			r.Blue++
			next.blue++
		} else {
			r.Yellow++
			next.yellow++
		}
		next.personas[c.Persona] = r
	}
	if b.games == 0 || streak > b.longest.Streak {
		next.longest = LongestGame{Streak: streak, Players: g.Players(), At: at.UTC().Truncate(time.Second)}
	}
	next.games++
	next.seen = append(slices.Clone(b.seen), g.id)
	if over := len(next.seen) - MaxSeenGames; over > 0 {
		next.seen = slices.Clone(next.seen[over:])
	}
	return next, Recorded{New: true, Evicted: next.evict()}, nil
}

func (b *Board) evict() []PersonaID {
	var evicted []PersonaID
	for len(b.personas) > MaxBoardPersonas {
		ranked := b.Ranking()
		weakest := ranked[len(ranked)-1].Persona
		delete(b.personas, weakest)
		evicted = append(evicted, weakest)
	}
	return evicted
}

func (b Board) Ranking() []Standing {
	ranked := make([]Standing, 0, len(b.personas))
	for id, r := range b.personas {
		ranked = append(ranked, Standing{Persona: id, PersonaRecord: r})
	}
	slices.SortFunc(ranked, func(a, z Standing) int {
		return cmp.Or(
			cmp.Compare(z.Best, a.Best),
			cmp.Compare(z.Games, a.Games),
			cmp.Compare(a.Persona, z.Persona),
		)
	})
	return ranked
}
