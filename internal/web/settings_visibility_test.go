package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
)

func putSettingsPayload(t *testing.T, h *Handler, cfgLoginPath string, ck *http.Cookie, csrf string, payload string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, cfgLoginPath+"/api/settings", bytes.NewReader([]byte(payload)))
	req.AddCookie(ck)
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSettingsOptionalFieldsValidationAndSSRPresentation(t *testing.T) {
	now := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	h, st, cfg := setupTestHandlerWithClock(t, func() time.Time { return now })
	ck, csrf := loginOwnerForTest(t, h, cfg)

	// GET defaults include the new reading settings.
	getReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/api/settings", nil)
	getReq.AddCookie(ck)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	var got SiteSettings
	if err := json.Unmarshal(getRec.Body.Bytes(), &got); err != nil || getRec.Code != http.StatusOK {
		t.Fatalf("get settings failed: %d %v", getRec.Code, err)
	}
	if !got.CodeWrap || got.PageScale != 100 || !got.ShowMemos {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	// Old payload omitting new fields keeps defaults while updating existing fields.
	rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true,"siteTitle":"Wolves","siteSubtitle":"旧载荷","maintenanceTitle":"维护中","maintenanceNote":"稍后恢复","maintenanceContact":"https://example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("old payload failed: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !got.CodeWrap || got.PageScale != 100 || !got.ShowMemos || got.SiteSubtitle != "旧载荷" {
		t.Fatalf("old payload did not preserve new fields: %+v", got)
	}

	// Explicit false/105 persists, and partial update preserves them.
	rec = putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"codeWrap":false,"pageScale":105,"showMemos":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("explicit update failed: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.CodeWrap || got.PageScale != 105 || got.ShowMemos {
		t.Fatalf("explicit update mismatch: err=%v %+v", err, got)
	}
	if got.SiteSubtitle != "旧载荷" || got.SiteTitle != "Wolves" {
		t.Fatalf("partial update lost existing fields: %+v", got)
	}
	for _, scale := range []int{80, 120, 105} {
		rec = putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"pageScale":`+strconv.Itoa(scale)+`}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("valid scale %d failed: %d %s", scale, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.PageScale != scale || got.CodeWrap || got.ShowMemos {
			t.Fatalf("valid scale %d response mismatch: err=%v %+v", scale, err, got)
		}
	}
	rec = putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"siteTitle":"Wolves Again"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("second partial update failed: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.CodeWrap || got.PageScale != 105 || got.ShowMemos || got.SiteTitle != "Wolves Again" {
		t.Fatalf("partial update overwrote reading fields: err=%v %+v", err, got)
	}

	// Invalid scale and invalid JSON field types reject without mutation.
	for _, payload := range []string{
		`{"pageScale":0}`,
		`{"pageScale":75}`,
		`{"pageScale":103}`,
		`{"pageScale":125}`,
		`{"pageScale":"105"}`,
		`{"codeWrap":"false"}`,
		`{"showMemos":"false"}`,
	} {
		bad := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, payload)
		if bad.Code != http.StatusBadRequest {
			t.Fatalf("payload %s expected 400, got %d %s", payload, bad.Code, bad.Body.String())
		}
	}
	dbSettings, err := GetSettings(context.Background(), st)
	if err != nil || dbSettings.CodeWrap || dbSettings.PageScale != 105 || dbSettings.ShowMemos || dbSettings.SiteTitle != "Wolves Again" {
		t.Fatalf("invalid updates mutated settings: err=%v %+v", err, dbSettings)
	}

	// Public SSR carries scale and wrap on first paint; login stays unscaled.
	publicRec := httptest.NewRecorder()
	h.ServeHTTP(publicRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if publicRec.Code != http.StatusOK {
		t.Fatalf("open home failed: %d", publicRec.Code)
	}
	body := publicRec.Body.String()
	if !strings.Contains(body, `data-wrap="false"`) || !strings.Contains(body, `style="zoom: 1.05"`) {
		t.Fatalf("public shell missing reading presentation settings: %s", body[:min(len(body), 500)])
	}
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, httptest.NewRequest(http.MethodGet, cfg.LoginPath, nil))
	if strings.Contains(loginRec.Body.String(), `style="zoom: 1.05"`) {
		t.Fatalf("login page should remain unscaled")
	}

	// Restore defaults through API.
	rec = putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"codeWrap":true,"pageScale":100}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore defaults failed: %d %s", rec.Code, rec.Body.String())
	}
	publicRec = httptest.NewRecorder()
	h.ServeHTTP(publicRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(publicRec.Body.String(), `data-wrap="true"`) || !strings.Contains(publicRec.Body.String(), `style="zoom: 1.00"`) {
		t.Fatalf("public shell did not reflect restored defaults")
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.ShowMemos {
		t.Fatalf("restoring display defaults re-enabled memos: err=%v %+v", err, got)
	}
	rec = putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"showMemos":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-enable memos failed: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !got.ShowMemos || got.PageScale != 100 || !got.CodeWrap {
		t.Fatalf("re-enable memos mismatch: err=%v %+v", err, got)
	}
}

func TestOwnerPrivateBlogListsCategoriesTagsAndDetail(t *testing.T) {
	now := time.Date(2026, 12, 16, 21, 0, 0, 0, time.UTC)
	h, _, cfg := setupTestHandlerWithClock(t, func() time.Time { return now })
	ck, csrf := loginOwnerForTest(t, h, cfg)

	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true,"siteTitle":"Wolves","siteSubtitle":"","maintenanceTitle":"维护中","maintenanceNote":"","maintenanceContact":"","codeWrap":true,"pageScale":100}`); rec.Code != http.StatusOK {
		t.Fatalf("open settings: %d %s", rec.Code, rec.Body.String())
	}
	var uid int64
	if err := h.store.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&uid); err != nil {
		t.Fatalf("user id: %v", err)
	}
	if _, err := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "private-note", Title: "OWNER_PRIVATE_TITLE", BodyMD: "OWNER_PRIVATE_BODY",
		CategoryName: "PrivateCat", Tags: []string{"secret-tag"}, Visibility: "private",
	}); err != nil {
		t.Fatalf("create private: %v", err)
	}
	if _, err := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "public-note", Title: "PUBLIC_TITLE", BodyMD: "PUBLIC_BODY",
		CategoryName: "公开分类", Tags: []string{"go-tag"}, Visibility: "public",
	}); err != nil {
		t.Fatalf("create public: %v", err)
	}
	if _, err := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "draft-note", Title: "DRAFT_SECRET", BodyMD: "DRAFT_BODY", Visibility: "draft",
	}); err != nil {
		t.Fatalf("create draft: %v", err)
	}

	// Owner sees public + private on list, category, tag, and detail with Chinese badge.
	for _, path := range []string{"/blog", "/categories/privatecat", "/tags/secret-tag"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(ck)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("owner %s expected 200, got %d", path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "OWNER_PRIVATE_TITLE") || strings.Contains(body, "DRAFT_SECRET") {
			t.Fatalf("owner %s content mismatch", path)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("owner %s missing no-store header: %q", path, rec.Header().Get("Cache-Control"))
		}
	}
	detailReq := httptest.NewRequest(http.MethodGet, "/posts/private-note", nil)
	detailReq.AddCookie(ck)
	detailRec := httptest.NewRecorder()
	h.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK || !strings.Contains(detailRec.Body.String(), ">私密<") || !strings.Contains(detailRec.Body.String(), "OWNER_PRIVATE_BODY") {
		t.Fatalf("owner private detail failed: %d", detailRec.Code)
	}

	// Guest and forged/expired sessions cannot list or open private content.
	for _, path := range []string{"/blog", "/blog?page=2", "/categories/privatecat", "/tags/secret-tag"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if strings.Contains(rec.Body.String(), "OWNER_PRIVATE_TITLE") {
			t.Fatalf("guest %s leaked private post", path)
		}
		if strings.Contains(path, "privatecat") && rec.Code != http.StatusNotFound {
			t.Fatalf("guest private category %s expected 404, got %d", path, rec.Code)
		}
	}
	guestDetail := httptest.NewRecorder()
	h.ServeHTTP(guestDetail, httptest.NewRequest(http.MethodGet, "/posts/private-note", nil))
	if guestDetail.Code != http.StatusNotFound {
		t.Fatalf("guest private detail expected 404, got %d", guestDetail.Code)
	}
	forged := httptest.NewRequest(http.MethodGet, "/blog", nil)
	forged.AddCookie(&http.Cookie{Name: "wolves_session", Value: "forged"})
	forgedRec := httptest.NewRecorder()
	h.ServeHTTP(forgedRec, forged)
	if strings.Contains(forgedRec.Body.String(), "OWNER_PRIVATE_TITLE") {
		t.Fatalf("forged session leaked private post")
	}
	// Other public channels stay guest-scoped.
	for _, path := range []string{"/", "/rss.xml"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if strings.Contains(rec.Body.String(), "OWNER_PRIVATE_TITLE") || strings.Contains(rec.Body.String(), "OWNER_PRIVATE_BODY") {
			t.Fatalf("%s leaked private post", path)
		}
	}
	for _, path := range []string{"/search?q=OWNER_PRIVATE_TITLE", "/api/search?q=OWNER_PRIVATE_TITLE"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body := rec.Body.String()
		if strings.Contains(body, "OWNER_PRIVATE_BODY") || strings.Contains(body, "/posts/private-note") {
			t.Fatalf("%s leaked private post", path)
		}
		if strings.HasPrefix(path, "/api/search") {
			var sResp struct {
				Total int   `json:"total"`
				Items []any `json:"items"`
			}
			if err := json.Unmarshal([]byte(body), &sResp); err != nil || sResp.Total != 0 || len(sResp.Items) != 0 {
				t.Fatalf("%s returned private hits: %s", path, body)
			}
		}
	}
}

func TestStatsCardHiddenWhenOnlyMemosConfiguredAndMemosDisabled(t *testing.T) {
	now := time.Date(2026, 12, 17, 11, 0, 0, 0, time.UTC)
	h, _, cfg := setupTestHandlerWithClock(t, func() time.Time { return now })
	ck, csrf := loginOwnerForTest(t, h, cfg)

	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"isOpen":true,"showMemos":false}`); rec.Code != http.StatusOK {
		t.Fatalf("open site with showMemos=false failed: %d %s", rec.Code, rec.Body.String())
	}
	var uid int64
	if err := h.store.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&uid); err != nil {
		t.Fatalf("user id: %v", err)
	}
	if _, err := h.portal.CreateCard(context.Background(), uid, portal.CardInput{
		Kind:    "stats",
		Title:   "MEMO_ONLY_STATS",
		Visible: true,
		Config: map[string]any{
			"showPosts": false,
			"showMemos": true,
			"showTags":  false,
			"showViews": false,
		},
	}); err != nil {
		t.Fatalf("create memo-only stats card: %v", err)
	}

	guestRec := httptest.NewRecorder()
	h.ServeHTTP(guestRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if guestRec.Code != http.StatusOK {
		t.Fatalf("guest home failed: %d", guestRec.Code)
	}
	guestBody := guestRec.Body.String()
	if strings.Contains(guestBody, "MEMO_ONLY_STATS") || strings.Contains(guestBody, "<dl></dl>") {
		t.Fatalf("expected empty memo-only stats card to be skipped for guest")
	}

	ownerReq := httptest.NewRequest(http.MethodGet, "/", nil)
	ownerReq.AddCookie(ck)
	ownerRec := httptest.NewRecorder()
	h.ServeHTTP(ownerRec, ownerReq)
	if ownerRec.Code != http.StatusOK {
		t.Fatalf("owner home failed: %d", ownerRec.Code)
	}
	if !strings.Contains(ownerRec.Body.String(), "MEMO_ONLY_STATS") {
		t.Fatalf("expected owner preview to keep memo-only stats card")
	}

	if rec := putSettingsPayload(t, h, cfg.LoginPath, ck, csrf, `{"showMemos":true}`); rec.Code != http.StatusOK {
		t.Fatalf("re-enable showMemos failed: %d", rec.Code)
	}
	guestRecOpen := httptest.NewRecorder()
	h.ServeHTTP(guestRecOpen, httptest.NewRequest(http.MethodGet, "/", nil))
	if guestRecOpen.Code != http.StatusOK || !strings.Contains(guestRecOpen.Body.String(), "MEMO_ONLY_STATS") {
		t.Fatalf("expected guest home to render stats card after enabling memos: %d", guestRecOpen.Code)
	}
}
