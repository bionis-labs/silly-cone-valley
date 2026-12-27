package sqlite

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync"
	"time"
)

const closeWait = 5 * time.Second

var errPoolClosed = errors.New("sqlite: the store is closed")

type sqliteConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

type poolConnector struct {
	driver.Connector
	mu     sync.Mutex
	closed bool
	open   sync.WaitGroup
}

func (c *poolConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if !c.admit() {
		return nil, errPoolClosed
	}
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		c.open.Done()
		return nil, err
	}
	return pooledConn{sqliteConn: conn.(sqliteConn), closed: c.open.Done}, nil
}

func (c *poolConnector) admit() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	c.open.Add(1)
	return true
}

func (c *poolConnector) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	done := make(chan struct{})
	go func() {
		c.open.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-time.After(closeWait):
		return fmt.Errorf("sqlite: a query is still running %s after the close", closeWait)
	}
}

type pooledConn struct {
	sqliteConn
	closed func()
}

func (c pooledConn) Close() error {
	defer c.closed()
	return c.sqliteConn.Close()
}
