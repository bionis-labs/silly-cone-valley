package feed_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

type fakeLog struct {
	history []feed.Entry
	live    chan feed.Entry
}

func newFakeLog(history ...feed.Entry) *fakeLog {
	return &fakeLog{history: history, live: make(chan feed.Entry, 16)}
}

func (l *fakeLog) After(_ context.Context, seq uint64, limit int) ([]feed.Entry, error) {
	var out []feed.Entry
	for _, e := range l.history {
		if e.Seq > seq && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func (l *fakeLog) Subscribe(context.Context) (<-chan feed.Entry, error) { return l.live, nil }

func entry(seq uint64) feed.Entry {
	return feed.Entry{Seq: seq, Event: domain.PersonaCreated{At: time.Unix(int64(seq), 0).UTC()}}
}

func collect(t *testing.T, svc *feed.Service, after uint64, until int) []uint64 {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var seen []uint64
	err := svc.Stream(ctx, after, func(e feed.Entry) error {
		seen = append(seen, e.Seq)
		if len(seen) == until {
			cancel()
		}
		return nil
	})
	require.NoError(t, err)
	return seen
}

func TestStream_ReplaysHistoryThenFollowsLive(t *testing.T) {
	log := newFakeLog(entry(1), entry(2), entry(3))
	log.live <- entry(4)
	log.live <- entry(5)

	require.Equal(t, []uint64{2, 3, 4, 5}, collect(t, feed.New(log), 1, 4))
}

func TestStream_SkipsLiveEntriesTheReplayAlreadyDelivered(t *testing.T) {
	log := newFakeLog(entry(1), entry(2), entry(3))
	log.live <- entry(2)
	log.live <- entry(3)
	log.live <- entry(4)

	require.Equal(t, []uint64{1, 2, 3, 4}, collect(t, feed.New(log), 0, 4))
}

func TestStream_TellsASlowSubscriberToResync(t *testing.T) {
	log := newFakeLog(entry(1))
	close(log.live)

	err := feed.New(log).Stream(t.Context(), 0, func(feed.Entry) error { return nil })

	require.ErrorIs(t, err, feed.ErrResync)
}

func TestStream_StopsWhenTheCallerFails(t *testing.T) {
	log := newFakeLog(entry(1), entry(2))
	boom := errors.New("client gone")

	err := feed.New(log).Stream(t.Context(), 0, func(feed.Entry) error { return boom })

	require.ErrorIs(t, err, boom)
}
