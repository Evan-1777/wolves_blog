package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"
)

// Store wraps SQLite persistence and serialized write transactions inside DATA_DIR.
type Store struct {
	db        *sql.DB
	dataDir   string
	uploadDir string
	writeMu   sync.Mutex
}

// Open opens or initializes the SQLite database and uploads directory under dataDir.
func Open(dataDir string) (*Store, error) {
	if dataDir == "" {
		return nil, errors.New("store: dataDir is required")
	}
	uploadDir := filepath.Join(dataDir, "uploads")
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		return nil, fmt.Errorf("store: create uploads dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "blog.db")
	// modernc.org/sqlite applies _pragma on every connection in the pool.
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}
	// Limit connections to avoid SQLite lock contention while permitting concurrent readers under WAL.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: ping sqlite: %w", err)
	}

	s := &Store{
		db:        db,
		dataDir:   dataDir,
		uploadDir: uploadDir,
	}
	if err := s.Migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// DB exposes the read-capable SQL handle. Callers performing writes should use WriteTx.
func (s *Store) DB() *sql.DB {
	return s.db
}

// DataDir returns the configured root data directory.
func (s *Store) DataDir() string {
	return s.dataDir
}

// UploadDir returns the uploads directory inside DataDir.
func (s *Store) UploadDir() string {
	return s.uploadDir
}

// WriteTx serializes write transactions across goroutines to prevent SQLITE_BUSY write lock contention.
func (s *Store) WriteTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ReadTx executes fn inside a read-only deferred snapshot transaction.
func (s *Store) ReadTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	return fn(tx)
}
