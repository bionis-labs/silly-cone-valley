package sqlite

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
)

const scanChunk = 2000

var ErrChainBroken = errors.New("hash chain broken")

var genesisHash = make([]byte, sha256.Size)

func chainHash(prev []byte, r record) []byte {
	h := sha256.New()
	h.Write(prev)
	h.Write([]byte(r.eventType))
	h.Write(binary.BigEndian.AppendUint64(nil, uint64(r.version)))
	h.Write([]byte(r.at))
	h.Write([]byte(r.payload))
	return h.Sum(nil)
}

func (s *Store) VerifyChain(ctx context.Context) error {
	scan, err := s.ScanChain(ctx)
	if err != nil {
		return err
	}
	if scan.Break != nil {
		return fmt.Errorf("sqlite: verify chain: seq %d: %s: %w", scan.Break.Seq, scan.Break.Reason, ErrChainBroken)
	}
	return nil
}

func (s *Store) ScanChain(ctx context.Context) (audit.Scan, error) {
	var (
		scan         audit.Scan
		lastSeq      uint64
		expectedPrev = genesisHash
	)
	for {
		chunk, err := s.readChunk(ctx, lastSeq)
		if err != nil {
			return audit.Scan{}, err
		}
		for _, row := range chunk {
			if reason, broken := judge(row, lastSeq, expectedPrev); broken {
				scan.Break = &audit.Break{Seq: row.seq, Reason: reason}
				return scan, nil
			}
			scan.Events++
			lastSeq = row.seq
			expectedPrev = row.hash
		}
		if len(chunk) < scanChunk {
			return scan, nil
		}
	}
}

type chainRow struct {
	seq        uint64
	rec        record
	prev, hash []byte
}

func judge(row chainRow, lastSeq uint64, expectedPrev []byte) (audit.Reason, bool) {
	switch {
	case row.seq != lastSeq+1:
		return audit.SequenceGap, true
	case !slices.Equal(row.prev, expectedPrev):
		return audit.LinkBroken, true
	case !slices.Equal(row.hash, chainHash(row.prev, row.rec)):
		return audit.HashMismatch, true
	}
	return "", false
}

func (s *Store) readChunk(ctx context.Context, after uint64) ([]chainRow, error) {
	rows, err := s.readers.QueryContext(ctx,
		`SELECT seq, type, v, at, payload, prev_hash, hash FROM events WHERE seq > ? ORDER BY seq LIMIT ?`, after, scanChunk)
	if err != nil {
		return nil, fmt.Errorf("sqlite: verify chain: query: %w", err)
	}
	defer rows.Close()
	chunk := make([]chainRow, 0, scanChunk)
	for rows.Next() {
		var row chainRow
		if err := rows.Scan(&row.seq, &row.rec.eventType, &row.rec.version, &row.rec.at, &row.rec.payload, &row.prev, &row.hash); err != nil {
			return nil, fmt.Errorf("sqlite: verify chain: scan: %w", err)
		}
		chunk = append(chunk, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: verify chain: read: %w", err)
	}
	return chunk, nil
}
