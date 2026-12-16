package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
)

type alwaysBlueCatchPayload struct {
	Persona string `json:"persona"`
	Colour  string `json:"colour"`
}

type alwaysBlueRecordPayload struct {
	GameID  string                   `json:"game_id"`
	Players []string                 `json:"players"`
	Catches []alwaysBlueCatchPayload `json:"catches"`
}

type alwaysBlueLongestDTO struct {
	Streak  int      `json:"streak"`
	Players []string `json:"players"`
	At      string   `json:"at"`
}

type alwaysBlueOfficeDTO struct {
	Games   int                   `json:"games"`
	Blue    int                   `json:"blue"`
	Yellow  int                   `json:"yellow"`
	Longest *alwaysBlueLongestDTO `json:"longest"`
}

type alwaysBlueStandingDTO struct {
	Persona string `json:"persona"`
	Best    int    `json:"best"`
	Games   int    `json:"games"`
	Blue    int    `json:"blue"`
	Yellow  int    `json:"yellow"`
}

type alwaysBlueBoardDTO struct {
	Version int                     `json:"version"`
	Office  alwaysBlueOfficeDTO     `json:"office"`
	Ranking []alwaysBlueStandingDTO `json:"ranking"`
}

type alwaysBlueRecordResult struct {
	Recorded bool `json:"recorded"`
}

type alwaysBlueResetResult struct {
	Board alwaysBlueBoardDTO `json:"board"`
}

var alwaysBlueCommands = map[string]commandSpec{
	"always_blue.record": spec(`{"game_id": "...", "players": ["...", "..."], "catches": [{"persona": "...", "colour": "blue|yellow"}]}`, bound((*Server).recordAlwaysBlue)),
	"always_blue.reset":  spec(`{}`, bound((*Server).resetAlwaysBlue)),
}

func (s *Server) recordAlwaysBlue(ctx context.Context, p alwaysBlueRecordPayload) (any, error) {
	catches := make([]domain.CatchInput, 0, len(p.Catches))
	for _, c := range p.Catches {
		catches = append(catches, domain.CatchInput{Persona: c.Persona, Colour: c.Colour})
	}
	recorded, err := s.opts.AlwaysBlue.Record(ctx, alwaysblue.GameInput{ID: p.GameID, Players: p.Players, Catches: catches})
	if err != nil {
		return nil, err
	}
	return alwaysBlueRecordResult{Recorded: recorded}, nil
}

func (s *Server) resetAlwaysBlue(ctx context.Context, _ none) (any, error) {
	board, err := s.opts.AlwaysBlue.Reset(ctx)
	if err != nil {
		return nil, err
	}
	return alwaysBlueResetResult{Board: alwaysBlueBoardOf(board)}, nil
}

func (s *Server) alwaysBlueSnapshot(w http.ResponseWriter, r *http.Request) {
	board, err := s.opts.AlwaysBlue.Snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, alwaysBlueBoardOf(board))
}

func alwaysBlueBoardOf(board domain.Board) alwaysBlueBoardDTO {
	office := alwaysBlueOfficeDTO{Games: board.Games(), Blue: board.Blue(), Yellow: board.Yellow()}
	if longest, ok := board.Longest(); ok {
		players := make([]string, 0, len(longest.Players))
		for _, p := range longest.Players {
			players = append(players, p.String())
		}
		office.Longest = &alwaysBlueLongestDTO{Streak: longest.Streak, Players: players, At: longest.At.UTC().Format(time.RFC3339)}
	}
	ranked := board.Ranking()
	ranking := make([]alwaysBlueStandingDTO, 0, len(ranked))
	for _, s := range ranked {
		ranking = append(ranking, alwaysBlueStandingDTO{Persona: s.Persona.String(), Best: s.Best, Games: s.Games, Blue: s.Blue, Yellow: s.Yellow})
	}
	return alwaysBlueBoardDTO{Version: domain.BoardVersion, Office: office, Ranking: ranking}
}
