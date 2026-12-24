package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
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
	rows, err := s.readers.QueryContext(ctx, chatLinesQuery, matchQuery(terms), int64(before))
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
