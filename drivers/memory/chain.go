package memory

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
)

type chainLink struct {
	seq        uint64
	prev, hash [sha256.Size]byte
}

func linkHash(prev [sha256.Size]byte, e domain.Event) [sha256.Size]byte {
	h := sha256.New()
	h.Write(prev[:])
	fmt.Fprintf(h, "%T %#v", e, e)
	return [sha256.Size]byte(h.Sum(nil))
}

func (s *Store) chainTail() [sha256.Size]byte {
	if len(s.chain) == 0 {
		return [sha256.Size]byte{}
	}
	return s.chain[len(s.chain)-1].hash
}

func (s *Store) ScanChain(ctx context.Context) (audit.Scan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var (
		scan         audit.Scan
		lastSeq      uint64
		expectedPrev [sha256.Size]byte
	)
	for i, link := range s.chain {
		if err := ctx.Err(); err != nil {
			return audit.Scan{}, err
		}
		if reason, broken := judgeLink(link, s.events[i], lastSeq, expectedPrev); broken {
			scan.Break = &audit.Break{Seq: link.seq, Reason: reason}
			return scan, nil
		}
		scan.Events++
		lastSeq = link.seq
		expectedPrev = link.hash
	}
	return scan, nil
}

func judgeLink(link chainLink, e domain.Event, lastSeq uint64, expectedPrev [sha256.Size]byte) (audit.Reason, bool) {
	switch {
	case link.seq != lastSeq+1:
		return audit.SequenceGap, true
	case link.prev != expectedPrev:
		return audit.LinkBroken, true
	case link.hash != linkHash(link.prev, e):
		return audit.HashMismatch, true
	}
	return "", false
}
