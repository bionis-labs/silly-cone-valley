package sqlite

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type sharedFileJSON struct {
	N     int    `json:"n"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Media string `json:"media"`
	Size  int    `json:"size"`
	Hash  string `json:"hash"`
	Table bool   `json:"table,omitzero"`
	Pair  int    `json:"pair,omitzero"`
	Side  string `json:"side,omitzero"`
	Label string `json:"label,omitzero"`
}

func sharedFilesOf(files []domain.SharedFile) []sharedFileJSON {
	out := make([]sharedFileJSON, 0, len(files))
	for _, f := range files {
		out = append(out, sharedFileJSON{N: f.N, Name: f.Name, Kind: string(f.Kind), Media: f.Media, Size: f.Size, Hash: f.Hash, Table: f.Table, Pair: f.Pair, Side: string(f.Side), Label: f.Label})
	}
	return out
}

func sharedFilesFrom(files []sharedFileJSON) []domain.SharedFile {
	out := make([]domain.SharedFile, 0, len(files))
	for _, f := range files {
		out = append(out, domain.SharedFile{N: f.N, Name: f.Name, Kind: domain.ShareKind(f.Kind), Media: f.Media, Size: f.Size, Hash: f.Hash, Table: f.Table, Pair: f.Pair, Side: domain.ShareSide(f.Side), Label: f.Label})
	}
	return out
}

type shareAddedPayload struct {
	ShareID   string           `json:"share_id"`
	PersonaID string           `json:"persona_id"`
	RunID     string           `json:"run_id"`
	TaskID    string           `json:"task_id,omitzero"`
	Title     string           `json:"title"`
	Note      string           `json:"note"`
	Files     []sharedFileJSON `json:"files"`
}

type shareRemovedPayload struct {
	ShareID string `json:"share_id"`
}

func encodeShareEvent(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ShareAdded:
		return shareAddedPayload{ShareID: e.ShareID.String(), PersonaID: e.PersonaID.String(), RunID: e.RunID.String(), TaskID: e.TaskID.String(), Title: e.Title, Note: e.Note, Files: sharedFilesOf(e.Files)}, true
	case domain.ShareRemoved:
		return shareRemovedPayload{ShareID: e.ShareID.String()}, true
	}
	return nil, false
}

var shareDecoders = map[string]decoder{
	"share.added":   decodeShareAdded,
	"share.removed": decodeShareRemoved,
}

func decodeShareEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := shareDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

func decodeShareAdded(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[shareAddedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseShareID(p.ShareID)
	if err != nil {
		return nil, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.ShareAdded{ShareID: id, PersonaID: persona, RunID: domain.RunID(p.RunID), TaskID: domain.TaskID(p.TaskID), Title: p.Title, Note: p.Note, Files: sharedFilesFrom(p.Files), At: at}, nil
}

func decodeShareRemoved(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[shareRemovedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseShareID(p.ShareID)
	if err != nil {
		return nil, err
	}
	return domain.ShareRemoved{ShareID: id, At: at}, nil
}
