package portal

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/media"
	"github.com/evan-1777/wolves_blog/internal/posts"
	"github.com/evan-1777/wolves_blog/internal/store"
)

var pngBytes = []byte{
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

func TestPortalMemosPagesProjectsAndSixKindCards(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	now := time.Date(2026, 12, 16, 16, 0, 0, 0, time.UTC)
	authSvc := auth.New(st, auth.Options{SiteURL: "http://127.0.0.1:8080", Now: func() time.Time { return now }})
	if err := authSvc.EnsureInitialOwner(context.Background(), "evan", "pass"); err != nil {
		t.Fatalf("owner: %v", err)
	}
	var userID int64
	_ = st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&userID)

	mediaSvc := media.New(st, func() time.Time { return now })
	svc := New(st, func() time.Time { return now })
	mediaSvc.SetExtraPublicChecker(svc.IsExtraPublic)
	postsSvc := posts.New(st, authSvc, 2*time.Hour)

	// Verify 7 seeded default cards using strictly 6 kinds.
	cards, err := svc.ListCards(context.Background(), false)
	if err != nil || len(cards) != 7 {
		t.Fatalf("expected 7 seeded cards, got %d err=%v", len(cards), err)
	}
	// Delete one seeded card and verify re-opening store does NOT recreate deleted card.
	if err := svc.DeleteCard(context.Background(), cards[6].ID); err != nil {
		t.Fatalf("delete seeded card: %v", err)
	}
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("re-migrate: %v", err)
	}
	cardsAfter, _ := svc.ListCards(context.Background(), false)
	if len(cardsAfter) != 6 {
		t.Fatalf("re-migration rebuilt deleted card: got %d", len(cardsAfter))
	}

	// Reject invalid card kind, invalid posts mode, and bad reorder sets.
	if _, err := svc.CreateCard(context.Background(), userID, CardInput{Kind: "video", Title: "Bad", Visible: true}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid card kind, got %v", err)
	}
	if _, err := svc.CreateCard(context.Background(), userID, CardInput{Kind: "posts", Title: "Bad", Visible: true, Config: map[string]any{"mode": "popular"}}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid posts mode, got %v", err)
	}
	if err := svc.ReorderCards(context.Background(), []int64{cardsAfter[0].ID}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for incomplete reorder IDs")
	}
	if err := svc.ReorderCards(context.Background(), []int64{cardsAfter[0].ID, cardsAfter[0].ID, cardsAfter[2].ID, cardsAfter[3].ID, cardsAfter[4].ID, cardsAfter[5].ID}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for duplicate reorder IDs")
	}

	// Media ref cleanup when hiding/deleting a custom card.
	img, err := mediaSvc.Upload(context.Background(), userID, "card.png", bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	cCard, err := svc.CreateCard(context.Background(), userID, CardInput{
		Kind:    "custom",
		Title:   "图卡",
		Visible: true,
		Config:  map[string]any{"bodyMd": "配图", "mediaId": float64(img.ID)},
	})
	if err != nil {
		t.Fatalf("create custom card: %v", err)
	}
	if _, ok, _ := mediaSvc.CanRead(context.Background(), img.ID, false, nil); !ok {
		t.Fatalf("visible card media should be public")
	}
	// Hide card -> removes media ref & blocks guest read.
	if _, err := svc.UpdateCard(context.Background(), cCard.ID, CardInput{
		Kind:    "custom",
		Title:   "图卡",
		Visible: false,
		Config:  map[string]any{"bodyMd": "配图", "mediaId": float64(img.ID)},
	}); err != nil {
		t.Fatalf("hide card: %v", err)
	}
	if _, ok, _ := mediaSvc.CanRead(context.Background(), img.ID, false, nil); ok {
		t.Fatalf("hidden card media leaked to guest")
	}

	// Memos: blank rejected, pure link allowed, javascript rejected, hide/delete withdraws.
	if _, err := svc.CreateMemo(context.Background(), userID, MemoInput{IsPublic: true}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected blank memo rejection")
	}
	if _, err := svc.CreateMemo(context.Background(), userID, MemoInput{LinkURL: "javascript:alert(1)", IsPublic: true}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected unsafe memo link rejection")
	}
	m, err := svc.CreateMemo(context.Background(), userID, MemoInput{LinkURL: "https://golang.org", IsPublic: true})
	if err != nil {
		t.Fatalf("create link-only memo: %v", err)
	}
	if _, total, _ := svc.ListMemos(context.Background(), true, 10, 0); total != 1 {
		t.Fatalf("expected 1 public memo, got %d", total)
	}
	if _, err := svc.UpdateMemo(context.Background(), m.ID, MemoInput{BodyMD: "私密短记", IsPublic: false}); err != nil {
		t.Fatalf("hide memo: %v", err)
	}
	if _, total, _ := svc.ListMemos(context.Background(), true, 10, 0); total != 0 {
		t.Fatalf("hidden memo leaked into public list")
	}

	// Pages & Projects: nav vs publish separation, unsafe project URL rejected.
	pg, err := svc.CreatePage(context.Background(), userID, PageInput{Slug: "about", Title: "关于我", BodyMD: "简介", IsPublic: true, ShowInNav: false})
	if err != nil {
		t.Fatalf("create page: %v", err)
	}
	if navPages, _ := svc.ListPages(context.Background(), true); len(navPages) != 0 {
		t.Fatalf("hidden-from-nav page appeared in nav")
	}
	if _, err := svc.GetPublicPageBySlug(context.Background(), pg.Slug); err != nil {
		t.Fatalf("direct public page failed when show_in_nav=false: %v", err)
	}
	if _, err := svc.CreateProject(context.Background(), userID, ProjectInput{Name: "Bad", URL: "javascript:void(0)", IsPublic: true}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected unsafe project URL rejection")
	}

	// Stats strictly count public items only.
	_, _ = postsSvc.Create(context.Background(), userID, posts.SaveInput{Slug: "draft-1", Title: "Draft", BodyMD: "d", Tags: []string{"HiddenTag"}, Visibility: "draft"})
	_, _ = postsSvc.Create(context.Background(), userID, posts.SaveInput{Slug: "pub-1", Title: "Pub", BodyMD: "p", Tags: []string{"PublicTag"}, Visibility: "public"})
	stats, err := svc.GetStats(context.Background())
	if err != nil || stats.PostCount != 1 || stats.MemoCount != 0 || stats.TagCount != 1 {
		t.Fatalf("unexpected public-only stats: %+v err=%v", stats, err)
	}
}
