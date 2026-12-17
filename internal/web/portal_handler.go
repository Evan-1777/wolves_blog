package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/content"
	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
)

func (h *Handler) handleAdminPortal(w http.ResponseWriter, r *http.Request, sub string, sess auth.Session) {
	switch {
	case sub == "/api/memos" || strings.HasPrefix(sub, "/api/memos/"):
		h.handleAdminMemos(w, r, sub, sess)
	case sub == "/api/pages" || strings.HasPrefix(sub, "/api/pages/"):
		h.handleAdminPages(w, r, sub, sess)
	case sub == "/api/projects" || strings.HasPrefix(sub, "/api/projects/"):
		h.handleAdminProjects(w, r, sub, sess)
	case sub == "/api/cards" || strings.HasPrefix(sub, "/api/cards/"):
		h.handleAdminCards(w, r, sub, sess)
	default:
		writeJSONError(w, http.StatusNotFound, "not found")
	}
}

func (h *Handler) handleAdminMemos(w http.ResponseWriter, r *http.Request, sub string, sess auth.Session) {
	if sub == "/api/memos" {
		switch r.Method {
		case http.MethodGet:
			items, total, err := h.portal.ListMemos(r.Context(), false, 100, 0)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "查询短记失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
		case http.MethodPost:
			var in portal.MemoInput
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024)).Decode(&in); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json")
				return
			}
			created, err := h.portal.CreateMemo(r.Context(), sess.User.ID, in)
			if err != nil {
				writePortalErr(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(sub, "/api/memos/"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var in portal.MemoInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024)).Decode(&in); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := h.portal.UpdateMemo(r.Context(), id, in)
		if err != nil {
			writePortalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := h.portal.DeleteMemo(r.Context(), id); err != nil {
			writePortalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) handleAdminPages(w http.ResponseWriter, r *http.Request, sub string, sess auth.Session) {
	if sub == "/api/pages" {
		switch r.Method {
		case http.MethodGet:
			items, err := h.portal.ListPages(r.Context(), false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "查询独立页失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		case http.MethodPost:
			var in portal.PageInput
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json")
				return
			}
			created, err := h.portal.CreatePage(r.Context(), sess.User.ID, in)
			if err != nil {
				writePortalErr(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(sub, "/api/pages/"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var in portal.PageInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := h.portal.UpdatePage(r.Context(), id, in)
		if err != nil {
			writePortalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := h.portal.DeletePage(r.Context(), id); err != nil {
			writePortalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) handleAdminProjects(w http.ResponseWriter, r *http.Request, sub string, sess auth.Session) {
	if sub == "/api/projects" {
		switch r.Method {
		case http.MethodGet:
			items, err := h.portal.ListProjects(r.Context(), false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "查询项目失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		case http.MethodPost:
			var in portal.ProjectInput
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&in); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json")
				return
			}
			created, err := h.portal.CreateProject(r.Context(), sess.User.ID, in)
			if err != nil {
				writePortalErr(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(sub, "/api/projects/"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var in portal.ProjectInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&in); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := h.portal.UpdateProject(r.Context(), id, in)
		if err != nil {
			writePortalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := h.portal.DeleteProject(r.Context(), id); err != nil {
			writePortalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) handleAdminCards(w http.ResponseWriter, r *http.Request, sub string, sess auth.Session) {
	if sub == "/api/cards" {
		switch r.Method {
		case http.MethodGet:
			items, err := h.portal.ListCards(r.Context(), false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "查询首页卡片失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items, "kinds": portal.ValidCardKinds})
		case http.MethodPost:
			var in portal.CardInput
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024)).Decode(&in); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json")
				return
			}
			created, err := h.portal.CreateCard(r.Context(), sess.User.ID, in)
			if err != nil {
				writePortalErr(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	if sub == "/api/cards/reorder" {
		if r.Method != http.MethodPut {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var in struct {
			IDs []int64 `json:"ids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&in); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		if err := h.portal.ReorderCards(r.Context(), in.IDs); err != nil {
			writePortalErr(w, err)
			return
		}
		items, _ := h.portal.ListCards(r.Context(), false)
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	}

	id, err := strconv.ParseInt(strings.TrimPrefix(sub, "/api/cards/"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var in portal.CardInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512*1024)).Decode(&in); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := h.portal.UpdateCard(r.Context(), id, in)
		if err != nil {
			writePortalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := h.portal.DeleteCard(r.Context(), id); err != nil {
			writePortalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func writePortalErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, portal.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, portal.ErrSlugConflict):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, portal.ErrValidation):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, "操作失败")
	}
}

func (h *Handler) serveMemos(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requestShowMemos(r, settings) {
		h.serveNotFound(w, r, settings)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const perPage = 20
	items, total, err := h.portal.ListMemos(r.Context(), true, perPage, (page-1)*perPage)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	var views []memoView
	for _, m := range items {
		rendered, _ := content.Render(m.BodyMD)
		views = append(views, memoView{
			Memo:      m,
			DateLabel: formatRFC3339Date(m.CreatedAt, h.cfg.SiteLoc),
			BodyHTML:  rendered.HTML,
		})
	}
	totalPages := max(1, (total+perPage-1)/perPage)
	var buf bytes.Buffer
	_ = memosTmpl.Execute(&buf, map[string]any{
		"Memos":      views,
		"Page":       page,
		"TotalPages": totalPages,
		"PrevURL":    pageURL("/memos", page-1, totalPages),
		"NextURL":    pageURL("/memos", page+1, totalPages),
	})
	h.renderPublicPage(w, r, pageShellData{
		Title:     "短记 - " + settings.SiteTitle,
		ActiveNav: "memos",
		Settings:  settings,
		BodyHTML:  template.HTML(buf.String()),
		FeedURL:   h.cfg.SiteURL + "/rss.xml",
	})
}

func (h *Handler) servePageDetail(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	slug := strings.TrimPrefix(r.URL.Path, "/pages/")
	if slug == "" || strings.Contains(slug, "/") {
		h.serveNotFound(w, r, settings)
		return
	}
	pg, err := h.portal.GetPublicPageBySlug(r.Context(), slug)
	if errors.Is(err, portal.ErrNotFound) {
		h.serveNotFound(w, r, settings)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	rendered, _ := content.Render(pg.BodyMD)
	var buf bytes.Buffer
	_ = customPageTmpl.Execute(&buf, map[string]any{
		"Page":     pg,
		"BodyHTML": rendered.HTML,
	})
	h.renderPublicPage(w, r, pageShellData{
		Title:     pg.Title + " - " + settings.SiteTitle,
		ActiveNav: "page:" + pg.Slug,
		Settings:  settings,
		BodyHTML:  template.HTML(buf.String()),
		FeedURL:   h.cfg.SiteURL + "/rss.xml",
	})
}

func (h *Handler) serveProjects(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, err := h.portal.ListProjects(r.Context(), true)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	_ = projectsTmpl.Execute(&buf, map[string]any{"Projects": items})
	h.renderPublicPage(w, r, pageShellData{
		Title:     "作品 - " + settings.SiteTitle,
		ActiveNav: "projects",
		Settings:  settings,
		BodyHTML:  template.HTML(buf.String()),
		FeedURL:   h.cfg.SiteURL + "/rss.xml",
	})
}

func (h *Handler) serveBentoHome(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cards, err := h.portal.ListCards(r.Context(), true)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	showMemos := requestShowMemos(r, settings)
	pubPosts, _, _ := h.posts.ListPublic(r.Context(), posts.ListFilter{Limit: 20})
	pubTags, _ := h.posts.ListPublicTags(r.Context())
	var pubMemos []portal.Memo
	if showMemos {
		pubMemos, _, _ = h.portal.ListMemos(r.Context(), true, 10, 0)
	}
	pubProjects, _ := h.portal.ListProjects(r.Context(), true)
	stats, _ := h.portal.GetStats(r.Context())

	var cardViews []bentoCardView
	for _, c := range cards {
		cv := bentoCardView{
			HomeCard: c,
			Stats:    stats,
		}
		switch c.Kind {
		case "profile":
			cv.ProfileName, _ = c.Config["name"].(string)
			cv.ProfileBio, _ = c.Config["bio"].(string)
			if mid, ok := asInt64(c.Config["avatarMediaId"]); ok && mid > 0 {
				cv.AvatarURL = fmt.Sprintf("/media/%d", mid)
			}
		case "posts":
			mode, _ := c.Config["mode"].(string)
			if mode == "" {
				mode = "latest"
			}
			cv.PostsMode = mode
			if mode == "featured" {
				if pid, ok := asInt64(c.Config["featuredPostId"]); ok && pid > 0 {
					for _, p := range pubPosts {
						if p.ID == pid {
							s := h.toPostSummaries([]posts.Post{p})[0]
							cv.Featured = &s
							break
						}
					}
				} else if len(pubPosts) > 0 {
					s := h.toPostSummaries([]posts.Post{pubPosts[0]})[0]
					cv.Featured = &s
				}
			} else {
				limit := 4
				if l, ok := asInt64(c.Config["limit"]); ok && l > 0 {
					limit = int(l)
				}
				if limit > len(pubPosts) {
					limit = len(pubPosts)
				}
				cv.LatestPosts = h.toPostSummaries(pubPosts[:limit])
				cv.Tags = pubTags
			}
		case "memos":
			if !showMemos {
				continue
			}
			limit := 4
			if l, ok := asInt64(c.Config["limit"]); ok && l > 0 {
				limit = int(l)
			}
			if limit > len(pubMemos) {
				limit = len(pubMemos)
			}
			for _, m := range pubMemos[:limit] {
				rendered, _ := content.Render(m.BodyMD)
				cv.Memos = append(cv.Memos, memoView{
					Memo:      m,
					DateLabel: formatRFC3339Date(m.CreatedAt, h.cfg.SiteLoc),
					BodyHTML:  rendered.HTML,
				})
			}
		case "projects":
			limit := 4
			if l, ok := asInt64(c.Config["limit"]); ok && l > 0 {
				limit = int(l)
			}
			if limit > len(pubProjects) {
				limit = len(pubProjects)
			}
			cv.Projects = pubProjects[:limit]
		case "custom":
			bodyMd, _ := c.Config["bodyMd"].(string)
			rendered, _ := content.Render(bodyMd)
			cv.CustomHTML = rendered.HTML
			if mid, ok := asInt64(c.Config["mediaId"]); ok && mid > 0 {
				cv.MediaURL = fmt.Sprintf("/media/%d", mid)
			}
		case "stats":
			cv.ShowPosts = boolFromMap(c.Config, "showPosts", true)
			cv.ShowMemos = showMemos && boolFromMap(c.Config, "showMemos", true)
			cv.ShowTags = boolFromMap(c.Config, "showTags", true)
			cv.ShowViews = boolFromMap(c.Config, "showViews", true)
			if !cv.ShowPosts && !cv.ShowMemos && !cv.ShowTags && !cv.ShowViews {
				continue
			}
		}
		cardViews = append(cardViews, cv)
	}

	var buf bytes.Buffer
	_ = bentoHomeTmpl.Execute(&buf, map[string]any{
		"Cards":     cardViews,
		"Settings":  settings,
		"Landscape": landscapeSVG,
	})
	h.renderPublicPage(w, r, pageShellData{
		Title:       settings.SiteTitle,
		Description: settings.SiteSubtitle,
		ActiveNav:   "home",
		Settings:    settings,
		BodyHTML:    template.HTML(buf.String()),
		FeedURL:     h.cfg.SiteURL + "/rss.xml",
	})
}

func (h *Handler) renderPublicPage(w http.ResponseWriter, r *http.Request, d pageShellData) {
	d.ShowMemos = requestShowMemos(r, d.Settings)
	d.PublicJS = h.publicManifest.EntryJS
	d.PublicCSS = h.publicManifest.EntryCSS
	if h.portal != nil {
		d.NavPages, _ = h.portal.ListPages(r.Context(), true)
	}
	setNoStore(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	_ = renderPublicShell(w, d)
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}

func boolFromMap(m map[string]any, key string, def bool) bool {
	if m == nil {
		return def
	}
	v, ok := m[key].(bool)
	if !ok {
		return def
	}
	return v
}
