package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
)

var memoVisibilityPNG = []byte{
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

type searchVisibilityResponse struct {
	Total      int `json:"total"`
	Page       int `json:"page"`
	TotalPages int `json:"totalPages"`
	Items      []struct {
		URL        string `json:"url"`
		SourceType string `json:"sourceType"`
		Title      string `json:"title"`
		Snippet    string `json:"snippet"`
	} `json:"items"`
}

func TestMemoVisibilityAcrossPublicSurfacesAndMedia(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	h, st, cfg := setupTestHandlerWithClock(t, func() time.Time { return now })
	ck, csrf := loginOwnerForTest(t, h, cfg)

	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true}`); rec.Code != http.StatusOK {
		t.Fatalf("open site: %d %s", rec.Code, rec.Body.String())
	}
	var uid int64
	if err := st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&uid); err != nil {
		t.Fatalf("user id: %v", err)
	}

	memoImg, err := h.media.Upload(context.Background(), uid, "memo-only.png", bytes.NewReader(memoVisibilityPNG))
	if err != nil {
		t.Fatalf("upload memo image: %v", err)
	}
	sharedImg, err := h.media.Upload(context.Background(), uid, "shared.png", bytes.NewReader(memoVisibilityPNG))
	if err != nil {
		t.Fatalf("upload shared image: %v", err)
	}
	privateImg, err := h.media.Upload(context.Background(), uid, "private-only.png", bytes.NewReader(memoVisibilityPNG))
	if err != nil {
		t.Fatalf("upload private image: %v", err)
	}

	if _, err := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "memo-matrix-post", Title: "SHAREDTERM 公开文章",
		BodyMD: "正文 SHAREDTERM ![shared](" + sharedImg.URL + ")", Visibility: "public",
	}); err != nil {
		t.Fatalf("create public post: %v", err)
	}
	if _, err := h.portal.CreateMemo(context.Background(), uid, portal.MemoInput{
		BodyMD: "SHAREDTERM MEMOPRIVATESECRET 私密短记 ![private](" + privateImg.URL + ")", IsPublic: false,
	}); err != nil {
		t.Fatalf("create private memo: %v", err)
	}
	for i := 0; i < 10; i++ {
		if _, err := h.portal.CreateMemo(context.Background(), uid, portal.MemoInput{
			BodyMD: fmt.Sprintf("SHAREDTERM 短记分页条目 %02d", i), IsPublic: true,
		}); err != nil {
			t.Fatalf("create extra memo %d: %v", i, err)
		}
	}
	if _, err := h.portal.CreateMemo(context.Background(), uid, portal.MemoInput{
		BodyMD: "MEMOONLYUNIQUE 公开短记正文 密语 SHAREDTERM ![memo](" + memoImg.URL + ")", IsPublic: true,
	}); err != nil {
		t.Fatalf("create public memo: %v", err)
	}

	request := func(method, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	searchAPI := func(path string, cookie *http.Cookie) searchVisibilityResponse {
		rec := request(http.MethodGet, path, cookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("search API %s status %d: %s", path, rec.Code, rec.Body.String())
		}
		var out searchVisibilityResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode search API %s: %v", path, err)
		}
		return out
	}
	assertStatus := func(method, path string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		rec := request(method, path, cookie)
		if rec.Code != want {
			t.Fatalf("%s %s expected %d, got %d: %.300s", method, path, want, rec.Code, rec.Body.String())
		}
		return rec
	}

	// Open site, memos visible by default for guests.
	homeOpen := assertStatus(http.MethodGet, "/", nil, http.StatusOK).Body.String()
	if !strings.Contains(homeOpen, "MEMOONLYUNIQUE") || !strings.Contains(homeOpen, "近期随手记") || !strings.Contains(homeOpen, `href="/memos"`) {
		t.Fatalf("open home missing guest memos: %.500s", homeOpen)
	}
	if !strings.Contains(homeOpen, "<dt>随手短记</dt><dd>11</dd>") {
		t.Fatalf("open home stats missing memo count: %.800s", homeOpen)
	}
	memosOpen := assertStatus(http.MethodGet, "/memos", nil, http.StatusOK).Body.String()
	if !strings.Contains(memosOpen, "MEMOONLYUNIQUE") || strings.Contains(memosOpen, "MEMOPRIVATESECRET") {
		t.Fatalf("open /memos visibility mismatch")
	}
	if rec := request(http.MethodHead, "/memos", nil); rec.Code != http.StatusOK {
		t.Fatalf("open HEAD /memos expected 200, got %d", rec.Code)
	}
	if out := searchAPI("/api/search?q=MEMOONLYUNIQUE", nil); out.Total != 1 || len(out.Items) != 1 || out.Items[0].URL != "/memos" {
		t.Fatalf("open unique FTS search mismatch: %+v", out)
	}
	if out := searchAPI("/api/search?q="+url.QueryEscape("密语"), nil); out.Total != 1 {
		t.Fatalf("open short search mismatch: %+v", out)
	}
	if out := searchAPI("/api/search?q=SHAREDTERM", nil); out.Total != 12 || len(out.Items) != 10 || out.TotalPages != 2 {
		t.Fatalf("open mixed search page 1 mismatch: %+v", out)
	}
	if out := searchAPI("/api/search?q=SHAREDTERM&page=2", nil); out.Total != 12 || len(out.Items) != 2 {
		t.Fatalf("open mixed search page 2 mismatch: %+v", out)
	}
	searchOpenHTML := assertStatus(http.MethodGet, "/search?q=MEMOONLYUNIQUE", nil, http.StatusOK).Body.String()
	if !strings.Contains(searchOpenHTML, "公开短记正文") || !strings.Contains(searchOpenHTML, `href="/memos"`) {
		t.Fatalf("open search page missing memo hit")
	}
	for _, tc := range []struct {
		path string
		want int
	}{
		{memoImg.URL, http.StatusOK},
		{sharedImg.URL, http.StatusOK},
		{privateImg.URL, http.StatusNotFound},
	} {
		assertStatus(http.MethodGet, tc.path, nil, tc.want)
		assertStatus(http.MethodHead, tc.path, nil, tc.want)
	}

	// Hide memos for guests; owner preview and admin management remain intact.
	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"showMemos":false}`); rec.Code != http.StatusOK {
		t.Fatalf("disable memos: %d %s", rec.Code, rec.Body.String())
	}
	homeClosed := assertStatus(http.MethodGet, "/", nil, http.StatusOK).Body.String()
	for _, forbidden := range []string{"MEMOONLYUNIQUE", "近期随手记", `href="/memos"`, "<dt>随手短记</dt>", "短记分页条目", "MEMOPRIVATESECRET"} {
		if strings.Contains(homeClosed, forbidden) {
			t.Fatalf("closed home leaked %q", forbidden)
		}
	}
	if !strings.Contains(homeClosed, "最新文章") || !strings.Contains(homeClosed, "站点概览") {
		t.Fatalf("closed home dropped remaining cards")
	}
	for _, path := range []string{"/memos", "/memos?page=2"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := assertStatus(method, path, nil, http.StatusNotFound)
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("closed %s %s missing no-store: %q", method, path, rec.Header().Get("Cache-Control"))
			}
			if strings.Contains(rec.Body.String(), "MEMOONLYUNIQUE") {
				t.Fatalf("closed %s %s leaked memo", method, path)
			}
		}
	}
	ownerMemos := assertStatus(http.MethodGet, "/memos", ck, http.StatusOK).Body.String()
	if !strings.Contains(ownerMemos, "MEMOONLYUNIQUE") || strings.Contains(ownerMemos, "MEMOPRIVATESECRET") {
		t.Fatalf("owner front-end /memos visibility mismatch")
	}
	ownerHome := assertStatus(http.MethodGet, "/", ck, http.StatusOK).Body.String()
	if !strings.Contains(ownerHome, "近期随手记") || !strings.Contains(ownerHome, `href="/memos"`) || !strings.Contains(ownerHome, "MEMOONLYUNIQUE") {
		t.Fatalf("owner front-end home should still show memos")
	}
	adminMemos := assertStatus(http.MethodGet, cfg.LoginPath+"/api/memos", ck, http.StatusOK).Body.String()
	if !strings.Contains(adminMemos, "MEMOPRIVATESECRET") || !strings.Contains(adminMemos, "MEMOONLYUNIQUE") {
		t.Fatalf("admin memos management changed when hidden")
	}
	if out := searchAPI("/api/search?q=MEMOONLYUNIQUE", ck); out.Total != 1 {
		t.Fatalf("owner front-end search lost public memos: %+v", out)
	}

	for _, tc := range []struct {
		path   string
		cookie *http.Cookie
		want   int
	}{
		{memoImg.URL, nil, http.StatusNotFound},
		{memoImg.URL, ck, http.StatusOK},
		{sharedImg.URL, nil, http.StatusOK},
		{privateImg.URL, nil, http.StatusNotFound},
		{privateImg.URL, ck, http.StatusOK},
	} {
		assertStatus(http.MethodGet, tc.path, tc.cookie, tc.want)
		assertStatus(http.MethodHead, tc.path, tc.cookie, tc.want)
	}

	if out := searchAPI("/api/search?q=MEMOONLYUNIQUE", nil); out.Total != 0 || len(out.Items) != 0 {
		t.Fatalf("closed unique FTS search leaked memo: %+v", out)
	}
	if out := searchAPI("/api/search?q="+url.QueryEscape("密语"), nil); out.Total != 0 {
		t.Fatalf("closed short search leaked memo: %+v", out)
	}
	if out := searchAPI("/api/search?q=SHAREDTERM", nil); out.Total != 1 || len(out.Items) != 1 || out.Items[0].URL != "/posts/memo-matrix-post" {
		t.Fatalf("closed mixed search mismatch: %+v", out)
	}
	if out := searchAPI("/api/search?q=SHAREDTERM&page=2", nil); out.Total != 1 || len(out.Items) != 0 || out.TotalPages != 1 {
		t.Fatalf("closed mixed pagination mismatch: %+v", out)
	}
	closedSearchHTML := assertStatus(http.MethodGet, "/search?q=SHAREDTERM", nil, http.StatusOK).Body.String()
	if !strings.Contains(closedSearchHTML, "SHAREDTERM 公开文章") || strings.Contains(closedSearchHTML, "公开短记正文") || strings.Contains(closedSearchHTML, `href="/memos"`) || strings.Contains(closedSearchHTML, "短记") {
		t.Fatalf("closed search page mismatch")
	}
	closedUniqueHTML := assertStatus(http.MethodGet, "/search?q=MEMOONLYUNIQUE", nil, http.StatusOK).Body.String()
	if strings.Contains(closedUniqueHTML, "公开短记正文") || strings.Contains(closedUniqueHTML, `href="/memos"`) || !strings.Contains(closedUniqueHTML, "未找到") {
		t.Fatalf("closed unique search page mismatch")
	}

	// Maintenance guard still wins over the closed-memo 404 for guests.
	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":false}`); rec.Code != http.StatusOK {
		t.Fatalf("close site: %d %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{"/memos", "/memos?page=2"} {
		assertStatus(http.MethodGet, path, nil, http.StatusServiceUnavailable)
	}
	assertStatus(http.MethodGet, "/memos", ck, http.StatusOK)
	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true,"showMemos":true}`); rec.Code != http.StatusOK {
		t.Fatalf("reopen site and memos: %d %s", rec.Code, rec.Body.String())
	}

	// Re-enabling restores public memos while keeping private memos hidden.
	homeReopened := assertStatus(http.MethodGet, "/", nil, http.StatusOK).Body.String()
	if !strings.Contains(homeReopened, "MEMOONLYUNIQUE") || !strings.Contains(homeReopened, "近期随手记") || !strings.Contains(homeReopened, `href="/memos"`) {
		t.Fatalf("reopened home missing memos")
	}
	if strings.Contains(homeReopened, "MEMOPRIVATESECRET") {
		t.Fatalf("reopened home leaked private memo")
	}
	assertStatus(http.MethodGet, "/memos", nil, http.StatusOK)
	if out := searchAPI("/api/search?q=MEMOONLYUNIQUE", nil); out.Total != 1 {
		t.Fatalf("reopened search missing memo: %+v", out)
	}
	if out := searchAPI("/api/search?q=SHAREDTERM", nil); out.Total != 12 {
		t.Fatalf("reopened mixed search mismatch: %+v", out)
	}
	assertStatus(http.MethodGet, memoImg.URL, nil, http.StatusOK)
	assertStatus(http.MethodGet, privateImg.URL, nil, http.StatusNotFound)
	for _, body := range []string{
		assertStatus(http.MethodGet, "/memos", nil, http.StatusOK).Body.String(),
		assertStatus(http.MethodGet, "/search?q="+url.QueryEscape("私密短记"), nil, http.StatusOK).Body.String(),
		assertStatus(http.MethodGet, "/api/search?q="+url.QueryEscape("私密短记"), nil, http.StatusOK).Body.String(),
	} {
		if strings.Contains(body, "MEMOPRIVATESECRET") {
			t.Fatalf("guest channel leaked private memo after reopen")
		}
	}
}

func TestHomeWithOnlyMemosCardShowsEmptyStateWhenHidden(t *testing.T) {
	h, _, cfg := setupTestHandler(t)
	ck, csrf := loginOwnerForTest(t, h, cfg)
	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true,"showMemos":false}`); rec.Code != http.StatusOK {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body.String())
	}
	cards, err := h.portal.ListCards(context.Background(), false)
	if err != nil {
		t.Fatalf("list cards: %v", err)
	}
	keptMemos := false
	for _, c := range cards {
		if c.Kind == "memos" && !keptMemos {
			keptMemos = true
			continue
		}
		if err := h.portal.DeleteCard(context.Background(), c.ID); err != nil {
			t.Fatalf("delete card %d: %v", c.ID, err)
		}
	}
	if !keptMemos {
		t.Fatalf("seeded memos card missing")
	}
	guest := httptest.NewRecorder()
	h.ServeHTTP(guest, httptest.NewRequest(http.MethodGet, "/", nil))
	if guest.Code != http.StatusOK || strings.Contains(guest.Body.String(), "近期随手记") {
		t.Fatalf("hidden memos card still rendered: %d", guest.Code)
	}
	if !strings.Contains(guest.Body.String(), "首页卡片暂未展示") || !strings.Contains(guest.Body.String(), `href="/blog"`) {
		t.Fatalf("empty home state missing when only memos card is hidden: %s", guest.Body.String())
	}
	if strings.Contains(guest.Body.String(), "归档") || strings.Contains(guest.Body.String(), `href="/archive"`) {
		t.Fatalf("empty home state retained archive entry")
	}
	ownerReq := httptest.NewRequest(http.MethodGet, "/", nil)
	ownerReq.AddCookie(ck)
	owner := httptest.NewRecorder()
	h.ServeHTTP(owner, ownerReq)
	if owner.Code != http.StatusOK || !strings.Contains(owner.Body.String(), "近期随手记") {
		t.Fatalf("owner home should still render memos card")
	}
}
