package media

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/store"
)

var validPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

func TestMediaUploadValidationAuthzAndInUseGuard(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	authSvc := auth.New(st, auth.Options{SiteURL: "http://127.0.0.1:8080", Now: func() time.Time { return now }})
	if err := authSvc.EnsureInitialOwner(context.Background(), "evan", "pass"); err != nil {
		t.Fatalf("owner: %v", err)
	}
	var userID int64
	if err := st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&userID); err != nil {
		t.Fatalf("user id: %v", err)
	}

	svc := New(st, func() time.Time { return now })

	// Disguised HTML inside .png must be rejected and leave no temp file behind.
	if _, err := svc.Upload(context.Background(), userID, "evil.png", strings.NewReader("<html><script>alert(1)</script></html>")); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType for disguised png, got %v", err)
	}
	if _, err := svc.Upload(context.Background(), userID, "icon.svg", strings.NewReader("<svg></svg>")); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType for svg, got %v", err)
	}
	entries, _ := os.ReadDir(st.UploadDir())
	if len(entries) != 0 {
		t.Fatalf("expected clean uploads dir after failed upload, got %d files", len(entries))
	}

	// Upload real PNG.
	pngItem, err := svc.Upload(context.Background(), userID, "shot.png", bytes.NewReader(validPNG))
	if err != nil {
		t.Fatalf("upload valid png: %v", err)
	}
	if pngItem.Kind != "image" || pngItem.MimeType != "image/png" {
		t.Fatalf("unexpected item metadata: %+v", pngItem)
	}

	// Unreferenced media is hidden from guests, readable by owner.
	if _, ok, _ := svc.CanRead(context.Background(), pngItem.ID, false, nil); ok {
		t.Fatalf("guest must not read unreferenced media")
	}
	if _, ok, _ := svc.CanRead(context.Background(), pngItem.ID, true, nil); !ok {
		t.Fatalf("owner must read unreferenced media")
	}

	// Bind media to a password post and grant unlock token.
	var postID int64
	unlockRaw := "unlock-secret-token"
	err = st.WriteTx(context.Background(), func(tx *sql.Tx) error {
		res, err := tx.Exec(`
			INSERT INTO posts (user_id, slug, title, body_md, visibility, password_hash, auth_version, created_at, updated_at)
			VALUES (?, 'p1', 'Locked', '![img](/media/1)', 'password', 'hash', 1, '2026-12-16T00:00:00Z', '2026-12-16T00:00:00Z')
		`, userID)
		if err != nil {
			return err
		}
		postID, _ = res.LastInsertId()
		if err := SyncRefsTx(context.Background(), tx, "post", postID, []int64{pngItem.ID}); err != nil {
			return err
		}
		_, err = tx.Exec(`
			INSERT INTO post_unlocks (token_hash, post_id, auth_version, expires_at, created_at)
			VALUES (?, ?, 1, ?, ?)
		`, auth.HashToken(unlockRaw), postID, now.Add(2*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339))
		return err
	})
	if err != nil {
		t.Fatalf("bind ref: %v", err)
	}

	// Guest without unlock token still blocked; with token succeeds.
	if _, ok, _ := svc.CanRead(context.Background(), pngItem.ID, false, nil); ok {
		t.Fatalf("guest without unlock token read password-post media")
	}
	if _, ok, _ := svc.CanRead(context.Background(), pngItem.ID, false, []string{unlockRaw}); !ok {
		t.Fatalf("guest with valid unlock token blocked from password-post media")
	}

	// Referenced media delete returns ErrInUse (409).
	if err := svc.Delete(context.Background(), pngItem.ID); !errors.Is(err, ErrInUse) {
		t.Fatalf("expected ErrInUse while referenced, got %v", err)
	}

	// Remove ref, then delete succeeds and deletes file from disk.
	_ = st.WriteTx(context.Background(), func(tx *sql.Tx) error {
		return SyncRefsTx(context.Background(), tx, "post", postID, nil)
	})
	if err := svc.Delete(context.Background(), pngItem.ID); err != nil {
		t.Fatalf("delete unreferenced media failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(st.UploadDir(), pngItem.StoredName)); !os.IsNotExist(err) {
		t.Fatalf("file still exists on disk after delete")
	}
}
