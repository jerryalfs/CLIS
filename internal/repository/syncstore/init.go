// Package syncstore implements domain.SyncStore on PostgreSQL through database/sql. The database's
// own guarantees carry the idempotency argument: unique keys reject duplicates, one transaction
// writes state + audit + outbox together, row locks serialize one organization, and
// FOR UPDATE SKIP LOCKED lets parallel workers claim different rows.
//
// The pgx driver is registered by driver_pgx.go, compiled only with the "postgres" build tag, so
// the rest of the project builds and tests with no third-party modules (go get pgx first).
package syncstore

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed schema.sql
var schemaSQL string

// Store is the Postgres implementation.
type Store struct {
	db           *sql.DB
	queryTimeout time.Duration
	txTimeout    time.Duration
}

// New wraps an open database. queryTimeout bounds each statement and txTimeout each whole
// transaction (config store.query_timeout and store.tx_timeout); both sit inside whatever
// deadline the caller's context already has.
func New(db *sql.DB, queryTimeout, txTimeout time.Duration) *Store {
	return &Store{db: db, queryTimeout: queryTimeout, txTimeout: txTimeout}
}

// Open connects and checks the connection within connectTimeout.
func Open(ctx context.Context, dsn string, maxOpenConns int, connectTimeout time.Duration) (*sql.DB, error) {
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres (build with -tags postgres after `go get github.com/jackc/pgx/v5`): %w", err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	pingCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}

// driverName is the database/sql driver registered by pgx's stdlib package.
const driverName = "pgx"
