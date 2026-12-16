package boardfile

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type fileDTO struct {
	Version  int                   `json:"version"`
	Games    int                   `json:"games"`
	Blue     int                   `json:"blue"`
	Yellow   int                   `json:"yellow"`
	Longest  *longestDTO           `json:"longest"`
	Personas map[string]personaDTO `json:"personas"`
	Seen     []string              `json:"seen"`
}

type longestDTO struct {
	Streak  int      `json:"streak"`
	Players []string `json:"players"`
	At      string   `json:"at"`
}

type personaDTO struct {
	Best   int `json:"best"`
	Games  int `json:"games"`
	Blue   int `json:"blue"`
	Yellow int `json:"yellow"`
}

func encode(board domain.Board) ([]byte, error) {
	s := board.Snapshot()
	dto := fileDTO{Version: s.Version, Games: s.Games, Blue: s.Blue, Yellow: s.Yellow, Personas: make(map[string]personaDTO, len(s.Personas)), Seen: make([]string, 0, len(s.Seen))}
	if s.Games > 0 {
		players := make([]string, 0, len(s.Longest.Players))
		for _, p := range s.Longest.Players {
			players = append(players, p.String())
		}
		dto.Longest = &longestDTO{Streak: s.Longest.Streak, Players: players, At: s.Longest.At.UTC().Format(time.RFC3339)}
	}
	for id, r := range s.Personas {
		dto.Personas[id.String()] = personaDTO{Best: r.Best, Games: r.Games, Blue: r.Blue, Yellow: r.Yellow}
	}
	for _, id := range s.Seen {
		dto.Seen = append(dto.Seen, id.String())
	}
	data, err := json.Marshal(dto, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return nil, fmt.Errorf("boardfile: encode the board: %w", err)
	}
	return append(data, '\n'), nil
}

func decode(data []byte) (domain.Board, error) {
	var dto fileDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil {
		return domain.Board{}, fmt.Errorf("is not a board file: %w", err)
	}
	snapshot := domain.BoardSnapshot{
		Version: dto.Version, Games: dto.Games, Blue: dto.Blue, Yellow: dto.Yellow,
		Personas: make(map[domain.PersonaID]domain.PersonaRecord, len(dto.Personas)),
	}
	if dto.Longest != nil {
		at, err := time.Parse(time.RFC3339, dto.Longest.At)
		if err != nil {
			return domain.Board{}, fmt.Errorf("has a longest game with a time that is not RFC 3339: %w", err)
		}
		players := make([]domain.PersonaID, 0, len(dto.Longest.Players))
		for _, p := range dto.Longest.Players {
			players = append(players, domain.PersonaID(p))
		}
		snapshot.Longest = domain.LongestGame{Streak: dto.Longest.Streak, Players: players, At: at}
	}
	for id, r := range dto.Personas {
		snapshot.Personas[domain.PersonaID(id)] = domain.PersonaRecord{Best: r.Best, Games: r.Games, Blue: r.Blue, Yellow: r.Yellow}
	}
	for _, id := range dto.Seen {
		snapshot.Seen = append(snapshot.Seen, domain.GameID(id))
	}
	board, err := domain.RestoreBoard(snapshot)
	if err != nil {
		return domain.Board{}, fmt.Errorf("does not hold up: %w", err)
	}
	return board, nil
}
