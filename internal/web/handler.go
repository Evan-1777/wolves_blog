package web

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/config"
	"github.com/evan-1777/wolves_blog/internal/media"
	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
	"github.com/evan-1777/wolves_blog/internal/search"
	"github.com/evan-1777/wolves_blog/internal/store"
)

// Handler serves public pages, hidden login, protected admin shell/APIs, and maintenance enforcement.
type Handler struct {
	cfg            config.Config
	store          *store.Store
	auth           *auth.Service
	media          *media.Service
	posts          *posts.Service
	portal         *portal.Service
	search         *search.Service
	views          *viewTracker
	publicFS       fs.FS
	adminFS        fs.FS
	publicManifest ViteManifest
	manifest       ViteManifest
}

// NewHandler wires HTTP routing, embedded static asset filesystems, and Vite manifest resolution.
func NewHandler(cfg config.Config, st *store.Store, authSvc *auth.Service, mediaSvc *media.Service, postsSvc *posts.Service, portalSvc *portal.Service, searchSvc *search.Service, embeddedFS fs.FS) (*Handler, error) {
	pubFS, err := fs.Sub(embeddedFS, "dist-public")
	if err != nil {
		return nil, err
	}
	admFS, err := fs.Sub(embeddedFS, "dist-admin")
	if err != nil {
		return nil, err
	}
	publicManifest, err := LoadViteManifest(pubFS)
	if err != nil {
		return nil, err
	}
	manifest, err := LoadViteManifest(admFS)
	if err != nil {
		return nil, err
	}
	return &Handler{
		cfg:            cfg,
		store:          st,
		auth:           authSvc,
		media:          mediaSvc,
		posts:          postsSvc,
		portal:         portalSvc,
		search:         searchSvc,
		views:          newViewTracker(authSvc.Now),
		publicFS:       pubFS,
		adminFS:        admFS,
		publicManifest: publicManifest,
		manifest:       manifest,
	}, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	reqPath := path.Clean(r.URL.Path)
	if !strings.HasPrefix(reqPath, "/") {
		reqPath = "/" + reqPath
	}
	// Preserve distinguishing {LOGIN_PATH} from {LOGIN_PATH}/ cleanly.
	rawPath := r.URL.Path

	// Lightweight liveness probe available even in maintenance mode.
	if rawPath == "/healthz" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		setNoStore(w)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte("ok\n"))
		return
	}

	var sess auth.Session
	var isOwner bool
	if ck, err := r.Cookie(auth.SessionCookieName); err == nil && ck.Value != "" {
		if s, ok, authErr := h.auth.Authenticate(r.Context(), ck.Value); authErr == nil && ok {
			sess = s
			isOwner = true
		}
	}
	r = r.WithContext(context.WithValue(r.Context(), ownerContextKey{}, isOwner))

	// 1. Data-free public shell assets (contains zero admin code or LOGIN_PATH).
	if strings.HasPrefix(rawPath, "/assets/public/") {
		assetPath := strings.TrimPrefix(rawPath, "/assets/public/")
		if strings.HasPrefix(assetPath, ".vite") {
			http.NotFound(w, r)
			return
		}
		h.serveStaticFS(w, r, h.publicFS, assetPath, true)
		return
	}

	// 2. Hidden login and protected admin namespace.
	if h.matchesLoginNamespace(rawPath) {
		h.handleAdminNamespace(w, r, sess, isOwner)
		return
	}

	// 3. Maintenance guard for all non-admin routes (public content, RSS, media, search, unknown decoys).
	settings, err := GetSettings(r.Context(), h.store)
	if err != nil {
		http.Error(w, "service unavailable", http.StatusInternalServerError)
		return
	}
	if !settings.IsOpen && !isOwner {
		h.serveMaintenance(w, r, settings)
		return
	}

	// 4. Public routing when open (or owner previewing).
	switch {
	case rawPath == "/":
		h.serveBentoHome(w, r, settings)
	case rawPath == "/blog":
		h.serveBlogList(w, r, settings, isOwner, "", "")
	case rawPath == "/archive":
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			http.Redirect(w, r, "/blog", http.StatusMovedPermanently)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	case rawPath == "/memos":
		h.serveMemos(w, r, settings)
	case rawPath == "/projects":
		h.serveProjects(w, r, settings)
	case rawPath == "/search":
		h.serveSearchPage(w, r, settings)
	case rawPath == "/api/search":
		h.handleSearchAPI(w, r, settings)
	case rawPath == "/rss.xml":
		h.serveRSS(w, r, settings)
	case rawPath == "/api/views":
		h.handlePublicViewCount(w, r, isOwner)
	case strings.HasPrefix(rawPath, "/pages/"):
		h.servePageDetail(w, r, settings)
	case strings.HasPrefix(rawPath, "/categories/"):
		slug := strings.TrimPrefix(rawPath, "/categories/")
		if slug == "" || strings.Contains(slug, "/") {
			h.serveNotFound(w, r, settings)
			return
		}
		h.serveBlogList(w, r, settings, isOwner, slug, "")
	case strings.HasPrefix(rawPath, "/tags/"):
		slug := strings.TrimPrefix(rawPath, "/tags/")
		if slug == "" || strings.Contains(slug, "/") {
			h.serveNotFound(w, r, settings)
			return
		}
		h.serveBlogList(w, r, settings, isOwner, "", slug)
	case strings.HasPrefix(rawPath, "/posts/"):
		h.servePostDetail(w, r, settings, isOwner)
	case strings.HasPrefix(rawPath, "/media/"):
		h.servePublicMedia(w, r, settings, isOwner)
	default:
		h.serveNotFound(w, r, settings)
	}
}

type ownerContextKey struct{}

func requestIsOwner(r *http.Request) bool {
	owner, _ := r.Context().Value(ownerContextKey{}).(bool)
	return owner
}

func requestShowMemos(r *http.Request, settings SiteSettings) bool {
	return settings.ShowMemos || requestIsOwner(r)
}

func (h *Handler) matchesLoginNamespace(rawPath string) bool {
	return rawPath == h.cfg.LoginPath || strings.HasPrefix(rawPath, h.cfg.LoginPath+"/")
}

func (h *Handler) handleAdminNamespace(w http.ResponseWriter, r *http.Request, sess auth.Session, isOwner bool) {
	sub := strings.TrimPrefix(r.URL.Path, h.cfg.LoginPath)

	// SSR Login form endpoint (exact LOGIN_PATH).
	if sub == "" {
		h.handleSSRLogin(w, r, isOwner)
		return
	}

	// Hidden API routes: always return JSON (401 when unauthenticated, even during maintenance).
	if strings.HasPrefix(sub, "/api/") {
		h.handleAdminAPI(w, r, sub, sess, isOwner)
		return
	}

	// Protected Vite admin assets.
	if strings.HasPrefix(sub, "/assets/") {
		if !isOwner {
			setNoStore(w)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		assetPath := strings.TrimPrefix(sub, "/")
		if strings.HasPrefix(assetPath, ".vite") {
			http.NotFound(w, r)
			return
		}
		h.serveStaticFS(w, r, h.adminFS, assetPath, false)
		return
	}

	// Admin SPA shell entry ({LOGIN_PATH}/).
	if sub == "/" {
		if !isOwner {
			setNoStore(w)
			http.Redirect(w, r, h.cfg.LoginPath, http.StatusSeeOther)
			return
		}
		settings, err := GetSettings(r.Context(), h.store)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		setNoStore(w)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodHead {
			return
		}
		_ = renderAdminShell(w, adminShellData{
			SiteTitle: settings.SiteTitle,
			LoginPath: h.cfg.LoginPath,
			CSRFToken: sess.CSRFToken,
			EntryJS:   h.manifest.EntryJS,
			EntryCSS:  h.manifest.EntryCSS,
		})
		return
	}

	// Unknown subpath under hidden prefix: mimic maintenance / 404 when unauthenticated.
	settings, err := GetSettings(r.Context(), h.store)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !isOwner && !settings.IsOpen {
		h.serveMaintenance(w, r, settings)
		return
	}
	h.serveNotFound(w, r, settings)
}

func (h *Handler) handleSSRLogin(w http.ResponseWriter, r *http.Request, isOwner bool) {
	setNoStore(w)
	settings, err := GetSettings(r.Context(), h.store)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if isOwner {
			http.Redirect(w, r, h.cfg.LoginPath+"/", http.StatusSeeOther)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodHead {
			return
		}
		_ = h.renderLoginPage(w, loginPageData{
			Title:  settings.SiteTitle,
			Action: h.cfg.LoginPath,
		})
	case http.MethodPost:
		if !h.auth.VerifySameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = h.renderLoginPage(w, loginPageData{Title: settings.SiteTitle, Action: h.cfg.LoginPath, ErrorMsg: "请求格式错误"})
			return
		}
		username := r.FormValue("username")
		password := r.FormValue("password")
		grant, err := h.auth.Login(r.Context(), h.auth.ClientIP(r), username, password)
		if err != nil {
			var rlErr auth.RateLimitError
			if errors.As(err, &rlErr) {
				secs := max(1, int(rlErr.RetryAfter.Seconds())+1)
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusTooManyRequests)
				_ = h.renderLoginPage(w, loginPageData{
					Title:    settings.SiteTitle,
					Action:   h.cfg.LoginPath,
					Username: username,
					ErrorMsg: "尝试过于频繁，请稍后再试",
				})
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_ = h.renderLoginPage(w, loginPageData{
				Title:    settings.SiteTitle,
				Action:   h.cfg.LoginPath,
				Username: username,
				ErrorMsg: "账号或口令错误",
			})
			return
		}
		http.SetCookie(w, h.auth.NewSessionCookie(grant.RawToken, grant.ExpiresAt))
		http.Redirect(w, r, h.cfg.LoginPath+"/", http.StatusSeeOther)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) handleAdminAPI(w http.ResponseWriter, r *http.Request, sub string, sess auth.Session, isOwner bool) {
	setNoStore(w)
	if sub == "/api/login" || sub == "/api/reauth" {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !h.auth.VerifySameOrigin(r) {
			writeJSONError(w, http.StatusForbidden, "origin mismatch")
			return
		}
		var payload struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&payload); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		grant, err := h.auth.Login(r.Context(), h.auth.ClientIP(r), payload.Username, payload.Password)
		if err != nil {
			var rlErr auth.RateLimitError
			if errors.As(err, &rlErr) {
				secs := max(1, int(rlErr.RetryAfter.Seconds())+1)
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				writeJSON(w, http.StatusTooManyRequests, map[string]any{
					"error":      "rate_limited",
					"retryAfter": secs,
				})
				return
			}
			writeJSONError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		http.SetCookie(w, h.auth.NewSessionCookie(grant.RawToken, grant.ExpiresAt))
		writeJSON(w, http.StatusOK, map[string]any{
			"csrfToken": grant.CSRFToken,
			"user":      grant.User,
		})
		return
	}

	if !isOwner {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if !h.auth.VerifyCSRF(sess, r, "") {
			writeJSONError(w, http.StatusForbidden, "invalid csrf token")
			return
		}
	}

	switch {
	case sub == "/api/session":
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"user":      sess.User,
			"csrfToken": sess.CSRFToken,
		})
	case sub == "/api/logout":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if ck, err := r.Cookie(auth.SessionCookieName); err == nil {
			_ = h.auth.Revoke(r.Context(), ck.Value)
		}
		http.SetCookie(w, h.auth.ClearSessionCookie())
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case sub == "/api/settings":
		switch r.Method {
		case http.MethodGet:
			settings, err := GetSettings(r.Context(), h.store)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "failed to load settings")
				return
			}
			writeJSON(w, http.StatusOK, settings)
		case http.MethodPut:
			var in settingsPatch
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&in); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json")
				return
			}
			updated, err := updateSettings(r.Context(), h.store, in)
			if err != nil {
				if errors.Is(err, ErrInvalidContact) || errors.Is(err, ErrInvalidPageScale) {
					writeJSONError(w, http.StatusBadRequest, err.Error())
					return
				}
				writeJSONError(w, http.StatusInternalServerError, "failed to update settings")
				return
			}
			writeJSON(w, http.StatusOK, updated)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case sub == "/api/preview" || sub == "/api/posts" || strings.HasPrefix(sub, "/api/posts/"):
		h.handleAdminPosts(w, r, sub, sess)
	case sub == "/api/media" || strings.HasPrefix(sub, "/api/media/"):
		h.handleAdminMedia(w, r, sub, sess)
	case sub == "/api/memos" || strings.HasPrefix(sub, "/api/memos/") ||
		sub == "/api/pages" || strings.HasPrefix(sub, "/api/pages/") ||
		sub == "/api/projects" || strings.HasPrefix(sub, "/api/projects/") ||
		sub == "/api/cards" || strings.HasPrefix(sub, "/api/cards/"):
		h.handleAdminPortal(w, r, sub, sess)
	case sub == "/api/export":
		h.handleAdminExport(w, r)
	default:
		writeJSONError(w, http.StatusNotFound, "not found")
	}
}

func (h *Handler) renderLoginPage(w http.ResponseWriter, d loginPageData) error {
	d.PublicJS = h.publicManifest.EntryJS
	d.PublicCSS = h.publicManifest.EntryCSS
	return renderLogin(w, d)
}

func (h *Handler) serveMaintenance(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	setNoStore(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method == http.MethodHead {
		return
	}
	_ = renderMaintenance(w, maintenancePageData{
		Settings:  settings,
		PublicJS:  h.publicManifest.EntryJS,
		PublicCSS: h.publicManifest.EntryCSS,
	})
}

func (h *Handler) serveNotFound(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	if h.portal != nil {
		navPages, _ := h.portal.ListPages(r.Context(), true)
		setNoStore(w)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		if r.Method == http.MethodHead {
			return
		}
		body := template.HTML(`<section class="wrap page"><div class="empty"><h1>404</h1><p>页面不存在或已移除。</p><p><a class="secondary" href="/">返回首页</a></p></div></section>`)
		_ = renderPublicShell(w, pageShellData{
			Title:     "未找到页面 - " + settings.SiteTitle,
			Settings:  settings,
			ShowMemos: requestShowMemos(r, settings),
			BodyHTML:  body,
			FeedURL:   h.cfg.SiteURL + "/rss.xml",
			NavPages:  navPages,
			PublicJS:  h.publicManifest.EntryJS,
			PublicCSS: h.publicManifest.EntryCSS,
		})
		return
	}
	setNoStore(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	if r.Method == http.MethodHead {
		return
	}
	body := template.HTML(`<section class="wrap page"><div class="empty"><h1>404</h1><p>页面不存在或已移除。</p><p><a class="secondary" href="/">返回首页</a></p></div></section>`)
	_ = renderPublicShell(w, pageShellData{
		Title:     "未找到页面 - " + settings.SiteTitle,
		Settings:  settings,
		ShowMemos: requestShowMemos(r, settings),
		BodyHTML:  body,
		FeedURL:   h.cfg.SiteURL + "/rss.xml",
		PublicJS:  h.publicManifest.EntryJS,
		PublicCSS: h.publicManifest.EntryCSS,
	})
}

func (h *Handler) serveStaticFS(w http.ResponseWriter, r *http.Request, fsys fs.FS, rel string, isPublic bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	clean := strings.TrimPrefix(path.Clean("/"+rel), "/")
	if clean == "" || clean == "." || strings.Contains(clean, "..") || clean == ".vite" || strings.HasPrefix(clean, ".vite/") {
		http.NotFound(w, r)
		return
	}
	info, err := fs.Stat(fsys, clean)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(clean, "assets/") {
		if isPublic {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		}
	}
	http.ServeFileFS(w, r, fsys, clean)
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("X-Frame-Options", "DENY")
}

func setNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
