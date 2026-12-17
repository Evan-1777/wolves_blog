package web

import (
	"bytes"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/evan-1777/wolves_blog/internal/search"
)

var searchPageTmpl = template.Must(template.New("searchPage").Parse(`<section class="wrap page" data-search-app>
  <h1>站内搜索</h1>
  <form method="GET" action="/search" class="search row" style="gap:12px;margin-bottom:24px" data-search-form>
    <input
      type="search"
      name="q"
      value="{{.Query}}"
      placeholder="{{if .ShowMemos}}输入关键词检索文章、短记与独立页...{{else}}输入关键词检索文章与独立页...{{end}}"
      aria-label="搜索关键词"
      autofocus
      data-search-input
    >
    <button type="submit" class="primary">搜索</button>
  </form>
  <div data-search-status aria-live="polite"></div>
  <div data-search-results>
    {{if .Query}}
      {{if .Hits}}
      <div class="panel">
        {{range .Hits}}
        <a class="articleRow" href="{{.URL}}">
          <div style="min-width:0;flex:1">
            <h3>{{.Title}}</h3>
            {{if .Snippet}}<p style="margin:0 0 8px;color:var(--color-ink-muted);font-size:15px">{{.Snippet}}</p>{{end}}
            <div class="meta">
              {{if .Date}}<time>{{.Date}}</time>{{end}}
              {{if .Taxonomy}}<i></i><span>{{.Taxonomy}}</span>{{end}}
              <i></i><span>{{.SourceType}}</span>
            </div>
          </div>
        </a>
        {{end}}
      </div>
      {{else}}
      <div class="empty"><p>未找到与「{{.Query}}」匹配的公开内容。</p></div>
      {{end}}
      {{if gt .TotalPages 1}}
      <nav class="row" style="margin-top:20px" aria-label="搜索分页">
        {{if .PrevURL}}<a class="secondary" href="{{.PrevURL}}">上一页</a>{{else}}<span></span>{{end}}
        <small>第 {{.Page}} / {{.TotalPages}} 页</small>
        {{if .NextURL}}<a class="secondary" href="{{.NextURL}}">下一页</a>{{else}}<span></span>{{end}}
      </nav>
      {{end}}
    {{end}}
  </div>
</section>`))

func (h *Handler) handleSearchAPI(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	setNoStore(w)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const perPage = 10
	hits, total, err := h.search.Query(r.Context(), q, perPage, (page-1)*perPage, requestShowMemos(r, settings))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "检索失败")
		return
	}
	if hits == nil {
		hits = []search.Hit{}
	}
	totalPages := max(1, (total+perPage-1)/perPage)
	writeJSON(w, http.StatusOK, map[string]any{
		"query":      q,
		"items":      hits,
		"total":      total,
		"page":       page,
		"totalPages": totalPages,
	})
}

func (h *Handler) serveSearchPage(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const perPage = 10
	showMemos := requestShowMemos(r, settings)

	var hits []search.Hit
	var total int
	if q != "" {
		var err error
		hits, total, err = h.search.Query(r.Context(), q, perPage, (page-1)*perPage, showMemos)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	}
	totalPages := max(1, (total+perPage-1)/perPage)
	var prevURL, nextURL string
	if page > 1 {
		prevURL = "/search?q=" + template.URLQueryEscaper(q) + "&page=" + strconv.Itoa(page-1)
	}
	if page < totalPages {
		nextURL = "/search?q=" + template.URLQueryEscaper(q) + "&page=" + strconv.Itoa(page+1)
	}

	var buf bytes.Buffer
	_ = searchPageTmpl.Execute(&buf, map[string]any{
		"Query":      q,
		"Hits":       hits,
		"Total":      total,
		"Page":       page,
		"TotalPages": totalPages,
		"PrevURL":    prevURL,
		"NextURL":    nextURL,
		"ShowMemos":  showMemos,
	})

	h.renderPublicPage(w, r, pageShellData{
		Title:    "搜索 - " + settings.SiteTitle,
		Settings: settings,
		BodyHTML: template.HTML(buf.String()),
		FeedURL:  h.cfg.SiteURL + "/rss.xml",
	})
}
