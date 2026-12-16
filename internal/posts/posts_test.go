package posts

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/media"
	"github.com/evan-1777/wolves_blog/internal/store"
)

var tinyPNG = []byte{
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

func TestPostsCRUDRevisionsPasswordBlankRetentionAndUnlockExpiry(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	now := time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)
	authSvc := auth.New(st, auth.Options{SiteURL: "http://127.0.0.1:8080", Now: func() time.Time { return now }})
	if err := authSvc.EnsureInitialOwner(context.Background(), "evan", "pass"); err != nil {
		t.Fatalf("owner: %v", err)
	}
	var userID int64
	if err := st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&userID); err != nil {
		t.Fatalf("user id: %v", err)
	}
	mediaSvc := media.New(st, func() time.Time { return now })
	cover, err := mediaSvc.Upload(context.Background(), userID, "cover.png", bytes.NewReader(tinyPNG))
	if err != nil {
		t.Fatalf("upload cover: %v", err)
	}

	svc := New(st, authSvc, 2*time.Hour)

	// Missing cover_media_id must fail without partial commit.
	missingCover := int64(999)
	if _, err := svc.Create(context.Background(), userID, SaveInput{
		Slug:         "bad-cover",
		Title:        "Bad Cover",
		CoverMediaID: &missingCover,
		BodyMD:       "hello",
		Visibility:   "draft",
	}); !errors.Is(err, ErrMediaNotFound) {
		t.Fatalf("expected ErrMediaNotFound, got %v", err)
	}
	if _, total, _ := svc.ListAdmin(context.Background(), ListFilter{}); total != 0 {
		t.Fatalf("partial post persisted on failed create")
	}

	// Create draft with cover & duplicate tags deduplicated.
	p, err := svc.Create(context.Background(), userID, SaveInput{
		Slug:         "hello-world",
		Title:        "初始草稿",
		CoverMediaID: &cover.ID,
		BodyMD:       "## 小节\n\n草稿内容",
		CategoryName: "工程",
		Tags:         []string{"Go", "go", "SQLite"},
		Visibility:   "draft",
	})
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	if p.Revision != 1 || len(p.Tags) != 2 || p.PublishedAt != nil || p.CoverMediaID == nil {
		t.Fatalf("unexpected created draft: %+v", p)
	}

	// Public query must never include draft.
	if pub, total, _ := svc.ListPublic(context.Background(), ListFilter{}); total != 0 || len(pub) != 0 {
		t.Fatalf("draft leaked into public list")
	}

	// Transition to password without password rejected.
	if _, err := svc.Update(context.Background(), p.ID, SaveInput{
		Slug:       p.Slug,
		Title:      "私密审阅",
		BodyMD:     p.BodyMD,
		Visibility: "password",
		Revision:   p.Revision,
	}); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("expected ErrPasswordRequired, got %v", err)
	}

	// Set password state.
	p, err = svc.Update(context.Background(), p.ID, SaveInput{
		Slug:         p.Slug,
		Title:        "口令文",
		BodyMD:       "初版口令正文",
		Visibility:   "password",
		Password:     "film",
		CategoryName: "工程",
		Tags:         []string{"Go"},
		Revision:     p.Revision,
	})
	if err != nil {
		t.Fatalf("update to password: %v", err)
	}

	// Unlock with wrong password fails, right password succeeds.
	if _, _, _, err := svc.UnlockPost(context.Background(), "1.1.1.1", p.Slug, "wrong"); !errors.Is(err, ErrInvalidPostPassword) {
		t.Fatalf("expected ErrInvalidPostPassword, got %v", err)
	}
	_, unlockTok, _, err := svc.UnlockPost(context.Background(), "1.1.1.1", p.Slug, "film")
	if err != nil {
		t.Fatalf("unlock failed: %v", err)
	}
	if ok, _ := svc.VerifyUnlock(context.Background(), p.ID, unlockTok); !ok {
		t.Fatalf("unlock token did not verify")
	}

	// Re-editing body while leaving Password blank must preserve unlock grant!
	p, err = svc.Update(context.Background(), p.ID, SaveInput{
		Slug:         p.Slug,
		Title:        "口令文修订",
		BodyMD:       "修订错别字后的正文",
		Visibility:   "password",
		Password:     "",
		CategoryName: "工程",
		Tags:         []string{"Go"},
		Revision:     p.Revision,
	})
	if err != nil {
		t.Fatalf("re-edit with blank password failed: %v", err)
	}
	if ok, _ := svc.VerifyUnlock(context.Background(), p.ID, unlockTok); !ok {
		t.Fatalf("blank password edit invalidated existing unlock token")
	}

	// Stale revision rejected with ErrRevisionConflict.
	if _, err := svc.Update(context.Background(), p.ID, SaveInput{
		Slug:       p.Slug,
		Title:      "并发旧稿",
		BodyMD:     "old",
		Visibility: "password",
		Revision:   p.Revision - 1,
	}); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("expected ErrRevisionConflict, got %v", err)
	}

	// Changing password invalidates old grant.
	p, err = svc.Update(context.Background(), p.ID, SaveInput{
		Slug:       p.Slug,
		Title:      "改密后",
		BodyMD:     p.BodyMD,
		Visibility: "password",
		Password:   "film-v2",
		Revision:   p.Revision,
	})
	if err != nil {
		t.Fatalf("change password failed: %v", err)
	}
	if ok, _ := svc.VerifyUnlock(context.Background(), p.ID, unlockTok); ok {
		t.Fatalf("old unlock token remained valid after password change")
	}

	// Unlock with new password, publish -> preserves publishedAt, invalidates unlock token.
	_, unlockTok2, _, err := svc.UnlockPost(context.Background(), "1.1.1.1", p.Slug, "film-v2")
	if err != nil {
		t.Fatalf("unlock v2 failed: %v", err)
	}
	p, err = svc.Update(context.Background(), p.ID, SaveInput{
		Slug:         p.Slug,
		Title:        "正式公开",
		BodyMD:       "公开内容",
		Visibility:   "public",
		CategoryName: "工程",
		Tags:         []string{"Go"},
		Revision:     p.Revision,
	})
	if err != nil || p.PublishedAt == nil {
		t.Fatalf("publish failed: err=%v post=%+v", err, p)
	}
	if ok, _ := svc.VerifyUnlock(context.Background(), p.ID, unlockTok2); ok {
		t.Fatalf("unlock token remained valid after switching to public")
	}
	firstPub := *p.PublishedAt

	// Subsequent update preserves first published_at.
	now = now.Add(3 * time.Hour)
	p, err = svc.Update(context.Background(), p.ID, SaveInput{
		Slug:         p.Slug,
		Title:        "二次公开更新",
		BodyMD:       "更新公开内容",
		Visibility:   "public",
		CategoryName: "工程",
		Tags:         []string{"Go"},
		Revision:     p.Revision,
	})
	if err != nil || p.PublishedAt == nil || *p.PublishedAt != firstPub {
		t.Fatalf("publishedAt mutated: got %v want %s", p.PublishedAt, firstPub)
	}

	// Cover clear removes cover_media_id so media delete succeeds.
	p, err = svc.Update(context.Background(), p.ID, SaveInput{
		Slug:         p.Slug,
		Title:        p.Title,
		BodyMD:       p.BodyMD,
		CoverMediaID: nil,
		Visibility:   "public",
		Revision:     p.Revision,
	})
	if err != nil {
		t.Fatalf("clear cover: %v", err)
	}
	if err := mediaSvc.Delete(context.Background(), cover.ID); err != nil {
		t.Fatalf("delete cleared cover media failed: %v", err)
	}
}
