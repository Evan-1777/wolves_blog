package web

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/posts"
)

func TestBlogCatalogGroupsPaginationFiltersAndIdentity(t *testing.T) {
	now := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	h, st, cfg := setupTestHandlerWithClock(t, func() time.Time { return now })
	var uid int64
	if err := st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&uid); err != nil {
		t.Fatalf("user id: %v", err)
	}

	titles := []string{
		"CATALOG_P00", "CATALOG_P01", "CATALOG_P02", "CATALOG_P03",
		"CATALOG_P04", "CATALOG_P05", "CATALOG_P06", "CATALOG_P07",
		"CATALOG_P08", "CATALOG_P09", "CATALOG_P10", "CATALOG_P11",
	}
	times := []time.Time{
		time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 2, 8, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC),
		time.Date(2025, 12, 31, 16, 30, 0, 0, time.UTC),
		time.Date(2025, 12, 31, 15, 0, 0, 0, time.UTC),
		time.Date(2025, 12, 31, 14, 0, 0, 0, time.UTC),
		time.Date(2025, 12, 31, 13, 0, 0, 0, time.UTC),
		time.Date(2025, 12, 30, 12, 0, 0, 0, time.UTC),
		time.Date(2025, 12, 29, 12, 0, 0, 0, time.UTC),
		time.Date(2025, 12, 28, 12, 0, 0, 0, time.UTC),
		time.Date(2025, 12, 27, 12, 0, 0, 0, time.UTC),
	}
	for i, title := range titles {
		now = times[i]
		category := "Engineering"
		tags := []string{"Go"}
		if i >= 3 && i != 5 && i != 6 && i != 10 {
			category = "Notes"
			tags = []string{"notes"}
		}
		if i == 0 {
			tags = []string{"Go", "self-hosted-knowledge-base"}
		}
		if _, err := h.posts.Create(context.Background(), uid, posts.SaveInput{
			Slug:         "catalog-p" + string(rune('0'+i/10)) + string(rune('0'+i%10)),
			Title:        title,
			BodyMD:       "正文 " + title,
			CategoryName: category,
			Tags:         tags,
			Visibility:   "public",
		}); err != nil {
			t.Fatalf("create post %d: %v", i, err)
		}
	}
	now = time.Date(2026, 1, 3, 1, 0, 0, 0, time.UTC)
	if _, err := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "owner-private-catalog", Title: "OWNER_PRIVATE_CATALOG", BodyMD: "私密正文",
		CategoryName: "Engineering", Tags: []string{"OwnerOnly"}, Visibility: "private",
	}); err != nil {
		t.Fatalf("create private post: %v", err)
	}
	ck, csrf := loginOwnerForTest(t, h, cfg)
	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true}`); rec.Code != http.StatusOK {
		t.Fatalf("open site: %d %s", rec.Code, rec.Body.String())
	}

	get := func(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	guest := get("/blog", nil)
	if guest.Code != http.StatusOK {
		t.Fatalf("guest /blog status %d", guest.Code)
	}
	body := guest.Body.String()
	for _, want := range []string{
		"<h1>文章目录</h1>", `role="status">12 篇`, `class="bookplate"`,
		`href="/categories/engineering"`, `Engineering<span class="tax-count">6</span>`,
		`href="/categories/notes"`, `Notes<span class="tax-count">6</span>`,
		`href="/tags/go"`, `#Go<span class="tax-count">6</span>`,
		`href="/tags/self-hosted-knowledge-base"`, `#self-hosted-knowledge-base`,
		`href="/blog?page=2"`, "第 1 / 2 页",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("guest /blog missing %q", want)
		}
	}
	for _, forbidden := range []string{
		"OWNER_PRIVATE_CATALOG", "articleRow", "entry-summary", " 阅读", "<img", "/archive", "归档",
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("guest /blog leaked or retained legacy markup %q", forbidden)
		}
	}
	lastIndex := -1
	for _, title := range titles[:10] {
		idx := strings.Index(body, title)
		if idx < 0 || idx <= lastIndex {
			t.Fatalf("guest /blog order mismatch for %s (idx=%d prev=%d)", title, idx, lastIndex)
		}
		lastIndex = idx
	}
	for _, title := range titles[10:] {
		if strings.Contains(body, title) {
			t.Fatalf("guest /blog page 1 unexpectedly contains %s", title)
		}
	}
	if count := strings.Count(body, `<time datetime="2026-01-02">01.02</time>`); count != 3 {
		t.Fatalf("same-day timestamps count = %d, want 3", count)
	}
	idx2026 := strings.Index(body, "<h2>2026</h2>")
	idxP04 := strings.Index(body, titles[4])
	idx2025 := strings.Index(body, "<h2>2025</h2>")
	idxP05 := strings.Index(body, titles[5])
	if idx2026 < 0 || idx2025 < 0 || !(idx2026 < idxP04 && idxP04 < idx2025 && idx2025 < idxP05) {
		t.Fatalf("year grouping/timezone boundary wrong: 2026=%d p04=%d 2025=%d p05=%d", idx2026, idxP04, idx2025, idxP05)
	}
	if !strings.Contains(body, `<time datetime="2026-01-01">01.01</time>`) {
		t.Fatalf("timezone-shifted datetime missing")
	}

	page2 := get("/blog?page=2", nil)
	if page2.Code != http.StatusOK {
		t.Fatalf("guest /blog?page=2 status %d", page2.Code)
	}
	page2Body := page2.Body.String()
	for _, title := range titles[10:] {
		if !strings.Contains(page2Body, title) {
			t.Fatalf("page 2 missing %s", title)
		}
	}
	if strings.Contains(page2Body, titles[0]) || strings.Contains(page2Body, "<h2>2026</h2>") {
		t.Fatalf("page 2 duplicated previous page/year")
	}

	cat := get("/categories/engineering", nil)
	if cat.Code != http.StatusOK || !strings.Contains(cat.Body.String(), "6 篇") {
		t.Fatalf("category filter failed: %d", cat.Code)
	}
	catBody := cat.Body.String()
	for _, want := range []string{"CATALOG_P00", "CATALOG_P01", "CATALOG_P02", "CATALOG_P05", "CATALOG_P06", "CATALOG_P10"} {
		if !strings.Contains(catBody, want) {
			t.Fatalf("category filter missing %s", want)
		}
	}
	for _, forbidden := range []string{"CATALOG_P03", "CATALOG_P04", "OWNER_PRIVATE_CATALOG"} {
		if strings.Contains(catBody, forbidden) {
			t.Fatalf("category filter leaked %s", forbidden)
		}
	}
	if !strings.Contains(catBody, `href="/categories/engineering" class="active" aria-current="page"`) ||
		!strings.Contains(catBody, `<a class="catalog-reset" href="/blog">全部文章</a>`) {
		t.Fatalf("category active/reset links missing")
	}

	tagRec := get("/tags/go", nil)
	tagBody := tagRec.Body.String()
	if tagRec.Code != http.StatusOK || !strings.Contains(tagBody, "6 篇") {
		t.Fatalf("tag filter failed: %d", tagRec.Code)
	}
	for _, want := range []string{
		`<details class="tag-drawer" open>`, `data-selected="true"`, "Go",
		`href="/tags/go" class="active" aria-current="page"`, `<a class="catalog-reset" href="/blog">全部文章</a>`,
	} {
		if !strings.Contains(tagBody, want) {
			t.Fatalf("tag view missing %q", want)
		}
	}
	if strings.Contains(tagBody, "CATALOG_P03") || strings.Contains(tagBody, "OWNER_PRIVATE_CATALOG") {
		t.Fatalf("tag view leaked unrelated/private posts")
	}

	if rec := get("/categories/missing-cat", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("invalid category expected 404, got %d", rec.Code)
	}
	if rec := get("/tags/missing-tag", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("invalid tag expected 404, got %d", rec.Code)
	}

	owner := get("/blog", ck)
	ownerBody := owner.Body.String()
	if owner.Code != http.StatusOK || owner.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("owner /blog failed: status=%d cache=%q", owner.Code, owner.Header().Get("Cache-Control"))
	}
	if guest.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("guest /blog missing no-store: %q", guest.Header().Get("Cache-Control"))
	}
	if !strings.Contains(ownerBody, "OWNER_PRIVATE_CATALOG") || !strings.Contains(ownerBody, `aria-label="私密"`) || !strings.Contains(ownerBody, "13 篇") {
		t.Fatalf("owner catalog missing private badge/entry/count: private=%v badge=%v count=%v status=%d cache=%q", strings.Contains(ownerBody, "OWNER_PRIVATE_CATALOG"), strings.Contains(ownerBody, `aria-label="私密"`), strings.Contains(ownerBody, "13 篇"), owner.Code, owner.Header().Get("Cache-Control"))
	}
	ownerCat := get("/categories/engineering", ck)
	if ownerCat.Code != http.StatusOK || !strings.Contains(ownerCat.Body.String(), "OWNER_PRIVATE_CATALOG") || !strings.Contains(ownerCat.Body.String(), "7 篇") {
		t.Fatalf("owner category missing private entry")
	}
}

func TestBlogCatalogEmptyStateAndYearFallback(t *testing.T) {
	h, _, cfg := setupTestHandler(t)
	ck, csrf := loginOwnerForTest(t, h, cfg)
	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true}`); rec.Code != http.StatusOK {
		t.Fatalf("open site: %d", rec.Code)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/blog", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "文章目录") || !strings.Contains(body, "0 篇") || !strings.Contains(body, "暂无公开文章") {
		t.Fatalf("empty catalog mismatch: %d", rec.Code)
	}
	if strings.Contains(body, `class="volume"`) || strings.Contains(body, "/archive") || strings.Contains(body, "归档") {
		t.Fatalf("empty catalog retained legacy archive/volumes")
	}

	loc := time.FixedZone("CST", 8*3600)
	years := buildCatalogYears([]posts.Post{{Slug: "bad-time", Title: "BAD_TIME", CreatedAt: "not-a-time", Visibility: "public"}}, loc)
	if len(years) != 1 || years[0].Year != "not-a-time" || years[0].Entries[0].DateLabel != "not-a-time" || years[0].Entries[0].DateTime != "not-a-time" {
		t.Fatalf("catalog fallback mismatch: %+v", years)
	}
}

func TestArchiveRedirectRemovedNavigationAndExportCompatibility(t *testing.T) {
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	h, st, cfg := setupTestHandlerWithClock(t, func() time.Time { return now })
	ck, csrf := loginOwnerForTest(t, h, cfg)
	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true}`); rec.Code != http.StatusOK {
		t.Fatalf("open site: %d", rec.Code)
	}
	var uid int64
	if err := st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&uid); err != nil {
		t.Fatalf("user id: %v", err)
	}
	if _, err := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "archive-compat", Title: "ARCHIVE_COMPAT_POST", BodyMD: "正文", Visibility: "public",
	}); err != nil {
		t.Fatalf("create post: %v", err)
	}
	home := httptest.NewRecorder()
	h.ServeHTTP(home, httptest.NewRequest(http.MethodGet, "/", nil))
	if home.Code != http.StatusOK || strings.Contains(home.Body.String(), `href="/archive"`) || strings.Contains(home.Body.String(), "归档") {
		t.Fatalf("home navigation retained archive entry")
	}

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/archive", nil))
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/blog" {
			t.Fatalf("%s /archive expected 301 -> /blog, got %d %q", method, rec.Code, rec.Header().Get("Location"))
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/archive", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s /archive expected 405, got %d", method, rec.Code)
		}
	}
	ownerRedir := httptest.NewRequest(http.MethodGet, "/archive", nil)
	ownerRedir.AddCookie(ck)
	ownerRec := httptest.NewRecorder()
	h.ServeHTTP(ownerRec, ownerRedir)
	if ownerRec.Code != http.StatusMovedPermanently || ownerRec.Header().Get("Location") != "/blog" {
		t.Fatalf("owner /archive expected 301 -> /blog, got %d %q", ownerRec.Code, ownerRec.Header().Get("Location"))
	}

	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":false}`); rec.Code != http.StatusOK {
		t.Fatalf("close site: %d", rec.Code)
	}
	guestArchive := httptest.NewRecorder()
	h.ServeHTTP(guestArchive, httptest.NewRequest(http.MethodGet, "/archive", nil))
	if guestArchive.Code != http.StatusServiceUnavailable {
		t.Fatalf("maintenance guest /archive expected 503, got %d", guestArchive.Code)
	}
	guestBlog := httptest.NewRecorder()
	h.ServeHTTP(guestBlog, httptest.NewRequest(http.MethodGet, "/blog", nil))
	if guestBlog.Code != http.StatusServiceUnavailable {
		t.Fatalf("maintenance guest /blog expected 503, got %d", guestBlog.Code)
	}
	ownerRedir.AddCookie(ck)
	ownerRec = httptest.NewRecorder()
	h.ServeHTTP(ownerRec, ownerRedir)
	if ownerRec.Code != http.StatusMovedPermanently || ownerRec.Header().Get("Location") != "/blog" {
		t.Fatalf("maintenance owner /archive expected 301, got %d", ownerRec.Code)
	}

	expReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/api/export", nil)
	expReq.AddCookie(ck)
	expRec := httptest.NewRecorder()
	h.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("owner export failed: %d %s", expRec.Code, expRec.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(expRec.Body.Bytes()), int64(expRec.Body.Len()))
	if err != nil {
		t.Fatalf("invalid export zip: %v", err)
	}
	entries := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		entries[f.Name] = string(b)
	}
	if _, ok := entries["manifest.json"]; !ok {
		t.Fatalf("export missing manifest")
	}
	var exportedSettings SiteSettings
	if err := json.Unmarshal([]byte(entries["portal/settings.json"]), &exportedSettings); err != nil || !exportedSettings.ShowMemos {
		t.Fatalf("exported settings mismatch: err=%v settings=%+v", err, exportedSettings)
	}
	if _, ok := entries["posts/1-archive-compat.md"]; !ok {
		t.Fatalf("export missing post entry")
	}
}
