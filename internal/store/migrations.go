package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Migration struct {
	Version int
	Name    string
	Up      func(tx *sql.Tx) error
}

var defaultMigrations = []Migration{
	{
		Version: 1,
		Name:    "init_auth_and_settings",
		Up: func(tx *sql.Tx) error {
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS users (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					username TEXT NOT NULL UNIQUE,
					password_hash TEXT NOT NULL,
					role TEXT NOT NULL DEFAULT 'owner',
					created_at TEXT NOT NULL,
					updated_at TEXT NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS sessions (
					id TEXT PRIMARY KEY,
					user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					token_hash TEXT NOT NULL UNIQUE,
					csrf_token TEXT NOT NULL,
					expires_at TEXT NOT NULL,
					created_at TEXT NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id)`,
				`CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at)`,
				`CREATE TABLE IF NOT EXISTS site_settings (
					id INTEGER PRIMARY KEY CHECK (id = 1),
					is_open INTEGER NOT NULL DEFAULT 0,
					site_title TEXT NOT NULL DEFAULT 'Wolves',
					site_subtitle TEXT NOT NULL DEFAULT '记录系统设计与日常思考',
					maintenance_title TEXT NOT NULL DEFAULT '站点维护中',
					maintenance_note TEXT NOT NULL DEFAULT '站点正在整理更新，稍后恢复访问。',
					maintenance_contact TEXT NOT NULL DEFAULT '',
					updated_at TEXT NOT NULL
				)`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(stmt); err != nil {
					return err
				}
			}
			now := time.Now().UTC().Format(time.RFC3339)
			_, err := tx.Exec(
				`INSERT OR IGNORE INTO site_settings (id, is_open, updated_at) VALUES (1, 0, ?)`,
				now,
			)
			return err
		},
	},
	{
		Version: 2,
		Name:    "media_categories_tags_posts_unlocks",
		Up: func(tx *sql.Tx) error {
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS media (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
					original_name TEXT NOT NULL,
					stored_name TEXT NOT NULL UNIQUE,
					mime_type TEXT NOT NULL,
					kind TEXT NOT NULL CHECK (kind IN ('image', 'file')),
					size_bytes INTEGER NOT NULL,
					sha256 TEXT NOT NULL,
					created_at TEXT NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS categories (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					slug TEXT NOT NULL UNIQUE,
					name TEXT NOT NULL UNIQUE
				)`,
				`CREATE TABLE IF NOT EXISTS tags (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					slug TEXT NOT NULL UNIQUE,
					name TEXT NOT NULL UNIQUE
				)`,
				`CREATE TABLE IF NOT EXISTS posts (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
					slug TEXT NOT NULL UNIQUE,
					title TEXT NOT NULL,
					summary TEXT NOT NULL DEFAULT '',
					cover_media_id INTEGER NULL REFERENCES media(id) ON DELETE RESTRICT,
					body_md TEXT NOT NULL DEFAULT '',
					category_id INTEGER NULL REFERENCES categories(id) ON DELETE SET NULL,
					visibility TEXT NOT NULL CHECK (visibility IN ('public', 'private', 'draft', 'password')),
					password_hash TEXT NOT NULL DEFAULT '',
					auth_version INTEGER NOT NULL DEFAULT 1,
					published_at TEXT NULL,
					revision INTEGER NOT NULL DEFAULT 1,
					view_count INTEGER NOT NULL DEFAULT 0,
					created_at TEXT NOT NULL,
					updated_at TEXT NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_posts_visibility_pub ON posts(visibility, published_at DESC, id DESC)`,
				`CREATE INDEX IF NOT EXISTS idx_posts_category ON posts(category_id)`,
				`CREATE TABLE IF NOT EXISTS post_tags (
					post_id INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
					tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
					PRIMARY KEY (post_id, tag_id)
				)`,
				`CREATE INDEX IF NOT EXISTS idx_post_tags_tag ON post_tags(tag_id)`,
				`CREATE TABLE IF NOT EXISTS media_refs (
					media_id INTEGER NOT NULL REFERENCES media(id) ON DELETE RESTRICT,
					source_type TEXT NOT NULL CHECK (source_type IN ('post', 'memo', 'page', 'card', 'project')),
					source_id INTEGER NOT NULL,
					PRIMARY KEY (media_id, source_type, source_id)
				)`,
				`CREATE INDEX IF NOT EXISTS idx_media_refs_source ON media_refs(source_type, source_id)`,
				`CREATE TABLE IF NOT EXISTS post_unlocks (
					token_hash TEXT PRIMARY KEY,
					post_id INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
					auth_version INTEGER NOT NULL,
					expires_at TEXT NOT NULL,
					created_at TEXT NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_post_unlocks_post ON post_unlocks(post_id)`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(stmt); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 3,
		Name:    "portal_memos_pages_projects_home_cards",
		Up: func(tx *sql.Tx) error {
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS memos (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
					body_md TEXT NOT NULL DEFAULT '',
					link_url TEXT NOT NULL DEFAULT '',
					is_public INTEGER NOT NULL DEFAULT 1,
					created_at TEXT NOT NULL,
					updated_at TEXT NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_memos_public_created ON memos(is_public, created_at DESC, id DESC)`,
				`CREATE TABLE IF NOT EXISTS pages (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
					slug TEXT NOT NULL UNIQUE,
					title TEXT NOT NULL,
					body_md TEXT NOT NULL DEFAULT '',
					is_public INTEGER NOT NULL DEFAULT 1,
					show_in_nav INTEGER NOT NULL DEFAULT 1,
					sort_order INTEGER NOT NULL DEFAULT 0,
					created_at TEXT NOT NULL,
					updated_at TEXT NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS projects (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
					name TEXT NOT NULL,
					description TEXT NOT NULL DEFAULT '',
					url TEXT NOT NULL DEFAULT '',
					icon_media_id INTEGER NULL REFERENCES media(id) ON DELETE RESTRICT,
					is_public INTEGER NOT NULL DEFAULT 1,
					sort_order INTEGER NOT NULL DEFAULT 0,
					created_at TEXT NOT NULL,
					updated_at TEXT NOT NULL
				)`,
				`CREATE TABLE IF NOT EXISTS home_cards (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
					kind TEXT NOT NULL CHECK (kind IN ('profile', 'posts', 'memos', 'projects', 'custom', 'stats')),
					title TEXT NOT NULL DEFAULT '',
					visible INTEGER NOT NULL DEFAULT 1,
					sort_order INTEGER NOT NULL DEFAULT 0,
					config_json TEXT NOT NULL DEFAULT '{}',
					created_at TEXT NOT NULL,
					updated_at TEXT NOT NULL
				)`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(stmt); err != nil {
					return err
				}
			}

			now := time.Now().UTC().Format(time.RFC3339)
			type seedCard struct {
				kind, title, cfg string
				order            int
			}
			seeds := []seedCard{
				{"posts", "精选文章", `{"mode":"featured"}`, 0},
				{"profile", "关于我", `{"name":"Evan","bio":"关注系统设计、自托管工具与工程实践。"}`, 1},
				{"posts", "最新文章", `{"mode":"latest","limit":4}`, 2},
				{"memos", "近期随手记", `{"limit":4}`, 3},
				{"projects", "项目与工具", `{"limit":4}`, 4},
				{"custom", "公告与片段", `{"bodyMd":"长期写作，持续整理。"}`, 5},
				{"stats", "站点概览", `{"showPosts":true,"showMemos":true,"showTags":true,"showViews":true}`, 6},
			}
			for _, sc := range seeds {
				if _, err := tx.Exec(
					`INSERT INTO home_cards (user_id, kind, title, visible, sort_order, config_json, created_at, updated_at) VALUES (NULL, ?, ?, 1, ?, ?, ?, ?)`,
					sc.kind, sc.title, sc.order, sc.cfg, now, now,
				); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 4,
		Name:    "search_docs_and_fts5_trigram",
		Up: func(tx *sql.Tx) error {
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS search_docs (
					doc_key TEXT PRIMARY KEY,
					source_type TEXT NOT NULL CHECK (source_type IN ('post', 'memo', 'page')),
					source_id INTEGER NOT NULL,
					slug_or_url TEXT NOT NULL,
					title TEXT NOT NULL,
					body_plain TEXT NOT NULL,
					taxonomy_text TEXT NOT NULL,
					combined_lower TEXT NOT NULL,
					sort_ts TEXT NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS idx_search_docs_source ON search_docs(source_type, source_id)`,
				`CREATE VIRTUAL TABLE IF NOT EXISTS search_fts USING fts5(doc_key UNINDEXED, content, tokenize='trigram')`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(stmt); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 5,
		Name:    "reading_display_settings",
		Up: func(tx *sql.Tx) error {
			stmts := []string{
				`ALTER TABLE site_settings ADD COLUMN code_wrap INTEGER NOT NULL DEFAULT 1`,
				`ALTER TABLE site_settings ADD COLUMN page_scale INTEGER NOT NULL DEFAULT 100`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(stmt); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		Version: 6,
		Name:    "memo_visibility_setting",
		Up: func(tx *sql.Tx) error {
			_, err := tx.Exec(`ALTER TABLE site_settings ADD COLUMN show_memos INTEGER NOT NULL DEFAULT 1`)
			return err
		},
	},
}

// Migrate applies all pending built-in migrations cleanly.
func (s *Store) Migrate(ctx context.Context) error {
	return s.ApplyMigrations(ctx, defaultMigrations)
}

// ApplyMigrations applies the given ordered migrations transactionally.
func (s *Store) ApplyMigrations(ctx context.Context, migrations []Migration) error {
	return s.WriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TEXT NOT NULL
		)`); err != nil {
			return fmt.Errorf("store: ensure schema_migrations: %w", err)
		}

		for _, m := range migrations {
			var exists int
			if err := tx.QueryRow(`SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, m.Version).Scan(&exists); err != nil {
				return fmt.Errorf("store: check migration %d: %w", m.Version, err)
			}
			if exists > 0 {
				continue
			}
			if err := m.Up(tx); err != nil {
				return fmt.Errorf("store: migration %d (%s): %w", m.Version, m.Name, err)
			}
			if _, err := tx.Exec(
				`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
				m.Version, m.Name, time.Now().UTC().Format(time.RFC3339),
			); err != nil {
				return fmt.Errorf("store: record migration %d: %w", m.Version, err)
			}
		}
		return nil
	})
}
