package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreInitIdempotenceForeignKeysAndFTS5(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("first Open failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "uploads")); err != nil {
		t.Fatalf("uploads dir missing: %v", err)
	}
	// Modify setting to verify second startup preserves existing data.
	if err := s.WriteTx(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE site_settings SET is_open = 1, site_title = 'Custom' WHERE id = 1`)
		return err
	}); err != nil {
		t.Fatalf("update settings failed: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close failed: %v", err)
	}

	// Re-open on same directory.
	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("second Open failed: %v", err)
	}
	defer func() { _ = s2.Close() }()

	var isOpen int
	var title string
	if err := s2.DB().QueryRow(`SELECT is_open, site_title FROM site_settings WHERE id = 1`).Scan(&isOpen, &title); err != nil {
		t.Fatalf("query settings failed: %v", err)
	}
	if isOpen != 1 || title != "Custom" {
		t.Fatalf("settings lost on reopen: is_open=%d title=%q", isOpen, title)
	}

	// Foreign keys must reject orphan sessions.
	err = s2.WriteTx(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO sessions (id, user_id, token_hash, csrf_token, expires_at, created_at) VALUES ('s1', 999, 'h1', 'c1', '2099-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
		return err
	})
	if err == nil {
		t.Fatalf("expected foreign key violation for orphan session")
	}

	// Failed migration must roll back and not advance schema_migrations.
	err = s2.ApplyMigrations(context.Background(), []Migration{
		{
			Version: 99,
			Name:    "failing_migration",
			Up: func(tx *sql.Tx) error {
				if _, err := tx.Exec(`CREATE TABLE temp_should_rollback (id INTEGER PRIMARY KEY)`); err != nil {
					return err
				}
				return errors.New("intentional boom")
			},
		},
	})
	if err == nil {
		t.Fatalf("expected failing migration error")
	}
	var migCount int
	if err := s2.DB().QueryRow(`SELECT COUNT(1) FROM schema_migrations WHERE version = 99`).Scan(&migCount); err != nil {
		t.Fatalf("check failed migration: %v", err)
	}
	if migCount != 0 {
		t.Fatalf("failed migration recorded in schema_migrations")
	}

	// Verify FTS5 trigram capability with Chinese 3-char query.
	if err := s2.WriteTx(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`CREATE VIRTUAL TABLE test_fts USING fts5(title, tokenize='trigram')`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO test_fts(title) VALUES ('博客迁移指南与笔记')`)
		return err
	}); err != nil {
		t.Fatalf("fts5 trigram setup failed: %v", err)
	}

	var matched string
	if err := s2.DB().QueryRow(`SELECT title FROM test_fts WHERE test_fts MATCH '"迁移指"'`).Scan(&matched); err != nil {
		t.Fatalf("fts5 trigram Chinese match failed: %v", err)
	}
	if matched != "博客迁移指南与笔记" {
		t.Fatalf("unexpected fts5 match: %q", matched)
	}
}
