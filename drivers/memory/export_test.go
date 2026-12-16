package memory

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Tamperer struct{ s *Store }

func NewTamperer(s *Store) Tamperer { return Tamperer{s: s} }

func (tp Tamperer) index(t *testing.T, seq uint64) int {
	t.Helper()
	i := slices.IndexFunc(tp.s.chain, func(l chainLink) bool { return l.seq == seq })
	require.GreaterOrEqual(t, i, 0, "no event with sequence %d", seq)
	return i
}

func (tp Tamperer) ChangeEvent(t *testing.T, seq uint64) {
	t.Helper()
	tp.s.mu.Lock()
	defer tp.s.mu.Unlock()
	name, err := domain.ParseName("Tampered")
	require.NoError(t, err)
	tp.s.events[tp.index(t, seq)] = domain.PersonaUpdated{To: name}
}

func (tp Tamperer) DeleteEvent(t *testing.T, seq uint64) {
	t.Helper()
	tp.s.mu.Lock()
	defer tp.s.mu.Unlock()
	i := tp.index(t, seq)
	tp.s.events = slices.Delete(tp.s.events, i, i+1)
	tp.s.chain = slices.Delete(tp.s.chain, i, i+1)
}

func (tp Tamperer) BreakLink(t *testing.T, seq uint64) {
	t.Helper()
	tp.s.mu.Lock()
	defer tp.s.mu.Unlock()
	tp.s.chain[tp.index(t, seq)].prev = [32]byte{1}
}
