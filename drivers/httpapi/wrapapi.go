package httpapi

import (
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type wrapDayDTO struct {
	Date     string `json:"date"`
	Verified int    `json:"verified"`
	Shipped  int    `json:"shipped"`
	Starts   int    `json:"starts"`
}

type wrapShipmentDTO struct {
	Goal      string    `json:"goal"`
	Title     string    `json:"title"`
	Tasks     int       `json:"tasks"`
	At        time.Time `json:"at"`
	Published bool      `json:"published"`
}

type wrapLeadersDTO struct {
	Count    int      `json:"count"`
	Personas []string `json:"personas"`
}

type wrapRoomDTO struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Topic     string    `json:"topic"`
	Parties   []string  `json:"parties"`
	Moderator string    `json:"moderator"`
	Opened    time.Time `json:"opened"`
	Ending    string    `json:"ending"`
}

type wrapLongestDTO struct {
	Streak   int       `json:"streak"`
	Players  []string  `json:"players"`
	At       time.Time `json:"at"`
	ThisWeek bool      `json:"this_week"`
}

type wrapDecisionDTO struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	At    time.Time `json:"at"`
}

type wrapDTO struct {
	Week        string            `json:"week"`
	Start       string            `json:"start"`
	End         string            `json:"end"`
	Previous    string            `json:"previous"`
	Next        string            `json:"next"`
	Current     bool              `json:"current"`
	Partial     bool              `json:"partial"`
	Days        []wrapDayDTO      `json:"days"`
	Verified    int               `json:"verified"`
	Shipments   []wrapShipmentDTO `json:"shipments"`
	BiggestGoal string            `json:"biggest_goal"`
	Busiest     wrapLeadersDTO    `json:"busiest"`
	Reviewers   wrapLeadersDTO    `json:"reviewers"`
	Rooms       []wrapRoomDTO     `json:"rooms"`
	Longest     *wrapLongestDTO   `json:"longest"`
	Decisions   []wrapDecisionDTO `json:"decisions"`
}

func personaStrings(ids []domain.PersonaID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

func (s *Server) wrapSnapshot(w http.ResponseWriter, r *http.Request) {
	week, err := s.opts.Wrap.Week(r.URL.Query().Get("week"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	got, err := s.opts.Wrap.Of(r.Context(), week)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := wrapDTO{
		Week: week.Key(), Start: week.Day(0).Format(time.DateOnly), End: week.Day(6).Format(time.DateOnly), Previous: week.Plus(-1).Key(),
		Current: got.Current, Partial: got.Partial, Verified: got.Verified,
		Days: make([]wrapDayDTO, 0, len(got.Days)), Shipments: make([]wrapShipmentDTO, 0, len(got.Shipments)), Rooms: make([]wrapRoomDTO, 0, len(got.Rooms)), Decisions: make([]wrapDecisionDTO, 0, len(got.Decisions)),
		Busiest: wrapLeadersDTO{Count: got.Busiest.Count, Personas: personaStrings(got.Busiest.Persona)}, Reviewers: wrapLeadersDTO{Count: got.Reviewers.Count, Personas: personaStrings(got.Reviewers.Persona)},
	}
	if !got.Current {
		out.Next = week.Plus(1).Key()
	}
	for _, d := range got.Days {
		out.Days = append(out.Days, wrapDayDTO{Date: d.Start.Format(time.DateOnly), Verified: d.Verified, Shipped: d.Shipped, Starts: d.Starts})
	}
	for _, sh := range got.Shipments {
		out.Shipments = append(out.Shipments, wrapShipmentDTO{Goal: sh.Goal.String(), Title: sh.Title, Tasks: sh.Tasks, At: sh.At, Published: sh.Published})
	}
	if got.Biggest >= 0 && got.Biggest < len(got.Shipments) {
		out.BiggestGoal = got.Shipments[got.Biggest].Goal.String()
	}
	for _, room := range got.Rooms {
		out.Rooms = append(out.Rooms, wrapRoomDTO{ID: room.ID.String(), Kind: string(room.Kind), Topic: room.Topic, Parties: personaStrings(room.Parties[:]), Moderator: room.Moderator.String(), Opened: room.Opened, Ending: string(room.Ending)})
	}
	if got.Longest != nil {
		out.Longest = &wrapLongestDTO{Streak: got.Longest.Streak, Players: personaStrings(got.Longest.Players), At: got.Longest.At, ThisWeek: got.Longest.ThisWeek}
	}
	for _, d := range got.Decisions {
		out.Decisions = append(out.Decisions, wrapDecisionDTO{ID: d.ID, Title: d.Title, At: d.At})
	}
	writeJSON(w, http.StatusOK, out)
}
