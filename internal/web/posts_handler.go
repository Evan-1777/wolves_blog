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
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/content"
	"github.com/evan-1777/wolves_blog/internal/posts"
)

func unlockCookieName(postID int64) string {
	return fmt.Sprintf("wolves_unlock_%d", postID)
}

func (h *Handler) handleAdminPosts(w http.ResponseWriter, r *http.Request, sub string, sess auth.Session) {
	if sub == "/api/preview" {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var in struct {
			BodyMD string `json:"bodyMd"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		res, err := content.Render(in.BodyMD)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "Markdown 渲染失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"html":     string(res.HTML),
			"toc":      res.TOC,
			"mediaIds": res.MediaIDs,
		})
		return
	}

	if sub == "/api/posts" {
		switch r.Method {
		case http.MethodGet:
			q := r.URL.Query()
			limit, _ := strconv.Atoi(q.Get("limit"))
			offset, _ := strconv.Atoi(q.Get("offset"))
			items, total, err := h.posts.ListAdmin(r.Context(), posts.ListFilter{
				Visibility: q.Get("visibility"),
				Query:      q.Get("q"),
				Limit:      limit,
				Offset:     offset,
			})
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "查询文章失败")
				return
			}
			cats, _ := h.posts.ListPublicCategories(r.Context())
			tags, _ := h.posts.ListPublicTags(r.Context())
			writeJSON(w, http.StatusOK, map[string]any{
				"items":      items,
				"total":      total,
				"categories": cats,
				"tags":       tags,
			})
		case http.MethodPost:
			var in posts.SaveInput
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json")
				return
			}
			created, err := h.posts.Create(r.Context(), sess.User.ID, in)
			if err != nil {
				h.writePostErr(w, r, err, 0)
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	idStr := strings.TrimPrefix(sub, "/api/posts/")
	postID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || postID <= 0 {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}

	switch r.Method {
	case http.MethodGet:
		p, err := h.posts.GetByID(r.Context(), postID)
		if err != nil {
			h.writePostErr(w, r, err, postID)
			return
		}
		writeJSON(w, http.StatusOK, p)
	case http.MethodPut:
		var in posts.SaveInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := h.posts.Update(r.Context(), postID, in)
		if err != nil {
			h.writePostErr(w, r, err, postID)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := h.posts.Delete(r.Context(), postID); err != nil {
			h.writePostErr(w, r, err, postID)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) writePostErr(w http.ResponseWriter, r *http.Request, err error, postID int64) {
	switch {
	case errors.Is(err, posts.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, posts.ErrSlugConflict):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, posts.ErrRevisionConflict):
		payload := map[string]any{"error": err.Error()}
		if postID > 0 {
			if latest, getErr := h.posts.GetByID(r.Context(), postID); getErr == nil {
				payload["latest"] = latest
			}
		}
		writeJSON(w, http.StatusConflict, payload)
	case errors.Is(err, posts.ErrValidation), errors.Is(err, posts.ErrPasswordRequired), errors.Is(err, posts.ErrMediaNotFound):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, "文章操作失败")
	}
}

func (h *Handler) serveBlogList(w http.ResponseWriter, r *http.Request, settings SiteSettings, isOwner bool, catSlug, tagSlug string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if isOwner {
		setNoStore(w)
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const perPage = 10
	filter := posts.ListFilter{
		CategorySlug: catSlug,
		TagSlug:      tagSlug,
		Limit:        perPage,
		Offset:       (page - 1) * perPage,
	}
	var (
		items []posts.Post
		total int
		err   error
		cats  []posts.Category
		tags  []posts.Tag
	)
	if isOwner {
		items, total, err = h.posts.ListOwner(r.Context(), filter)
		cats, _ = h.posts.ListOwnerCategories(r.Context())
		tags, _ = h.posts.ListOwnerTags(r.Context())
	} else {
		items, total, err = h.posts.ListPublic(r.Context(), filter)
		cats, _ = h.posts.ListPublicCategories(r.Context())
		tags, _ = h.posts.ListPublicTags(r.Context())
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if (catSlug != "" || tagSlug != "") && total == 0 {
		h.serveNotFound(w, r, settings)
		return
	}
	totalPages := max(1, (total+perPage-1)/perPage)

	heading := "博客文章"
	activeLabel := ""
	basePath := "/blog"
	if catSlug != "" {
		basePath = "/categories/" + catSlug
		for _, c := range cats {
			if c.Slug == catSlug {
				activeLabel = c.Name
				heading = "分类 · " + c.Name
				break
			}
		}
	} else if tagSlug != "" {
		basePath = "/tags/" + tagSlug
		for _, t := range tags {
			if t.Slug == tagSlug {
				activeLabel = t.Name
				heading = "标签 · " + t.Name
				break
			}
		}
	}

	var buf bytes.Buffer
	_ = blogListTmpl.Execute(&buf, blogListViewData{
		Heading:     heading,
		ActiveLabel: activeLabel,
		Years:       buildCatalogYears(items, h.cfg.SiteLoc),
		Categories:  cats,
		Tags:        tags,
		CatSlug:     catSlug,
		TagSlug:     tagSlug,
		Total:       total,
		Page:        page,
		TotalPages:  totalPages,
		PrevURL:     pageURL(basePath, page-1, totalPages),
		NextURL:     pageURL(basePath, page+1, totalPages),
		Bookplate:   bookplateSVG,
	})

	h.renderPublicPage(w, r, pageShellData{
		Title:     heading + " - " + settings.SiteTitle,
		ActiveNav: "blog",
		Settings:  settings,
		BodyHTML:  template.HTML(buf.String()),
		FeedURL:   h.cfg.SiteURL + "/rss.xml",
	})
}

func (h *Handler) servePostDetail(w http.ResponseWriter, r *http.Request, settings SiteSettings, isOwner bool) {
	slug := strings.TrimPrefix(r.URL.Path, "/posts/")
	if slug == "" || strings.Contains(slug, "/") {
		h.serveNotFound(w, r, settings)
		return
	}

	p, err := h.posts.GetBySlug(r.Context(), slug)
	if errors.Is(err, posts.ErrNotFound) {
		h.serveNotFound(w, r, settings)
		return
	}
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodPost {
		if p.Visibility != "password" {
			h.serveNotFound(w, r, settings)
			return
		}
		if !h.auth.VerifySameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if err := r.ParseForm(); err != nil {
			h.renderChallenge(w, r, settings, slug, http.StatusBadRequest, "请求格式无效")
			return
		}
		_, rawToken, exp, err := h.posts.UnlockPost(r.Context(), h.auth.ClientIP(r), slug, r.FormValue("password"))
		if err != nil {
			var rlErr auth.RateLimitError
			if errors.As(err, &rlErr) {
				secs := max(1, int(rlErr.RetryAfter.Seconds())+1)
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				h.renderChallenge(w, r, settings, slug, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
				return
			}
			h.renderChallenge(w, r, settings, slug, http.StatusUnauthorized, "访问口令错误")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     unlockCookieName(p.ID),
			Value:    rawToken,
			Path:     "/",
			Expires:  exp,
			MaxAge:   int(time.Until(exp).Seconds()),
			HttpOnly: true,
			Secure:   h.auth.CookieSecure(),
			SameSite: http.SameSiteLaxMode,
		})
		http.Redirect(w, r, "/posts/"+slug, http.StatusSeeOther)
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !isOwner {
		switch p.Visibility {
		case "public":
		case "password":
			ck, ckErr := r.Cookie(unlockCookieName(p.ID))
			ok := false
			if ckErr == nil && ck.Value != "" {
				ok, _ = h.posts.VerifyUnlock(r.Context(), p.ID, ck.Value)
			}
			if !ok {
				h.renderChallenge(w, r, settings, slug, http.StatusOK, "")
				return
			}
		default:
			// draft or private
			h.serveNotFound(w, r, settings)
			return
		}
		// Ensure anonymous viewer cookie is issued before the view beacon fires.
		if ck, ckErr := r.Cookie(viewerCookieName); ckErr != nil || ck.Value == "" {
			http.SetCookie(w, &http.Cookie{
				Name:     viewerCookieName,
				Value:    newViewerID(),
				Path:     "/",
				MaxAge:   30 * 24 * 3600,
				HttpOnly: true,
				Secure:   h.auth.CookieSecure(),
				SameSite: http.SameSiteLaxMode,
			})
		}
	}

	rendered, err := content.Render(p.BodyMD)
	if err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	_ = postDetailTmpl.Execute(&buf, postDetailViewData{
		Post:       p,
		DateLabel:  formatPostDate(p, h.cfg.SiteLoc),
		HTML:       rendered.HTML,
		Artwork:    landscapeSVG,
		TOC:        rendered.TOC,
		TrackViews: !isOwner,
	})

	h.renderPublicPage(w, r, pageShellData{
		Title:       p.Title + " - " + settings.SiteTitle,
		Description: p.AutoSummary,
		ActiveNav:   "blog",
		Settings:    settings,
		BodyHTML:    template.HTML(buf.String()),
		FeedURL:     h.cfg.SiteURL + "/rss.xml",
	})
}

func (h *Handler) renderChallenge(w http.ResponseWriter, r *http.Request, settings SiteSettings, slug string, status int, errMsg string) {
	var buf bytes.Buffer
	_ = postChallengeTmpl.Execute(&buf, map[string]any{
		"Action":   "/posts/" + slug,
		"ErrorMsg": errMsg,
	})
	setNoStore(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	// Generic title prevents leaking protected post title in HTML metadata.
	_ = renderPublicShell(w, pageShellData{
		Title:     "受保护内容 - " + settings.SiteTitle,
		Settings:  settings,
		ShowMemos: requestShowMemos(r, settings),
		BodyHTML:  template.HTML(buf.String()),
		FeedURL:   h.cfg.SiteURL + "/rss.xml",
		PublicJS:  h.publicManifest.EntryJS,
		PublicCSS: h.publicManifest.EntryCSS,
	})
}

func (h *Handler) handlePublicViewCount(w http.ResponseWriter, r *http.Request, isOwner bool) {
	setNoStore(w)
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.auth.VerifySameOrigin(r) {
		writeJSONError(w, http.StatusForbidden, "origin mismatch")
		return
	}
	if strings.EqualFold(r.Header.Get("Purpose"), "prefetch") ||
		strings.EqualFold(r.Header.Get("Sec-Purpose"), "prefetch") ||
		strings.EqualFold(r.Header.Get("X-Moz"), "prefetch") {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if isOwner {
		writeJSON(w, http.StatusOK, map[string]any{"counted": false})
		return
	}

	var in struct {
		PostID int64 `json:"postId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || in.PostID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}

	p, err := h.posts.GetByID(r.Context(), in.PostID)
	if errors.Is(err, posts.ErrNotFound) {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}

	readable := p.Visibility == "public"
	if !readable && p.Visibility == "password" {
		if ck, ckErr := r.Cookie(unlockCookieName(p.ID)); ckErr == nil && ck.Value != "" {
			readable, _ = h.posts.VerifyUnlock(r.Context(), p.ID, ck.Value)
		}
	}
	if !readable {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}

	vid := ""
	if ck, err := r.Cookie(viewerCookieName); err == nil && ck.Value != "" {
		vid = ck.Value
	} else {
		vid = newViewerID()
		http.SetCookie(w, &http.Cookie{
			Name:     viewerCookieName,
			Value:    vid,
			Path:     "/",
			MaxAge:   30 * 24 * 3600,
			HttpOnly: true,
			Secure:   h.auth.CookieSecure(),
			SameSite: http.SameSiteLaxMode,
		})
	}

	counted := false
	nextCount := p.ViewCount
	if h.views.ShouldCount(vid, p.ID) {
		if updated, err := h.posts.IncrementViewCount(r.Context(), p.ID); err == nil {
			counted = true
			nextCount = updated
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"counted":   counted,
		"viewCount": nextCount,
	})
}

func (h *Handler) toPostSummaries(items []posts.Post) []postSummaryView {
	out := make([]postSummaryView, 0, len(items))
	for _, p := range items {
		out = append(out, postSummaryView{
			Post:      p,
			DateLabel: formatPostDate(p, h.cfg.SiteLoc),
		})
	}
	return out
}

func postTimestamp(p posts.Post) string {
	if p.PublishedAt != nil && *p.PublishedAt != "" {
		return *p.PublishedAt
	}
	return p.CreatedAt
}

func formatPostDate(p posts.Post, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	raw := postTimestamp(p)
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return t.In(loc).Format("2006-01-02")
}

func buildCatalogYears(items []posts.Post, loc *time.Location) []catalogYearView {
	if loc == nil {
		loc = time.UTC
	}
	years := make([]catalogYearView, 0)
	index := make(map[string]int)
	for _, p := range items {
		raw := postTimestamp(p)
		year, dateLabel, dateTime := raw, raw, raw
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			local := t.In(loc)
			year = strconv.Itoa(local.Year())
			dateLabel = local.Format("01.02")
			dateTime = local.Format("2006-01-02")
		}
		pos, ok := index[year]
		if !ok {
			pos = len(years)
			index[year] = pos
			years = append(years, catalogYearView{Year: year})
		}
		years[pos].Entries = append(years[pos].Entries, catalogEntryView{
			Title:     p.Title,
			URL:       "/posts/" + p.Slug,
			DateLabel: dateLabel,
			DateTime:  dateTime,
			Private:   p.Visibility != "public",
		})
	}
	return years
}

func pageURL(basePath string, page, totalPages int) string {
	if page < 1 || page > totalPages {
		return ""
	}
	if page == 1 {
		return basePath
	}
	return fmt.Sprintf("%s?page=%d", basePath, page)
}
