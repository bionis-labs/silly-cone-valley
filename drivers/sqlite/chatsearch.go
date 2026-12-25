package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
)

const chatLinesQuery = `
	SELECT e.seq, e.type, e.v, e.at, e.payload, COALESCE(r.persona_id, ''), COALESCE(r.workspace, '')
	FROM chat_search c JOIN events e ON e.seq = c.rowid LEFT JOIN runs r ON r.id = e.run_id
	WHERE chat_search MATCH ? AND c.rowid < ?
	ORDER BY c.rowid DESC`

func (s *Store) ChatLines(ctx context.Context, terms []string, before uint64, visit func(chatsearch.Line) bool) error {
	if before == 0 || before > math.MaxInt64 {
		before = math.MaxInt64
	}
	return s.eachChatLine(ctx, visit, chatLinesQuery, matchQuery(terms), int64(before))
}

const chatAroundColumns = `
	SELECT e.seq, e.type, e.v, e.at, e.payload, COALESCE(r.persona_id, ''), COALESCE(r.workspace, '')
	FROM events e CROSS JOIN chat_search c ON c.rowid = e.seq LEFT JOIN runs r ON r.id = e.run_id
	WHERE e.run_id = (SELECT run_id FROM events WHERE seq = ?) AND `

func (s *Store) ChatAround(ctx context.Context, seq uint64, each int) ([]chatsearch.Line, error) {
	at := int64(min(seq, math.MaxInt64))
	lines, err := s.chatLinesOf(ctx, chatAroundColumns+`e.seq <= ? ORDER BY e.seq DESC LIMIT ?`, at, at, each+1)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 || lines[0].Seq != seq {
		return nil, fmt.Errorf("%w: message %d", domain.ErrNotFound, seq)
	}
	slices.Reverse(lines)
	later, err := s.chatLinesOf(ctx, chatAroundColumns+`e.seq > ? ORDER BY e.seq LIMIT ?`, at, at, each)
	if err != nil {
		return nil, err
	}
	return append(lines, later...), nil
}

func (s *Store) chatLinesOf(ctx context.Context, query string, args ...any) ([]chatsearch.Line, error) {
	var lines []chatsearch.Line
	err := s.eachChatLine(ctx, func(line chatsearch.Line) bool {
		lines = append(lines, line)
		return true
	}, query, args...)
	return lines, err
}

func (s *Store) eachChatLine(ctx context.Context, visit func(chatsearch.Line) bool, query string, args ...any) error {
	rows, err := s.readers.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("sqlite: chat search: query: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		line, err := scanChatLine(rows)
		if err != nil {
			return fmt.Errorf("sqlite: chat search: %w", err)
		}
		if !visit(line) {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite: chat search: read: %w", err)
	}
	return nil
}

func matchQuery(terms []string) string {
	quoted := make([]string, len(terms))
	for i, term := range terms {
		quoted[i] = `"` + strings.ReplaceAll(term, `"`, `""`) + `"*`
	}
	return strings.Join(quoted, " ")
}

func scanChatLine(rows *sql.Rows) (chatsearch.Line, error) {
	var (
		seq                uint64
		r                  record
		persona, workspace string
	)
	if err := rows.Scan(&seq, &r.eventType, &r.version, &r.at, &r.payload, &persona, &workspace); err != nil {
		return chatsearch.Line{}, fmt.Errorf("scan: %w", err)
	}
	event, err := decodeEvent(r)
	if err != nil {
		return chatsearch.Line{}, fmt.Errorf("seq %d: %w", seq, err)
	}
	line := chatsearch.Line{Seq: seq, At: event.OccurredAt()}
	switch e := event.(type) {
	case domain.RunMessage:
		line.Run, line.Persona, line.Workspace, line.Owner, line.Text = e.RunID, domain.PersonaID(persona), workspace, e.Role == domain.RoleOwner, e.Text
	case domain.RoomSaid:
		line.Run, line.Persona, line.Room, line.Owner, line.Text = e.Run, e.Persona, e.RoomID, e.Part == domain.RoomPartOwner, e.Text
	}
	return line, nil
}
