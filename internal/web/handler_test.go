package web

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/config"
	"github.com/evan-1777/wolves_blog/internal/media"
	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
	"github.com/evan-1777/wolves_blog/internal/search"
	"github.com/evan-1777/wolves_blog/internal/store"
	webassets "github.com/evan-1777/wolves_blog/web"
)

func setupTestHandler(t *testing.T) (*Handler, *store.Store, config.Config) {
	return setupTestHandlerWithClock(t, nil)
}

func setupTestHandlerWithClock(t *testing.T, nowFn func() time.Time) (*Handler, *store.Store, config.Config) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	cfg := config.Config{
		SiteURL:      "http://127.0.0.1:8080",
		CookieSecure: false,
		LoginPath:    "/secret-gate-99",
		DataDir:      dir,
		ListenAddr:   "127.0.0.1:0",
		AdminUser:    "evan",
		AdminPass:    "wolves-pass-123",
		SiteLoc:      time.FixedZone("CST", 8*3600),
	}
	authSvc := auth.New(st, auth.Options{
		SiteURL:      cfg.SiteURL,
		CookieSecure: cfg.CookieSecure,
		Now:          nowFn,
	})
	if err := authSvc.EnsureInitialOwner(context.Background(), cfg.AdminUser, cfg.AdminPass); err != nil {
		t.Fatalf("init owner: %v", err)
	}
	mediaSvc := media.New(st, authSvc.Now)
	postsSvc := posts.New(st, authSvc, posts.DefaultUnlockTTL)
	portalSvc := portal.New(st, authSvc.Now)
	searchSvc := search.New(st)
	postsSvc.SetSearchSyncHook(searchSvc.SyncDocTx)
	portalSvc.SetSearchSyncHook(searchSvc.SyncDocTx)
	mediaSvc.SetExtraPublicChecker(portalSvc.IsExtraPublic)
	h, err := NewHandler(cfg, st, authSvc, mediaSvc, postsSvc, portalSvc, searchSvc, webassets.Assets)
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}
	return h, st, cfg
}

func TestMaintenanceHiddenRoutesAndAdminIsolation(t *testing.T) {
	h, _, cfg := setupTestHandler(t)

	// Public static assets must be content-hashed, immutable, and free of admin bundle markers.
	if !strings.HasPrefix(h.publicManifest.EntryJS, "assets/") || len(h.publicManifest.EntryCSS) == 0 {
		t.Fatalf("expected hashed public manifest assets, got %+v", h.publicManifest)
	}
	pubJSReq := httptest.NewRequest(http.MethodGet, "/assets/public/"+h.publicManifest.EntryJS, nil)
	pubJSRec := httptest.NewRecorder()
	h.ServeHTTP(pubJSRec, pubJSReq)
	if pubJSRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for public JS, got %d", pubJSRec.Code)
	}
	if cc := pubJSRec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected Cache-Control for public JS: %q", cc)
	}
	if strings.Contains(pubJSRec.Body.String(), cfg.LoginPath) || strings.Contains(pubJSRec.Body.String(), "studio-shell") {
		t.Fatalf("public JS leaked admin/login internals")
	}
	for _, cssPath := range h.publicManifest.EntryCSS {
		pubCSSReq := httptest.NewRequest(http.MethodGet, "/assets/public/"+cssPath, nil)
		pubCSSRec := httptest.NewRecorder()
		h.ServeHTTP(pubCSSRec, pubCSSReq)
		if pubCSSRec.Code != http.StatusOK {
			t.Fatalf("expected 200 for public CSS %s, got %d", cssPath, pubCSSRec.Code)
		}
		if cc := pubCSSRec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
			t.Fatalf("unexpected Cache-Control for public CSS: %q", cc)
		}
		if !strings.Contains(pubCSSRec.Body.String(), ".catalog-head") || !strings.Contains(pubCSSRec.Body.String(), ".bookplate") {
			t.Fatalf("public CSS %s missing catalog styles", cssPath)
		}
	}

	// Vite manifest metadata must not be exposed publicly.
	viteRec := httptest.NewRecorder()
	h.ServeHTTP(viteRec, httptest.NewRequest(http.MethodGet, "/assets/public/.vite/manifest.json", nil))
	if viteRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for public .vite manifest, got %d", viteRec.Code)
	}

	// Health probe must succeed during maintenance mode.
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		hRec := httptest.NewRecorder()
		h.ServeHTTP(hRec, httptest.NewRequest(method, "/healthz", nil))
		if hRec.Code != http.StatusOK || hRec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s /healthz unexpected response: %d cc=%q", method, hRec.Code, hRec.Header().Get("Cache-Control"))
		}
		if method == http.MethodHead && hRec.Body.Len() != 0 {
			t.Fatalf("HEAD /healthz expected empty body, got %d bytes", hRec.Body.Len())
		}
	}

	// Default maintenance mode blocks public routes, RSS, media, decoys, and HEAD requests cleanly.
	maintPaths := []string{"/", "/posts/old-slug", "/unknown-route", "/rss.xml", "/media/1", "/search", "/api/search", "/admin", "/login", "/wp-admin"}
	for _, p := range maintPaths {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			req := httptest.NewRequest(method, p, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("%s %s expected 503 during maintenance, got %d", method, p, rec.Code)
			}
			if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("%s %s expected text/html, got %q", method, p, rec.Header().Get("Content-Type"))
			}
			if rec.Header().Get("ETag") != "" || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s %s bad cache headers: etag=%q cc=%q", method, p, rec.Header().Get("ETag"), rec.Header().Get("Cache-Control"))
			}
			if method == http.MethodHead && rec.Body.Len() != 0 {
				t.Fatalf("HEAD %s expected empty body, got %d bytes", p, rec.Body.Len())
			}
			if method == http.MethodGet && (!strings.Contains(rec.Body.String(), "/assets/public/"+h.publicManifest.EntryJS) || !strings.Contains(rec.Body.String(), "/assets/public/"+h.publicManifest.EntryCSS[0])) {
				t.Fatalf("%s %s missing hashed public asset references", method, p)
			}
		}
	}

	// Unauthenticated admin asset request is rejected.
	assetReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/"+h.manifest.EntryJS, nil)
	assetRec := httptest.NewRecorder()
	h.ServeHTTP(assetRec, assetReq)
	if assetRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated admin asset, got %d", assetRec.Code)
	}

	// Unauthenticated admin API returns 401 JSON even during maintenance.
	apiReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/api/settings", nil)
	apiRec := httptest.NewRecorder()
	h.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusUnauthorized || !strings.Contains(apiRec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("expected 401 JSON for unauth admin API, got %d %q", apiRec.Code, apiRec.Header().Get("Content-Type"))
	}

	// Forged cookie does not bypass.
	forgedReq := httptest.NewRequest(http.MethodGet, "/", nil)
	forgedReq.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "forged-token"})
	forgedRec := httptest.NewRecorder()
	h.ServeHTTP(forgedRec, forgedReq)
	if forgedRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("forged cookie bypassed maintenance: got %d", forgedRec.Code)
	}

	// Hidden SSR login page has no admin JS.
	loginGetReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath, nil)
	loginGetRec := httptest.NewRecorder()
	h.ServeHTTP(loginGetRec, loginGetReq)
	if loginGetRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on SSR login, got %d", loginGetRec.Code)
	}
	if strings.Contains(loginGetRec.Body.String(), h.manifest.EntryJS) {
		t.Fatalf("SSR login page loaded admin JS bundle before login")
	}
	if !strings.Contains(loginGetRec.Body.String(), "/assets/public/"+h.publicManifest.EntryJS) || !strings.Contains(loginGetRec.Body.String(), "/assets/public/"+h.publicManifest.EntryCSS[0]) {
		t.Fatalf("SSR login page missing hashed public asset references")
	}

	// Perform real SSR login.
	form := url.Values{"username": {"evan"}, "password": {"wolves-pass-123"}}
	loginPostReq := httptest.NewRequest(http.MethodPost, cfg.LoginPath, strings.NewReader(form.Encode()))
	loginPostReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loginPostReq.Header.Set("Origin", cfg.SiteURL)
	loginPostRec := httptest.NewRecorder()
	h.ServeHTTP(loginPostRec, loginPostReq)
	if loginPostRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after login, got %d (%s)", loginPostRec.Code, loginPostRec.Body.String())
	}
	resCookies := loginPostRec.Result().Cookies()
	if len(resCookies) == 0 {
		t.Fatalf("expected session cookie after login")
	}
	sessionCookie := resCookies[0]

	// Logged-in owner sees real admin shell and can fetch EntryJS chunk.
	shellReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/", nil)
	shellReq.AddCookie(sessionCookie)
	shellRec := httptest.NewRecorder()
	h.ServeHTTP(shellRec, shellReq)
	if shellRec.Code != http.StatusOK || !strings.Contains(shellRec.Body.String(), cfg.LoginPath+"/"+h.manifest.EntryJS) {
		t.Fatalf("admin shell did not reference dynamic LOGIN_PATH asset: %d", shellRec.Code)
	}

	authedAssetReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/"+h.manifest.EntryJS, nil)
	authedAssetReq.AddCookie(sessionCookie)
	authedAssetRec := httptest.NewRecorder()
	h.ServeHTTP(authedAssetRec, authedAssetReq)
	if authedAssetRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for authed admin asset, got %d", authedAssetRec.Code)
	}
	if cc := authedAssetRec.Header().Get("Cache-Control"); cc != "private, max-age=31536000, immutable" {
		t.Fatalf("unexpected Cache-Control for admin asset: %q", cc)
	}

	// Owner bypasses maintenance on `/`.
	ownerHomeReq := httptest.NewRequest(http.MethodGet, "/", nil)
	ownerHomeReq.AddCookie(sessionCookie)
	ownerHomeRec := httptest.NewRecorder()
	h.ServeHTTP(ownerHomeRec, ownerHomeReq)
	if ownerHomeRec.Code != http.StatusOK || !strings.Contains(ownerHomeRec.Body.String(), `id="app-content"`) {
		t.Fatalf("owner preview failed during maintenance: %d", ownerHomeRec.Code)
	}

	// Fetch CSRF token via session API.
	sessReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/api/session", nil)
	sessReq.AddCookie(sessionCookie)
	sessRec := httptest.NewRecorder()
	h.ServeHTTP(sessRec, sessReq)
	var sessResp struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.NewDecoder(sessRec.Body).Decode(&sessResp); err != nil || sessResp.CSRFToken == "" {
		t.Fatalf("failed to get CSRF token: %v", err)
	}

	// Reject javascript: contact URI in settings update.
	badBody, _ := json.Marshal(SiteSettings{
		IsOpen:             true,
		SiteTitle:          "Wolves",
		MaintenanceTitle:   "维护中",
		MaintenanceNote:    "稍后恢复",
		MaintenanceContact: "javascript:alert(1)",
		CodeWrap:           true,
		PageScale:          100,
	})
	badSetReq := httptest.NewRequest(http.MethodPut, cfg.LoginPath+"/api/settings", bytes.NewReader(badBody))
	badSetReq.AddCookie(sessionCookie)
	badSetReq.Header.Set("Origin", cfg.SiteURL)
	badSetReq.Header.Set("X-CSRF-Token", sessResp.CSRFToken)
	badSetRec := httptest.NewRecorder()
	h.ServeHTTP(badSetRec, badSetReq)
	if badSetRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for javascript: contact, got %d", badSetRec.Code)
	}

	// Save valid settings opening the site.
	goodBody, _ := json.Marshal(SiteSettings{
		IsOpen:             true,
		SiteTitle:          "Wolves",
		SiteSubtitle:       "个人笔记",
		MaintenanceTitle:   "维护中",
		MaintenanceNote:    "站点整理中，预计周末恢复",
		MaintenanceContact: "mailto:evan@example.com",
		CodeWrap:           true,
		PageScale:          100,
	})
	goodSetReq := httptest.NewRequest(http.MethodPut, cfg.LoginPath+"/api/settings", bytes.NewReader(goodBody))
	goodSetReq.AddCookie(sessionCookie)
	goodSetReq.Header.Set("Origin", cfg.SiteURL)
	goodSetReq.Header.Set("X-CSRF-Token", sessResp.CSRFToken)
	goodSetRec := httptest.NewRecorder()
	h.ServeHTTP(goodSetRec, goodSetReq)
	if goodSetRec.Code != http.StatusOK {
		t.Fatalf("expected 200 updating settings, got %d (%s)", goodSetRec.Code, goodSetRec.Body.String())
	}

	// When site is open, decoy paths /admin, /login, /wp-admin return identical 404 as random missing path, and /api/* still returns 401 JSON.
	openHomeRec := httptest.NewRecorder()
	h.ServeHTTP(openHomeRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if openHomeRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on open home, got %d", openHomeRec.Code)
	}
	unauthOpenAPI := httptest.NewRecorder()
	h.ServeHTTP(unauthOpenAPI, httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/api/settings", nil))
	if unauthOpenAPI.Code != http.StatusUnauthorized || !strings.Contains(unauthOpenAPI.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("expected 401 JSON when site open too, got %d", unauthOpenAPI.Code)
	}

	var notFoundBodies []string
	for _, decoy := range []string{"/admin", "/login", "/wp-admin", "/random-missing-987"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, decoy, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %s, got %d", decoy, rec.Code)
		}
		b, _ := io.ReadAll(rec.Body)
		notFoundBodies = append(notFoundBodies, string(b))
	}
	for i := 1; i < len(notFoundBodies); i++ {
		if notFoundBodies[i] != notFoundBodies[0] {
			t.Fatalf("decoy 404 differed from random 404")
		}
	}
}

func loginOwnerForTest(t *testing.T, h *Handler, cfg config.Config) (*http.Cookie, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": cfg.AdminUser, "password": cfg.AdminPass})
	req := httptest.NewRequest(http.MethodPost, cfg.LoginPath+"/api/login", bytes.NewReader(body))
	req.Header.Set("Origin", cfg.SiteURL)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("api login failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		CSRFToken string `json:"csrfToken"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	return rec.Result().Cookies()[0], resp.CSRFToken
}

func TestMediaPostsUnlockAndViewDedup(t *testing.T) {
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	h, st, cfg := setupTestHandlerWithClock(t, func() time.Time { return now })
	ck, csrf := loginOwnerForTest(t, h, cfg)

	// Open site via settings.
	if _, err := UpdateSettings(context.Background(), st, SiteSettings{
		IsOpen:           true,
		SiteTitle:        "Wolves",
		MaintenanceTitle: "维护中",
		ShowMemos:        true,
	}); err != nil {
		t.Fatalf("open settings: %v", err)
	}

	// Upload PNG via M/media multipart.
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "diagram.png")
	_, _ = fw.Write([]byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
		0x42, 0x60, 0x82,
	})
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, cfg.LoginPath+"/api/media", &mpBuf)
	upReq.AddCookie(ck)
	upReq.Header.Set("Origin", cfg.SiteURL)
	upReq.Header.Set("X-CSRF-Token", csrf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upRec := httptest.NewRecorder()
	h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("media upload failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var upItem media.Item
	_ = json.NewDecoder(upRec.Body).Decode(&upItem)

	// Preview endpoint produces consistent TOC and sanitized HTML without persisting.
	prevReq := httptest.NewRequest(http.MethodPost, cfg.LoginPath+"/api/preview", strings.NewReader(`{"bodyMd":"## 第一节\n\n<script>bad()</script>"}`))
	prevReq.AddCookie(ck)
	prevReq.Header.Set("Origin", cfg.SiteURL)
	prevReq.Header.Set("X-CSRF-Token", csrf)
	prevRec := httptest.NewRecorder()
	h.ServeHTTP(prevRec, prevReq)
	if prevRec.Code != http.StatusOK || strings.Contains(prevRec.Body.String(), "<script>") {
		t.Fatalf("preview failed or leaked script: %d %s", prevRec.Code, prevRec.Body.String())
	}

	// Create password-protected post referencing the uploaded media.
	pPayload, _ := json.Marshal(posts.SaveInput{
		Slug:         "locked-notes",
		Title:        "保密标题不应泄露",
		Summary:      "保密摘要",
		CoverMediaID: &upItem.ID,
		BodyMD:       "## 章节一\n\n![图](" + upItem.URL + ")",
		Visibility:   "password",
		Password:     "film",
	})
	createReq := httptest.NewRequest(http.MethodPost, cfg.LoginPath+"/api/posts", bytes.NewReader(pPayload))
	createReq.AddCookie(ck)
	createReq.Header.Set("Origin", cfg.SiteURL)
	createReq.Header.Set("X-CSRF-Token", csrf)
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create post failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created posts.Post
	_ = json.NewDecoder(createRec.Body).Decode(&created)

	// Guest sees generic challenge without leaking title/summary/media.
	chRec := httptest.NewRecorder()
	h.ServeHTTP(chRec, httptest.NewRequest(http.MethodGet, "/posts/locked-notes", nil))
	if chRec.Code != http.StatusOK || strings.Contains(chRec.Body.String(), "保密标题不应泄露") {
		t.Fatalf("challenge page leaked title or wrong status: %d", chRec.Code)
	}
	mediaBlocked := httptest.NewRecorder()
	h.ServeHTTP(mediaBlocked, httptest.NewRequest(http.MethodGet, upItem.URL, nil))
	if mediaBlocked.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on locked media before unlock, got %d", mediaBlocked.Code)
	}

	// Unlock post -> guest gets unlock cookie, can read post & media with Range.
	unlockReq := httptest.NewRequest(http.MethodPost, "/posts/locked-notes", strings.NewReader("password=film"))
	unlockReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	unlockReq.Header.Set("Origin", cfg.SiteURL)
	unlockRec := httptest.NewRecorder()
	h.ServeHTTP(unlockRec, unlockReq)
	if unlockRec.Code != http.StatusSeeOther || len(unlockRec.Result().Cookies()) == 0 {
		t.Fatalf("unlock failed: %d", unlockRec.Code)
	}
	unlockCookie := unlockRec.Result().Cookies()[0]

	mediaAllowedReq := httptest.NewRequest(http.MethodGet, upItem.URL, nil)
	mediaAllowedReq.AddCookie(unlockCookie)
	mediaAllowedReq.Header.Set("Range", "bytes=0-7")
	mediaAllowedRec := httptest.NewRecorder()
	h.ServeHTTP(mediaAllowedRec, mediaAllowedReq)
	if mediaAllowedRec.Code != http.StatusPartialContent || mediaAllowedRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected 206 partial content with nosniff, got %d", mediaAllowedRec.Code)
	}

	// Deleting referenced media returns 409.
	delReq := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/media/%d", cfg.LoginPath, upItem.ID), nil)
	delReq.AddCookie(ck)
	delReq.Header.Set("Origin", cfg.SiteURL)
	delReq.Header.Set("X-CSRF-Token", csrf)
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting in-use media, got %d", delRec.Code)
	}

	// Publish post, verify view dedup across concurrent hits, second browser, and +31m clock.
	pubPayload, _ := json.Marshal(posts.SaveInput{
		Slug:       "locked-notes",
		Title:      "公开长文",
		BodyMD:     "## 章节一\n\n正式公开",
		Visibility: "public",
		Revision:   created.Revision,
	})
	pubReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("%s/api/posts/%d", cfg.LoginPath, created.ID), bytes.NewReader(pubPayload))
	pubReq.AddCookie(ck)
	pubReq.Header.Set("Origin", cfg.SiteURL)
	pubReq.Header.Set("X-CSRF-Token", csrf)
	pubRec := httptest.NewRecorder()
	h.ServeHTTP(pubRec, pubReq)
	if pubRec.Code != http.StatusOK {
		t.Fatalf("publish failed: %d %s", pubRec.Code, pubRec.Body.String())
	}

	// First GET issues wolves_vid cookie.
	readRec := httptest.NewRecorder()
	h.ServeHTTP(readRec, httptest.NewRequest(http.MethodGet, "/posts/locked-notes", nil))
	var vidCookie *http.Cookie
	for _, c := range readRec.Result().Cookies() {
		if c.Name == viewerCookieName {
			vidCookie = c
		}
	}
	if vidCookie == nil {
		t.Fatalf("expected wolves_vid cookie on guest article view")
	}

	// Concurrent 5 view beacons from browser 1 -> increments by 1 total.
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/views", strings.NewReader(fmt.Sprintf(`{"postId":%d}`, created.ID)))
			req.Header.Set("Origin", cfg.SiteURL)
			req.AddCookie(vidCookie)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
		}()
	}
	wg.Wait()

	gotPost, _ := h.posts.GetByID(context.Background(), created.ID)
	if gotPost.ViewCount != 1 {
		t.Fatalf("expected ViewCount=1 after concurrent same-browser hits, got %d", gotPost.ViewCount)
	}

	// Cross-origin request and owner preview must NOT increment.
	crossView := httptest.NewRequest(http.MethodPost, "/api/views", strings.NewReader(fmt.Sprintf(`{"postId":%d}`, created.ID)))
	crossView.Header.Set("Origin", "https://attacker.example")
	crossRec := httptest.NewRecorder()
	h.ServeHTTP(crossRec, crossView)
	if crossRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-origin view post, got %d", crossRec.Code)
	}
	ownerView := httptest.NewRequest(http.MethodPost, "/api/views", strings.NewReader(fmt.Sprintf(`{"postId":%d}`, created.ID)))
	ownerView.Header.Set("Origin", cfg.SiteURL)
	ownerView.AddCookie(ck)
	ownerRec := httptest.NewRecorder()
	h.ServeHTTP(ownerRec, ownerView)
	gotPost, _ = h.posts.GetByID(context.Background(), created.ID)
	if gotPost.ViewCount != 1 {
		t.Fatalf("owner preview incremented view count: %d", gotPost.ViewCount)
	}

	// Second browser increments to 2.
	b2Req := httptest.NewRequest(http.MethodPost, "/api/views", strings.NewReader(fmt.Sprintf(`{"postId":%d}`, created.ID)))
	b2Req.Header.Set("Origin", cfg.SiteURL)
	b2Req.AddCookie(&http.Cookie{Name: viewerCookieName, Value: "browser-2-vid"})
	h.ServeHTTP(httptest.NewRecorder(), b2Req)
	gotPost, _ = h.posts.GetByID(context.Background(), created.ID)
	if gotPost.ViewCount != 2 {
		t.Fatalf("expected ViewCount=2 for second browser, got %d", gotPost.ViewCount)
	}

	// Advance clock by 31 minutes -> browser 1 increments to 3.
	now = now.Add(31 * time.Minute)
	b1Later := httptest.NewRequest(http.MethodPost, "/api/views", strings.NewReader(fmt.Sprintf(`{"postId":%d}`, created.ID)))
	b1Later.Header.Set("Origin", cfg.SiteURL)
	b1Later.AddCookie(vidCookie)
	h.ServeHTTP(httptest.NewRecorder(), b1Later)
	gotPost, _ = h.posts.GetByID(context.Background(), created.ID)
	if gotPost.ViewCount != 3 {
		t.Fatalf("expected ViewCount=3 after 30m window, got %d", gotPost.ViewCount)
	}

	// Bounded capacity eviction check.
	for i := 0; i < viewTrackerMaxEntries+50; i++ {
		h.views.ShouldCount(fmt.Sprintf("cap-%d", i), 1)
	}
	if len(h.views.seenAt) > viewTrackerMaxEntries {
		t.Fatalf("viewTracker exceeded max capacity: %d", len(h.views.seenAt))
	}
}

func TestSearchRSSExportAndFourStateSecurityMatrix(t *testing.T) {
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
	h, st, cfg := setupTestHandlerWithClock(t, func() time.Time { return now })
	ck, csrf := loginOwnerForTest(t, h, cfg)

	_, _ = UpdateSettings(context.Background(), st, SiteSettings{
		IsOpen:           true,
		SiteTitle:        "Wolves",
		SiteSubtitle:     "全栈笔记",
		MaintenanceTitle: "维护中",
		ShowMemos:        true,
	})

	// Upload two files with identical filename "shot.png" + one spaced PDF/TXT "my notes.txt".
	upload := func(name string, data []byte) media.Item {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = fw.Write(data)
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, cfg.LoginPath+"/api/media", &buf)
		req.AddCookie(ck)
		req.Header.Set("Origin", cfg.SiteURL)
		req.Header.Set("X-CSRF-Token", csrf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %s failed: %d", name, rec.Code)
		}
		var it media.Item
		_ = json.NewDecoder(rec.Body).Decode(&it)
		return it
	}
	png1 := []byte{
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
	m1 := upload("shot.png", png1)
	m2 := upload("shot.png", png1)
	m3 := upload("my notes.txt", []byte("hello offline notes"))

	// Create 4 posts with distinct marker tokens.
	var uid int64
	_ = st.DB().QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&uid)
	pubPost, err := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug:         "pub-alpha",
		Title:        "MARKER_PUB 博客迁移",
		CoverMediaID: &m1.ID,
		BodyMD:       "![图1](" + m1.URL + ")\n\n[笔记](" + m3.URL + ")\n\n[引用图][r1]\n\n```md\n![围栏保留](" + m1.URL + ")\n```\n\n[r1]: " + m2.URL,
		Tags:         []string{"Go"},
		Visibility:   "public",
	})
	if err != nil {
		t.Fatalf("create pub: %v", err)
	}
	privPost, _ := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "priv-beta", Title: "MARKER_PRIVATE_SECRET", BodyMD: "MARKER_PRIVATE_BODY", Visibility: "private",
	})
	draftPost, _ := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "draft-gamma", Title: "MARKER_DRAFT_SECRET", BodyMD: "MARKER_DRAFT_BODY", Visibility: "draft",
	})
	pwPost, _ := h.posts.Create(context.Background(), uid, posts.SaveInput{
		Slug: "pw-delta", Title: "MARKER_PW_SECRET", BodyMD: "MARKER_PW_BODY ![m2](" + m2.URL + ")", Visibility: "password", Password: "secret",
	})
	_, _, _ = privPost, draftPost, pwPost

	// Unlock pwPost for guest token check.
	unReq := httptest.NewRequest(http.MethodPost, "/posts/pw-delta", strings.NewReader("password=secret"))
	unReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	unReq.Header.Set("Origin", cfg.SiteURL)
	unRec := httptest.NewRecorder()
	h.ServeHTTP(unRec, unReq)
	pwCookie := unRec.Result().Cookies()[0]

	// Cross-matrix check: unlocked guest still CANNOT see MARKER_PW_SECRET/MARKER_PW_BODY in /blog, /search, /api/search, /rss.xml, or /api/export!
	for _, endpoint := range []string{"/blog", "/search?q=MARKER_PW_SECRET", "/api/search?q=MARKER_PW_SECRET", "/rss.xml"} {
		req := httptest.NewRequest(http.MethodGet, endpoint, nil)
		req.AddCookie(pwCookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		body := rec.Body.String()
		for _, forbidden := range []string{"MARKER_PRIVATE_SECRET", "MARKER_DRAFT_SECRET", "MARKER_PW_BODY", "/posts/pw-delta"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("endpoint %s leaked restricted marker %s", endpoint, forbidden)
			}
		}
		if strings.HasPrefix(endpoint, "/api/search") {
			var sResp struct {
				Total int   `json:"total"`
				Items []any `json:"items"`
			}
			if err := json.Unmarshal([]byte(body), &sResp); err != nil || sResp.Total != 0 || len(sResp.Items) != 0 {
				t.Fatalf("api/search returned restricted items: %s", body)
			}
		}
	}
	// Unlocked guest cannot access M/export either.
	unauthExp := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/api/export", nil)
	unauthExp.AddCookie(pwCookie)
	unauthExpRec := httptest.NewRecorder()
	h.ServeHTTP(unauthExpRec, unauthExp)
	if unauthExpRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for non-owner export, got %d", unauthExpRec.Code)
	}

	// Verify RSS parses cleanly and uses SITE_URL regardless of Host header.
	rssReq := httptest.NewRequest(http.MethodGet, "/rss.xml", nil)
	rssReq.Host = "spoofed.evil.com"
	rssRec := httptest.NewRecorder()
	h.ServeHTTP(rssRec, rssReq)
	if rssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 RSS, got %d", rssRec.Code)
	}
	var rssDoc rssEnvelope
	if err := xml.Unmarshal(rssRec.Body.Bytes(), &rssDoc); err != nil {
		t.Fatalf("invalid RSS XML: %v", err)
	}
	if len(rssDoc.Channel.Items) != 1 || rssDoc.Channel.Items[0].Link != cfg.SiteURL+"/posts/"+pubPost.Slug {
		t.Fatalf("unexpected RSS items: %+v", rssDoc.Channel.Items)
	}

	// Search API hits public multi-word query ("博客 迁移") & case-insensitive "go".
	for _, q := range []string{"博客 迁移", "go"} {
		sRec := httptest.NewRecorder()
		h.ServeHTTP(sRec, httptest.NewRequest(http.MethodGet, "/api/search?q="+url.QueryEscape(q), nil))
		if sRec.Code != http.StatusOK || !strings.Contains(sRec.Body.String(), "MARKER_PUB") {
			t.Fatalf("search %q missed public post: %d %s", q, sRec.Code, sRec.Body.String())
		}
	}

	// Close site for maintenance -> search, API search, conditional RSS all return 503 maintenance HTML.
	_, _ = UpdateSettings(context.Background(), st, SiteSettings{IsOpen: false, SiteTitle: "Wolves", MaintenanceTitle: "维护中", ShowMemos: true})
	for _, p := range []string{"/search?q=go", "/api/search?q=go", "/rss.xml"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.Header.Set("If-None-Match", `"stale-etag"`)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "MARKER_PUB") {
			t.Fatalf("maintenance failed on %s: code=%d", p, rec.Code)
		}
	}

	// Owner can still export ZIP during maintenance!
	expReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/api/export", nil)
	expReq.AddCookie(ck)
	expRec := httptest.NewRecorder()
	h.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("owner export failed: %d %s", expRec.Code, expRec.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(expRec.Body.Bytes()), int64(expRec.Body.Len()))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	zipEntries := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		zipEntries[f.Name] = string(b)
	}

	var exportedSettings SiteSettings
	if err := json.Unmarshal([]byte(zipEntries["portal/settings.json"]), &exportedSettings); err != nil {
		t.Fatalf("decode exported settings: %v", err)
	}
	if !exportedSettings.ShowMemos || exportedSettings.IsOpen {
		t.Fatalf("exported settings mismatch: %+v", exportedSettings)
	}

	// Verify duplicate media filenames deduplicated by ID and hashes match.
	shot1Key := fmt.Sprintf("media/%d-shot.png", m1.ID)
	shot2Key := fmt.Sprintf("media/%d-shot.png", m2.ID)
	txtKey := fmt.Sprintf("media/%d-my notes.txt", m3.ID)
	for _, k := range []string{shot1Key, shot2Key, txtKey} {
		if _, ok := zipEntries[k]; !ok {
			t.Fatalf("missing exported media entry %s", k)
		}
	}
	sum := sha256.Sum256([]byte(zipEntries[shot1Key]))
	if hex.EncodeToString(sum[:]) != m1.SHA256 {
		t.Fatalf("exported media SHA-256 mismatch")
	}
	pubMD := zipEntries[fmt.Sprintf("posts/%d-pub-alpha.md", pubPost.ID)]
	if !strings.Contains(pubMD, fmt.Sprintf("../media/%d-shot.png", m1.ID)) ||
		!strings.Contains(pubMD, fmt.Sprintf("../media/%d-my%%20notes.txt", m3.ID)) ||
		!strings.Contains(pubMD, fmt.Sprintf("[r1]: ../media/%d-shot.png", m2.ID)) ||
		!strings.Contains(pubMD, "![围栏保留]("+m1.URL+")") {
		t.Fatalf("exported markdown link rewriting invalid:\n%s", pubMD)
	}
	// Ensure no password hashes / secrets leaked in export.
	for name, contentStr := range zipEntries {
		if strings.Contains(contentStr, "$argon2id$") || strings.Contains(contentStr, cfg.AdminPass) {
			t.Fatalf("export leaked credential material in %s", name)
		}
	}

	// Simulate missing media file on disk -> M/export MUST return 500 JSON before sending 200 header!
	m3Full, err := h.media.GetByID(context.Background(), m3.ID)
	if err != nil {
		t.Fatalf("get m3: %v", err)
	}
	if err := os.Remove(h.media.FilePath(m3Full)); err != nil {
		t.Fatalf("remove m3 on disk: %v", err)
	}
	failExpReq := httptest.NewRequest(http.MethodGet, cfg.LoginPath+"/api/export", nil)
	failExpReq.AddCookie(ck)
	failExpRec := httptest.NewRecorder()
	h.ServeHTTP(failExpRec, failExpReq)
	if failExpRec.Code != http.StatusInternalServerError || !strings.Contains(failExpRec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("expected 500 JSON on missing disk media during export, got %d %q", failExpRec.Code, failExpRec.Header().Get("Content-Type"))
	}
}
