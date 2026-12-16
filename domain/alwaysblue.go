package domain

import (
	"slices"
)

const (
	MinGamePlayers  = 2
	MaxGamePlayers  = 4
	MaxGameCatches  = 200
	maxGameIDLength = 64
)

type Colour string

const (
	ColourBlue   Colour = "blue"
	ColourYellow Colour = "yellow"
)

func ParseColour(s string) (Colour, error) {
	switch c := Colour(s); c {
	case ColourBlue, ColourYellow:
		return c, nil
	}
	return "", invalid("catches", "has a colour that is neither blue nor yellow")
}

func (c Colour) String() string { return string(c) }

type GameID string

func ParseGameID(s string) (GameID, error) {
	if s == "" {
		return "", invalid("game_id", "is empty")
	}
	if len(s) > maxGameIDLength {
		return "", invalid("game_id", "is too long")
	}
	for _, r := range s {
		if !isGameIDRune(r) {
			return "", invalid("game_id", "may only contain letters, digits, hyphens and underscores")
		}
	}
	return GameID(s), nil
}

func isGameIDRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
}

func (id GameID) String() string { return string(id) }

type Catch struct {
	Persona PersonaID
	Colour  Colour
}

type CatchInput struct {
	Persona string
	Colour  string
}

type Game struct {
	id      GameID
	players []PersonaID
	catches []Catch
}

func ParseGame(id string, players []string, catches []CatchInput) (Game, error) {
	gameID, err := ParseGameID(id)
	if err != nil {
		return Game{}, err
	}
	who, err := parseGamePlayers(players)
	if err != nil {
		return Game{}, err
	}
	parsed, err := parseCatches(who, catches)
	if err != nil {
		return Game{}, err
	}
	return Game{id: gameID, players: who, catches: parsed}, nil
}

func parseGamePlayers(players []string) ([]PersonaID, error) {
	if len(players) < MinGamePlayers || len(players) > MaxGamePlayers {
		return nil, invalid("players", "needs two to four players")
	}
	who := make([]PersonaID, 0, len(players))
	for _, p := range players {
		id, err := ParsePersonaID(p)
		if err != nil {
			return nil, invalid("players", "has an invalid persona id")
		}
		who = append(who, id)
	}
	if hasDuplicates(who) {
		return nil, invalid("players", "has a player twice")
	}
	return who, nil
}

func parseCatches(players []PersonaID, catches []CatchInput) ([]Catch, error) {
	if len(catches) == 0 {
		return nil, invalid("catches", "is empty")
	}
	if len(catches) > MaxGameCatches {
		return nil, invalid("catches", "has more catches than a game may have")
	}
	parsed := make([]Catch, 0, len(catches))
	for i, c := range catches {
		persona, err := ParsePersonaID(c.Persona)
		if err != nil {
			return nil, invalid("catches", "has an invalid persona id")
		}
		if !slices.Contains(players, persona) {
			return nil, invalid("catches", "has a catch by someone who is not a player of the game")
		}
		colour, err := ParseColour(c.Colour)
		if err != nil {
			return nil, err
		}
		if colour == ColourYellow && i != len(catches)-1 {
			return nil, invalid("catches", "has a yellow catch before the last one, and a yellow catch ends the game")
		}
		parsed = append(parsed, Catch{Persona: persona, Colour: colour})
	}
	return parsed, nil
}

func (g Game) ID() GameID { return g.id }

func (g Game) Players() []PersonaID { return slices.Clone(g.players) }

func (g Game) Catches() []Catch { return slices.Clone(g.catches) }

func (g Game) EndedOnYellow() bool {
	return len(g.catches) > 0 && g.catches[len(g.catches)-1].Colour == ColourYellow
}

func (g Game) BlueBy(persona PersonaID) int {
	blue := 0
	for _, c := range g.catches {
		if c.Persona == persona && c.Colour == ColourBlue {
			blue++
		}
	}
	return blue
}

func (g Game) Streak() int {
	if g.EndedOnYellow() {
		return len(g.catches) - 1
	}
	return len(g.catches)
}
