package posts

import (
	"context"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/store"
)

func TestOwnerVisibilityListingAndTaxonomies(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	authSvc := auth.New(st, auth.Options{SiteURL: "http://127.0.0.1:8080", Now: func() time.Time { return now }})
	if err := authSvc.EnsureInitialOwner(context.Background(), "evan", "pass"); err != nil {
		t.Fatalf("owner: %v", err)
	}
	var userID int64
	if err := st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&userID); err != nil {
		t.Fatalf("user id: %v", err)
	}
	svc := New(st, authSvc, 2*time.Hour)

	// Public and private share timestamps to verify id DESC tie-breaking.
	if _, err := svc.Create(context.Background(), userID, SaveInput{
		Slug: "priv-one", Title: "Private One", BodyMD: "secret body",
		CategoryName: "私密分类", Tags: []string{"secret"}, Visibility: "private",
	}); err != nil {
		t.Fatalf("create private: %v", err)
	}
	if _, err := svc.Create(context.Background(), userID, SaveInput{
		Slug: "pub-one", Title: "Public One", BodyMD: "public body",
		CategoryName: "公开分类", Tags: []string{"go"}, Visibility: "public",
	}); err != nil {
		t.Fatalf("create public: %v", err)
	}
	now = now.Add(time.Minute)
	if _, err := svc.Create(context.Background(), userID, SaveInput{
		Slug: "draft-one", Title: "Draft One", BodyMD: "draft body",
		CategoryName: "草稿分类", Tags: []string{"drafttag"}, Visibility: "draft",
	}); err != nil {
		t.Fatalf("create draft: %v", err)
	}
	if _, err := svc.Create(context.Background(), userID, SaveInput{
		Slug: "pw-one", Title: "Password One", BodyMD: "pw body", Password: "secret",
		CategoryName: "口令分类", Tags: []string{"pwtag"}, Visibility: "password",
	}); err != nil {
		t.Fatalf("create password: %v", err)
	}

	ownerItems, ownerTotal, err := svc.ListOwner(context.Background(), ListFilter{})
	if err != nil {
		t.Fatalf("list owner: %v", err)
	}
	if ownerTotal != 2 || len(ownerItems) != 2 {
		t.Fatalf("owner list expected 2 items, got total=%d len=%d", ownerTotal, len(ownerItems))
	}
	if ownerItems[0].Slug != "pub-one" || ownerItems[1].Slug != "priv-one" {
		t.Fatalf("owner list order unexpected: %s, %s", ownerItems[0].Slug, ownerItems[1].Slug)
	}
	for _, p := range ownerItems {
		if p.Visibility == "draft" || p.Visibility == "password" {
			t.Fatalf("owner list leaked restricted visibility %q", p.Visibility)
		}
	}

	ownerPage, ownerPageTotal, err := svc.ListOwner(context.Background(), ListFilter{Limit: 1, Offset: 1})
	if err != nil || ownerPageTotal != 2 || len(ownerPage) != 1 || ownerPage[0].Slug != "priv-one" {
		t.Fatalf("owner pagination failed: err=%v total=%d items=%+v", err, ownerPageTotal, ownerPage)
	}

	pubItems, pubTotal, err := svc.ListPublic(context.Background(), ListFilter{})
	if err != nil || pubTotal != 1 || len(pubItems) != 1 || pubItems[0].Slug != "pub-one" {
		t.Fatalf("public list failed: err=%v total=%d items=%+v", err, pubTotal, pubItems)
	}
	hiddenCat, hiddenTotal, err := svc.ListPublic(context.Background(), ListFilter{CategorySlug: "私密分类"})
	if err != nil || hiddenTotal != 0 || len(hiddenCat) != 0 {
		t.Fatalf("public list exposed private category: err=%v total=%d", err, hiddenTotal)
	}

	ownerCats, err := svc.ListOwnerCategories(context.Background())
	if err != nil {
		t.Fatalf("owner categories: %v", err)
	}
	catCounts := map[string]int{}
	for _, c := range ownerCats {
		catCounts[c.Name] = c.Count
	}
	if catCounts["公开分类"] != 1 || catCounts["私密分类"] != 1 || catCounts["草稿分类"] != 0 || catCounts["口令分类"] != 0 {
		t.Fatalf("owner category counts unexpected: %+v", catCounts)
	}
	pubCats, err := svc.ListPublicCategories(context.Background())
	if err != nil || len(pubCats) != 1 || pubCats[0].Name != "公开分类" || pubCats[0].Count != 1 {
		t.Fatalf("public categories leaked private/draft: err=%v %+v", err, pubCats)
	}

	ownerTags, err := svc.ListOwnerTags(context.Background())
	if err != nil {
		t.Fatalf("owner tags: %v", err)
	}
	tagCounts := map[string]int{}
	for _, tg := range ownerTags {
		tagCounts[tg.Name] = tg.Count
	}
	if tagCounts["go"] != 1 || tagCounts["secret"] != 1 || tagCounts["drafttag"] != 0 || tagCounts["pwtag"] != 0 {
		t.Fatalf("owner tag counts unexpected: %+v", tagCounts)
	}
	pubTags, err := svc.ListPublicTags(context.Background())
	if err != nil || len(pubTags) != 1 || pubTags[0].Name != "go" || pubTags[0].Count != 1 {
		t.Fatalf("public tags leaked private/draft: err=%v %+v", err, pubTags)
	}
}
