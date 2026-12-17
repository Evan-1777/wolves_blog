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
	var codeWrap, pageScale, showMemos int
	if err := s.DB().QueryRow(`SELECT code_wrap, page_scale, show_memos FROM site_settings WHERE id = 1`).Scan(&codeWrap, &pageScale, &showMemos); err != nil {
		t.Fatalf("query fresh defaults: %v", err)
	}
	if codeWrap != 1 || pageScale != 100 || showMemos != 1 {
		t.Fatalf("fresh defaults = (%d,%d,%d), want (1,100,1)", codeWrap, pageScale, showMemos)
	}
	if err := s.WriteTx(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE site_settings SET code_wrap = 0, page_scale = 115, show_memos = 0 WHERE id = 1`)
		return err
	}); err != nil {
		t.Fatalf("update reading settings: %v", err)
	}
	// Re-running Migrate on the same store is idempotent.
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatalf("repeat migrate: %v", err)
	}
	_ = s.Close()

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	if err := s2.DB().QueryRow(`SELECT code_wrap, page_scale, show_memos FROM site_settings WHERE id = 1`).Scan(&codeWrap, &pageScale, &showMemos); err != nil {
		t.Fatalf("query reopened settings: %v", err)
	}
	if codeWrap != 0 || pageScale != 115 || showMemos != 0 {
		t.Fatalf("reopen lost settings: (%d,%d,%d)", codeWrap, pageScale, showMemos)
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
	if err := upgraded.DB().QueryRow(`SELECT is_open, site_title, code_wrap, page_scale, show_memos FROM site_settings WHERE id = 1`).Scan(&isOpen, &title, &codeWrap, &pageScale, &showMemos); err != nil {
		t.Fatalf("query upgraded settings: %v", err)
	}
	if isOpen != 1 || title != "Existing" || codeWrap != 1 || pageScale != 100 || showMemos != 1 {
		t.Fatalf("upgrade result unexpected: open=%d title=%q wrap=%d scale=%d memos=%d", isOpen, title, codeWrap, pageScale, showMemos)
	}

	// Build a v5 database and ensure migration 6 adds show_memos without resetting display settings.
	v5Dir := t.TempDir()
	v5Path := filepath.Join(v5Dir, "blog.db")
	v5DSN := "file:" + v5Path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	v5DB, err := sql.Open("sqlite", v5DSN)
	if err != nil {
		t.Fatalf("open raw v5 sqlite: %v", err)
	}
	v5Store := &Store{db: v5DB, dataDir: v5Dir, uploadDir: filepath.Join(v5Dir, "uploads")}
	if err := v5Store.ApplyMigrations(context.Background(), defaultMigrations[:5]); err != nil {
		t.Fatalf("seed v5 db: %v", err)
	}
	if _, err := v5DB.Exec(`UPDATE site_settings SET is_open = 1, code_wrap = 0, page_scale = 115 WHERE id = 1`); err != nil {
		t.Fatalf("seed v5 settings: %v", err)
	}
	_ = v5DB.Close()

	upgradedV5, err := Open(v5Dir)
	if err != nil {
		t.Fatalf("upgrade v5 store: %v", err)
	}
	defer func() { _ = upgradedV5.Close() }()
	if err := upgradedV5.DB().QueryRow(`SELECT is_open, code_wrap, page_scale, show_memos FROM site_settings WHERE id = 1`).Scan(&isOpen, &codeWrap, &pageScale, &showMemos); err != nil {
		t.Fatalf("query upgraded v5 settings: %v", err)
	}
	if isOpen != 1 || codeWrap != 0 || pageScale != 115 || showMemos != 1 {
		t.Fatalf("v5 upgrade result unexpected: open=%d wrap=%d scale=%d memos=%d", isOpen, codeWrap, pageScale, showMemos)
	}
}
