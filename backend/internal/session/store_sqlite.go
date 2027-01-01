package session

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // pure Go: the release image is built with CGO_ENABLED=0
)

// SQLiteStore keeps the revocation list as one JSON row in the dashboard's
// SQLite database.
type SQLiteStore struct {
	db *sql.DB
	// Serialises writers in this process; other processes sharing the file
	// are serialised by BEGIN IMMEDIATE.
	mu sync.Mutex
}

func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	// _txlock=immediate: transactions take the write lock up front. With the
	// default deferred BEGIN, two read-then-write transactions on a WAL
	// database can fail with SQLITE_BUSY_SNAPSHOT (517) instead of waiting.
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS auth_revocations (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		state TEXT NOT NULL
	)`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to create auth_revocations table: %w", err)
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Load(ctx context.Context) (State, error) {
	return load(ctx, s.db)
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func load(ctx context.Context, q queryer) (State, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT state FROM auth_revocations WHERE id = 1`).Scan(&raw)
	if err == sql.ErrNoRows {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return State{}, fmt.Errorf("invalid revocation state: %w", err)
	}
	return st, nil
}

// Update runs the read-modify-write in one immediate transaction, retrying
// the whole transaction if the database stays busy.
func (s *SQLiteStore) Update(ctx context.Context, mutate func(*State)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = s.update(ctx, mutate); err == nil || !isBusy(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 50 * time.Millisecond):
		}
	}
	return err
}

func isBusy(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "SQLITE_BUSY") || strings.Contains(msg, "database is locked")
}

func (s *SQLiteStore) update(ctx context.Context, mutate func(*State)) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	st, err := load(ctx, tx)
	if err != nil {
		return err
	}
	st.ensureMaps()
	mutate(&st)
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO auth_revocations (id, state) VALUES (1, ?)
		 ON CONFLICT(id) DO UPDATE SET state = excluded.state`, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) Close() error { return s.db.Close() }
