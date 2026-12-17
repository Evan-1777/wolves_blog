package search

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
	"github.com/evan-1777/wolves_blog/internal/store"
)

func TestSearchTrigramShortWordsMultiTermAndVisibilitySync(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	now := time.Date(2026, 12, 16, 17, 0, 0, 0, time.UTC)
	authSvc := auth.New(st, auth.Options{SiteURL: "http://127.0.0.1:8080", Now: func() time.Time { return now }})
	if err := authSvc.EnsureInitialOwner(context.Background(), "evan", "pass"); err != nil {
		t.Fatalf("owner: %v", err)
	}
	var userID int64
	_ = st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&userID)

	searchSvc := New(st)
	postsSvc := posts.New(st, authSvc, 2*time.Hour)
	portalSvc := portal.New(st, authSvc.Now)

	// Insert public post BEFORE hooking sync to verify upgrade backfill via EnsureBackfilled!
	p1, err := postsSvc.Create(context.Background(), userID, posts.SaveInput{
		Slug:         "blog-migration",
		Title:        "关于 Go 语言与博客数据迁移的经验",
		BodyMD:       `记录一次 "C++" 与 Go 服务从旧系统迁徙到新架构的完整过程，包含一字锚点「禅」和双字「备份」。`,
		CategoryName: "工程",
		Tags:         []string{"Go", "迁移"},
		Visibility:   "public",
	})
	if err != nil {
		t.Fatalf("create pre-existing post: %v", err)
	}

	if err := searchSvc.EnsureBackfilled(context.Background()); err != nil {
		t.Fatalf("backfill failed: %v", err)
	}

	// Hook live sync for subsequent mutations.
	postsSvc.SetSearchSyncHook(searchSvc.SyncDocTx)
	portalSvc.SetSearchSyncHook(searchSvc.SyncDocTx)

	// Empty query does not scan or return items.
	if hits, total, err := searchSvc.Query(context.Background(), "   ", 10, 0, true); err != nil || total != 0 || len(hits) != 0 {
		t.Fatalf("expected empty result for blank query")
	}

	// 1-char, 2-char, 3+ char, multi-word, case-insensitive English, quotes/special chars.
	queries := []string{
		"禅",
		"备份",
		"迁移的",
		"博客 迁移",
		"go",
		`"C++"`,
	}
	for _, q := range queries {
		hits, total, err := searchSvc.Query(context.Background(), q, 10, 0, true)
		if err != nil || total != 1 || len(hits) != 1 || hits[0].Title != p1.Title {
			t.Fatalf("query %q failed: total=%d hits=%+v err=%v", q, total, hits, err)
		}
	}

	// Rolled-back transaction must not mutate search index.
	_ = st.WriteTx(context.Background(), func(tx *sql.Tx) error {
		_, _ = tx.Exec(`DELETE FROM search_docs WHERE doc_key = 'post:1'`)
		return errors.New("rollback test")
	})
	if _, total, _ := searchSvc.Query(context.Background(), "博客 迁移", 10, 0, true); total != 1 {
		t.Fatalf("rolled-back tx altered index")
	}

	// Memo and Page indexing + withdrawal removes hits immediately.
	m, err := portalSvc.CreateMemo(context.Background(), userID, portal.MemoInput{BodyMD: "随手记下 Go 工具箱", IsPublic: true})
	if err != nil {
		t.Fatalf("create memo: %v", err)
	}
	if _, total, _ := searchSvc.Query(context.Background(), "工具箱", 10, 0, true); total != 1 {
		t.Fatalf("public memo not indexed")
	}
	if _, total, _ := searchSvc.Query(context.Background(), "工具箱", 10, 0, false); total != 0 {
		t.Fatalf("memo returned when site memos hidden")
	}
	_, _ = portalSvc.UpdateMemo(context.Background(), m.ID, portal.MemoInput{BodyMD: "随手记下 Go 工具箱", IsPublic: false})
	if _, total, _ := searchSvc.Query(context.Background(), "工具箱", 10, 0, true); total != 0 {
		t.Fatalf("hidden memo still searchable")
	}

	// Switch post to password -> vanishes from search immediately.
	_, err = postsSvc.Update(context.Background(), p1.ID, posts.SaveInput{
		Slug:       p1.Slug,
		Title:      p1.Title,
		BodyMD:     p1.BodyMD,
		Visibility: "password",
		Password:   "film",
		Revision:   p1.Revision,
	})
	if err != nil {
		t.Fatalf("update post to password: %v", err)
	}
	if _, total, _ := searchSvc.Query(context.Background(), "博客 迁移", 10, 0, true); total != 0 {
		t.Fatalf("password post still searchable")
	}
}

func TestSearchMultiTermTotalHitsConsistencyAndPagination(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	tick := 0
	base := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	authSvc := auth.New(st, auth.Options{
		SiteURL: "http://127.0.0.1:8080",
		Now: func() time.Time {
			tick++
			return base.Add(time.Duration(tick) * time.Minute)
		},
	})
	if err := authSvc.EnsureInitialOwner(context.Background(), "evan", "pass"); err != nil {
		t.Fatalf("owner: %v", err)
	}
	var userID int64
	_ = st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&userID)

	searchSvc := New(st)
	postsSvc := posts.New(st, authSvc, 2*time.Hour)
	postsSvc.SetSearchSyncHook(searchSvc.SyncDocTx)

	seed := []posts.SaveInput{
		{Slug: "alpha-only", Title: "Alpha Only Post", BodyMD: "only alpha appears here", Visibility: "public"},
		{Slug: "beta-only", Title: "Beta Only Post", BodyMD: "only beta appears here", Visibility: "public"},
		{Slug: "both-title", Title: "Alpha Combined Title", BodyMD: "this body mentions beta", Visibility: "public"},
		{Slug: "both-body-1", Title: "Combined Body One", BodyMD: "alpha and beta together one", Visibility: "public"},
		{Slug: "both-body-2", Title: "Combined Body Two", BodyMD: "alpha and beta together two", Visibility: "public"},
		{Slug: "short-only", Title: "单字禅意", BodyMD: "仅含单字禅", Visibility: "public"},
		{Slug: "pair-only", Title: "仅含备份", BodyMD: "仅含双字备份", Visibility: "public"},
		{Slug: "zh-both-body", Title: "日常整理", BodyMD: "包含禅与备份记录", Visibility: "public"},
		{Slug: "zh-both-title", Title: "禅修与系统", BodyMD: "定期执行完整备份", Visibility: "public"},
	}
	for _, in := range seed {
		if _, err := postsSvc.Create(context.Background(), userID, in); err != nil {
			t.Fatalf("create %s: %v", in.Slug, err)
		}
	}

	page1, total1, err := searchSvc.Query(context.Background(), "alpha beta", 2, 0, true)
	if err != nil || total1 != 3 || len(page1) != 2 {
		t.Fatalf("page1 mismatch: total=%d len=%d err=%v", total1, len(page1), err)
	}
	if page1[0].Title != "Alpha Combined Title" {
		t.Fatalf("expected title match first, got %q", page1[0].Title)
	}
	page2, total2, err := searchSvc.Query(context.Background(), "alpha beta", 2, 2, true)
	if err != nil || total2 != 3 || len(page2) != 1 {
		t.Fatalf("page2 mismatch: total=%d len=%d err=%v", total2, len(page2), err)
	}
	seen := map[string]bool{}
	for _, h := range append(page1, page2...) {
		seen[h.Title] = true
		if h.Title == "Alpha Only Post" || h.Title == "Beta Only Post" {
			t.Fatalf("single-term distractor returned: %q", h.Title)
		}
	}
	if len(seen) != 3 {
		t.Fatalf("expected 3 unique paginated hits, got %+v", seen)
	}

	zh1, zhTotal1, err := searchSvc.Query(context.Background(), "禅 备份", 1, 0, true)
	if err != nil || zhTotal1 != 2 || len(zh1) != 1 || zh1[0].Title != "禅修与系统" {
		t.Fatalf("zh page1 mismatch: total=%d hits=%+v err=%v", zhTotal1, zh1, err)
	}
	zh2, zhTotal2, err := searchSvc.Query(context.Background(), "禅 备份", 1, 1, true)
	if err != nil || zhTotal2 != 2 || len(zh2) != 1 || zh2[0].Title != "日常整理" {
		t.Fatalf("zh page2 mismatch: total=%d hits=%+v err=%v", zhTotal2, zh2, err)
	}
}
