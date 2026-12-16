package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
)

const shareColumns = `id, persona_id, run_id, task_id, title, note, files, created_at, removed_at`

func (s *Store) AddShare(ctx context.Context, share domain.Share, events ...domain.Event) error {
	snap := share.Snapshot()
	files, err := json.Marshal(sharedFilesOf(snap.Files))
	if err != nil {
		return wrap("add share: encode the files", err)
	}
	return s.commitWork(ctx, "add share", func(tx *sql.Tx) (bool, error) {
		taken, err := exists(ctx, tx, "shares", snap.ID.String())
		if err != nil {
			return false, wrap("add share", err)
		}
		if taken {
			return false, fmt.Errorf("%w: the share already exists", domain.ErrConflict)
		}
		o := snap.Origin
		_, err = tx.ExecContext(ctx, `INSERT INTO shares(position, id, persona_id, run_id, task_id, title, note, files, created_at) VALUES(0, ?, ?, ?, ?, ?, ?, ?, ?)`,
			snap.ID.String(), o.Persona.String(), o.Run.String(), o.Task.String(), snap.Title, snap.Note, string(files), timeText(snap.CreatedAt))
		return true, wrap("add share", err)
	}, events)
}

func (s *Store) UpdateShare(ctx context.Context, id domain.ShareID, change func(domain.Share) (domain.Share, []domain.Event, error)) (domain.Share, error) {
	var result domain.Share
	err := s.commitWorkLate(ctx, "update share", func(tx *sql.Tx) (bool, []domain.Event, error) {
		found, err := queryShares(ctx, tx, `WHERE id = ?`, id.String())
		if err != nil {
			return false, nil, err
		}
		if len(found) == 0 {
			return false, nil, domain.NotFound("share", id)
		}
		next, produced, err := change(found[0].Share)
		if err == nil && next.ID() != id {
			err = fmt.Errorf("%w: an update cannot change which share it is", domain.ErrConflict)
		}
		if err != nil {
			result = found[0].Share
			return false, nil, err
		}
		result = next
		_, err = tx.ExecContext(ctx, `UPDATE shares SET removed_at = ? WHERE id = ?`, timeText(next.RemovedAt()), id.String())
		return true, produced, wrap("update share", err)
	})
	return result, err
}

func (s *Store) GetShare(ctx context.Context, id domain.ShareID) (domain.Share, error) {
	found, err := queryShares(ctx, s.readers, `WHERE id = ?`, id.String())
	if err != nil {
		return domain.Share{}, err
	}
	if len(found) == 0 {
		return domain.Share{}, domain.NotFound("share", id)
	}
	return found[0].Share, nil
}

func (s *Store) Shares(ctx context.Context, filter shares.Filter) (shares.Listing, error) {
	tx, err := s.readers.BeginTx(ctx, nil)
	if err != nil {
		return shares.Listing{}, wrap("shares: begin", err)
	}
	defer tx.Rollback()
	where, args := []string{`removed_at = ''`}, []any{}
	if filter.Persona != "" {
		where, args = append(where, `persona_id = ?`), append(args, filter.Persona.String())
	}
	if filter.Task != "" {
		where, args = append(where, `task_id = ?`), append(args, filter.Task.String())
	}
	listed, err := queryShares(ctx, tx, `WHERE `+strings.Join(where, " AND ")+` ORDER BY position DESC`, args...)
	if err != nil {
		return shares.Listing{}, err
	}
	var asOf uint64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events`).Scan(&asOf); err != nil {
		return shares.Listing{}, wrap("shares: read sequence", err)
	}
	return shares.Listing{AsOf: asOf, Shares: listed}, nil
}

func queryShares(ctx context.Context, q querier, where string, args ...any) ([]shares.Shared, error) {
	rows, err := q.QueryContext(ctx, `SELECT position, `+shareColumns+` FROM shares `+where, args...)
	if err != nil {
		return nil, wrap("shares: query", err)
	}
	defer rows.Close()
	var out []shares.Shared
	for rows.Next() {
		var position uint64
		var id, persona, run, task, title, note, files, createdAt, removedAt string
		if err := rows.Scan(&position, &id, &persona, &run, &task, &title, &note, &files, &createdAt, &removedAt); err != nil {
			return nil, wrap("shares: scan", err)
		}
		share, err := restoreShareRow(id, persona, run, task, title, note, files, createdAt, removedAt)
		if err != nil {
			return nil, fmt.Errorf("sqlite: decode share %q: %w", id, err)
		}
		out = append(out, shares.Shared{Seq: position, Share: share})
	}
	return out, wrap("shares: rows", rows.Err())
}

func restoreShareRow(id, persona, run, task, title, note, files, createdAt, removedAt string) (domain.Share, error) {
	created, err := parseTimeText(createdAt)
	if err != nil {
		return domain.Share{}, err
	}
	removed, err := parseTimeText(removedAt)
	if err != nil {
		return domain.Share{}, err
	}
	var decoded []sharedFileJSON
	if err := json.Unmarshal([]byte(files), &decoded); err != nil {
		return domain.Share{}, fmt.Errorf("decode the files: %w", err)
	}
	return domain.RestoreShare(domain.ShareSnapshot{
		ID: domain.ShareID(id), Origin: domain.ShareOrigin{Persona: domain.PersonaID(persona), Run: domain.RunID(run), Task: domain.TaskID(task)},
		Title: title, Note: note, Files: sharedFilesFrom(decoded), CreatedAt: created, RemovedAt: removed,
	})
}

func stampShared(ctx context.Context, tx *sql.Tx, e domain.Event, seq int64) error {
	added, ok := e.(domain.ShareAdded)
	if !ok {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shares SET position = ? WHERE id = ?`, seq, added.ShareID.String()); err != nil {
		return fmt.Errorf("sqlite: save: stamp share %s: %w", added.ShareID, err)
	}
	return nil
}
