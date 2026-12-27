package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"sync"

	"modernc.org/sqlite"
)

const (
	busyTimeoutMillis = 5000
	readerConnections = 4
)

type Store struct {
	writer  *sql.DB
	readers *sql.DB
	writeMu sync.Mutex
	subs    *subscribers
}

func Open(ctx context.Context, path string) (*Store, error) {
	writer, err := openPool(path, "immediate", false)
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	if err := migrate(ctx, writer); err != nil {
		return nil, errors.Join(err, writer.Close())
	}
	readers, err := openPool(path, "deferred", true)
	if err != nil {
		return nil, errors.Join(err, writer.Close())
	}
	readers.SetMaxOpenConns(readerConnections)
	if err := readers.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("sqlite: open readers: %w", err), writer.Close(), readers.Close())
	}
	return &Store{writer: writer, readers: readers, subs: newSubscribers()}, nil
}

func (s *Store) Close() error {
	s.subs.closeAll()
	return errors.Join(s.writer.Close(), s.readers.Close())
}

func openPool(path, txLock string, readOnly bool) (*sql.DB, error) {
	query := url.Values{}
	query.Add("_txlock", txLock)
	query.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMillis))
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", "synchronous(NORMAL)")
	if readOnly {
		query.Add("_pragma", "query_only(1)")
	} else {
		query.Add("_pragma", "journal_mode(WAL)")
	}
	dsn := (&url.URL{Scheme: "file", Opaque: url.PathEscape(path), RawQuery: query.Encode()}).String()
	connector, err := sqlite.NewConnector(dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %q: %w", path, err)
	}
	return sql.OpenDB(&poolConnector{Connector: connector}), nil
}
