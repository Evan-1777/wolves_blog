package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestSettingsReadingDisplayMigrationAndUpgrade(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("open fresh store: %v", err)
	}
	var codeWrap, pageScale int
	if err := s.DB().QueryRow(`SELECT code_wrap, page_scale FROM site_settings WHERE id = 1`).Scan(&codeWrap, &pageScale); err != nil {
		t.Fatalf("query fresh defaults: %v", err)
	}
	if codeWrap != 1 || pageScale != 100 {
		t.Fatalf("fresh defaults = (%d,%d), want (1,100)", codeWrap, pageScale)
	}
	if err := s.WriteTx(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE site_settings SET code_wrap = 0, page_scale = 115 WHERE id = 1`)
		return err
	}); err != nil {
		t.Fatalf("update reading settings: %v", err)
	}
	_ = s.Close()

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	if err := s2.DB().QueryRow(`SELECT code_wrap, page_scale FROM site_settings WHERE id = 1`).Scan(&codeWrap, &pageScale); err != nil {
		t.Fatalf("query reopened settings: %v", err)
	}
	if codeWrap != 0 || pageScale != 115 {
		t.Fatalf("reopen lost settings: (%d,%d)", codeWrap, pageScale)
	}
	_ = s2.Close()

	// Build a v4 database and ensure migration 5 upgrades it with defaults.
	upgradeDir := t.TempDir()
	dbPath := filepath.Join(upgradeDir, "blog.db")
	dsn := "file:" + dbPath + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	old := &Store{db: db, dataDir: upgradeDir, uploadDir: filepath.Join(upgradeDir, "uploads")}
	if err := old.ApplyMigrations(context.Background(), defaultMigrations[:4]); err != nil {
		t.Fatalf("seed v4 db: %v", err)
	}
	if _, err := db.Exec(`UPDATE site_settings SET is_open = 1, site_title = 'Existing' WHERE id = 1`); err != nil {
		t.Fatalf("seed v4 settings: %v", err)
	}
	_ = db.Close()

	upgraded, err := Open(upgradeDir)
	if err != nil {
		t.Fatalf("upgrade v4 store: %v", err)
	}
	defer func() { _ = upgraded.Close() }()
	var isOpen int
	var title string
	if err := upgraded.DB().QueryRow(`SELECT is_open, site_title, code_wrap, page_scale FROM site_settings WHERE id = 1`).Scan(&isOpen, &title, &codeWrap, &pageScale); err != nil {
		t.Fatalf("query upgraded settings: %v", err)
	}
	if isOpen != 1 || title != "Existing" || codeWrap != 1 || pageScale != 100 {
		t.Fatalf("upgrade result unexpected: open=%d title=%q wrap=%d scale=%d", isOpen, title, codeWrap, pageScale)
	}
}
