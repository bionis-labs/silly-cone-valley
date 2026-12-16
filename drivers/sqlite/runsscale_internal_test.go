package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type countingConnector struct {
	inner   driver.Driver
	dsn     string
	queries *atomic.Int64
}

func (c countingConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := c.inner.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return countingConn{Conn: conn, queries: c.queries}, nil
}

func (c countingConnector) Driver() driver.Driver { return c.inner }

type countingConn struct {
	driver.Conn
	queries *atomic.Int64
}

func (c countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	c.queries.Add(1)
	return queryer.QueryContext(ctx, query, args)
}

func (c countingConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	return c.Conn.(driver.ConnBeginTx).BeginTx(ctx, options)
}

func countedStore(t *testing.T) (*Store, *atomic.Int64) {
	t.Helper()
	path := t.TempDir() + "/engine.db"
	store, err := Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	plain, err := sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)
	queries := &atomic.Int64{}
	counted := sql.OpenDB(countingConnector{inner: plain.Driver(), dsn: "file:" + path + "?_pragma=query_only(1)", queries: queries})
	t.Cleanup(func() { require.NoError(t, counted.Close()) })
	require.NoError(t, plain.Close())
	store.readers = counted
	return store, queries
}

func savedRuns(t *testing.T, store *Store, ended, live int) {
	t.Helper()
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	for n := 1; n <= ended+live; n++ {
		id := fmt.Sprintf("%08x-0000-4000-8000-%012x", n, n)
		workspace, err := domain.ParseWorkspace("/data/ws/" + id)
		require.NoError(t, err)
		r, _ := domain.StartRunInSession(domain.RunID(id), "erlich", workspace, model, 0, false, "", false, at)
		request := domain.ApprovalRequest{ID: domain.ApprovalID(fmt.Sprintf("%08x-1111-4111-8111-%012x", n, n)), ToolUseID: "toolu_1", Tool: "Bash", Input: []byte(`{"command":"ls"}`), Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk}
		r, _, err = r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, at)
		require.NoError(t, err)
		r, _, err = r.OpenApproval(request, at)
		require.NoError(t, err)
		if n <= ended {
			r, _, err = r.Stop(domain.ProcessExit{}, at)
			require.NoError(t, err)
		}
		require.NoError(t, store.SaveRun(t.Context(), r))
	}
}

func TestRuns_EveryReadAsksForApprovalsOnceWhateverTheNumberOfRuns(t *testing.T) {
	store, queries := countedStore(t)
	savedRuns(t, store, 40, 3)
	reads := map[string]func() error{
		"full": func() error { _, err := store.Runs(t.Context()); return err },
		"live": func() error { _, err := store.LiveRuns(t.Context()); return err },
		"page": func() error { _, err := store.RunsBefore(t.Context(), "", 0, 25); return err },
		"one": func() error {
			_, err := store.GetRun(t.Context(), domain.RunID(fmt.Sprintf("%08x-0000-4000-8000-%012x", 5, 5)))
			return err
		},
		"by-ticket": func() error {
			_, err := store.RunOfApproval(t.Context(), domain.ApprovalID(fmt.Sprintf("%08x-1111-4111-8111-%012x", 5, 5)))
			return err
		},
	}
	for name, read := range reads {
		before := queries.Load()

		require.NoError(t, read(), name)

		require.Positive(t, queries.Load()-before, name)
		require.LessOrEqual(t, queries.Load()-before, int64(3), name)
	}
}

func TestRuns_TheLiveReadListsOnlyWhatIsNotEnded(t *testing.T) {
	store, _ := countedStore(t)
	savedRuns(t, store, 40, 3)

	snap, err := store.LiveRuns(t.Context())

	require.NoError(t, err)
	require.Len(t, snap.Runs, 3)
}

func planOf(t *testing.T, store *Store, query string, args ...any) string {
	t.Helper()
	rows, err := store.readers.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	require.NoError(t, err)
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		lines = append(lines, detail)
	}
	return strings.Join(lines, "\n")
}

func TestRuns_TheIndexesAnswerEveryQueryTheStoreRunsWithoutScanningTheHistory(t *testing.T) {
	store, _ := countedStore(t)
	savedRuns(t, store, 60, 2)
	cases := map[string]struct {
		query string
		args  []any
		index string
	}{
		"the live runs":                        {runsQuery(liveRunsWhere + allTail), nil, "runs_not_ended"},
		"a page of every persona's runs":       {runsQuery(pageWhere + pageTail), []any{100, 51}, "runs_position"},
		"a page of one persona's runs":         {runsQuery(personaPageWhere + pageTail), []any{"erlich", 100, 51}, "runs_persona"},
		"the next position of a new run":       {nextRunPosition, nil, "runs_position"},
		"the approvals of the live runs":       {approvalsQuery(liveRunsWhere + allTail), nil, "sqlite_autoindex_approvals"},
		"the run of an approval":               {runsQuery(runOfApprovalWhere + allTail), []any{"x"}, "sqlite_autoindex"},
		"the runs touched after a sequence":    {runsTouchedQuery, []any{5}, "PRIMARY KEY"},
		"the approvals of a page of every run": {approvalsQuery(pageWhere + pageTail), []any{100, 51}, "sqlite_autoindex_approvals"},
	}

	for name, c := range cases {
		got := planOf(t, store, c.query, c.args...)

		require.Contains(t, got, c.index, name+"\n"+got)
	}
}
