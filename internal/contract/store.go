package contract

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/firstrun"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
	"github.com/bionis-labs/silly-cone-valley/usecases/owner"
	"github.com/bionis-labs/silly-cone-valley/usecases/progress"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
	"github.com/bionis-labs/silly-cone-valley/usecases/snooze"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type Store interface {
	roster.Repository
	feed.Log
	audit.Chain
	idempotency.Ledger
	run.Repository
	task.Repository
	firstrun.Store
	owner.Store
	room.Repository
	proposals.Repository
	asks.Repository
	shares.Repository
	progress.Repository
	confirmations.Repository
	snooze.Store
	schedules.Repository
	thread.ScheduleNotes
	chatsearch.Store
	AppendSettingsChanged(ctx context.Context, change domain.SettingsChanged) error
	Save(ctx context.Context, persona domain.Persona, events ...domain.Event) error
}

type StoreFactory func(t *testing.T) Store

var at = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

func team(t *testing.T, n int) []domain.Persona {
	t.Helper()
	return domain.Cast()[:n]
}

func create(t *testing.T, s Store, p domain.Persona) {
	t.Helper()
	require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
}

func rename(t *testing.T, s Store, p domain.Persona, to string) domain.Persona {
	t.Helper()
	name, err := domain.ParseName(to)
	require.NoError(t, err)
	renamed, event := p.Rename(name, at)
	require.NoError(t, s.Save(t.Context(), renamed, event...))
	return renamed
}

func Run(t *testing.T, newStore StoreFactory) {
	t.Helper()
	t.Run("roster", func(t *testing.T) { Roster(t, newStore) })
	t.Run("event log", func(t *testing.T) { EventLog(t, newStore) })
	t.Run("ledger", func(t *testing.T) { Ledger(t, newStore) })
	t.Run("runs", func(t *testing.T) { Runs(t, newStore) })
	t.Run("chat search", func(t *testing.T) { ChatSearch(t, newStore) })
	t.Run("work", func(t *testing.T) { Work(t, newStore) })
	t.Run("goals", func(t *testing.T) { Goals(t, newStore) })
	t.Run("first run", func(t *testing.T) { FirstRun(t, newStore) })
	t.Run("owner", func(t *testing.T) { Owner(t, newStore) })
	t.Run("schedules", func(t *testing.T) { Schedules(t, newStore) })
	t.Run("schedule notes", func(t *testing.T) { ScheduleNotes(t, newStore) })
	t.Run("snoozes", func(t *testing.T) { Snoozes(t, newStore) })
	t.Run("rooms", func(t *testing.T) { Rooms(t, newStore) })
	t.Run("note proposals", func(t *testing.T) { Proposals(t, newStore) })
	t.Run("asks", func(t *testing.T) { Asks(t, newStore) })
	t.Run("shares", func(t *testing.T) { Shares(t, newStore) })
	t.Run("progress", func(t *testing.T) { Progress(t, newStore) })
	t.Run("confirmations", func(t *testing.T) { Confirmations(t, newStore) })
	t.Run("settings changes", func(t *testing.T) { SettingsChanges(t, newStore) })
}
