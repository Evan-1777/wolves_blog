package web

import (
	"html/template"

	"github.com/evan-1777/wolves_blog/internal/content"
	"github.com/evan-1777/wolves_blog/internal/posts"
)

type postSummaryView struct {
	posts.Post
	DateLabel string
}

type catalogEntryView struct {
	Title     string
	URL       string
	DateLabel string
	DateTime  string
	Private   bool
}

type catalogYearView struct {
	Year    string
	Entries []catalogEntryView
}

type blogListViewData struct {
	Heading     string
	ActiveLabel string
	Years       []catalogYearView
	Categories  []posts.Category
	Tags        []posts.Tag
	CatSlug     string
	TagSlug     string
	Total       int
	Page        int
	TotalPages  int
	PrevURL     string
	NextURL     string
	Bookplate   template.HTML
}

type postDetailViewData struct {
	Post       posts.Post
	DateLabel  string
	HTML       template.HTML
	Artwork    template.HTML
	TOC        []content.TOCItem
	TrackViews bool
}

const bookplateSVG = template.HTML(`<svg class="bookplate" viewBox="0 0 256 112" fill="currentColor" aria-hidden="true">
  <defs>
    <path id="fir" d="M0 0 2 8 1 7 4 13 2 12 5 18 2 17 7 23 3 22 8 29 3 27 9 34 1 32 1 37 -1 37 -1 32 -8 34 -4 29 -7 30 -2 23 -6 25 -2 18 -5 20 -2 13 -4 14 -1 7 -2 9Z"/>
  </defs>
  <circle cx="150" cy="34" r="25" fill="var(--clay)"/>
  <path d="M49 49h41m-26-6h35m54-22h39m-15-6h25m-37 12h15M7 95h234M34 99h49m78 0h60m-113 5h29" opacity=".55" stroke="currentColor" stroke-width=".8"/>
  <path d="M65 26q5-1 9 3 2-6 11-8-8 5-10 11zm20 7q4 0 6 2 2-4 8-4-6 3-7 7zM49 37q4-1 6 2 1-3 6-4l-6 6z"/>
  <path d="m62 72 36-25 5 2 15-17 13 14 6-2 13 11 17-9 28 28Z" stroke="currentColor" fill="var(--color-canvas)"/>
  <path d="m118 32-6 16 7-7-2 8 5-5 15 19-9-17 3 1-3-5zm-20 15-2 8 7-6-4 8 13-17zm39-3 5 11 8 1-7-6zm30 2-8 10 9-5 6 3z"/>
  <g stroke="currentColor" stroke-width=".8" opacity=".82">
      <path d="M84 67l10 -10"/>
      <path d="M87 66l11 -11"/>
      <path d="M90 65l12 -12"/>
      <path d="M93 64l13 -13"/>
      <path d="M96 63l14 -14"/>
      <path d="M99 67l15 -15"/>
      <path d="M102 66l16 -16"/>
      <path d="M105 65l10 -17"/>
      <path d="M108 64l11 -10"/>
      <path d="M111 63l12 -11"/>
      <path d="M114 67l13 -12"/>
      <path d="M117 66l14 -13"/>
      <path d="M120 65l15 -14"/>
      <path d="M123 64l16 -15"/>
      <path d="M126 63l10 -16"/>
      <path d="M129 67l11 -17"/>
  </g>
  <use href="#fir" transform="translate(69 45) scale(.68)"/>
  <use href="#fir" transform="translate(55 35) scale(.95)"/>
  <use href="#fir" transform="translate(43 51) scale(.6)"/>
  <use href="#fir" transform="translate(175 33) scale(.92)"/>
  <use href="#fir" transform="translate(190 18) scale(1.36)"/>
  <use href="#fir" transform="translate(205 39) scale(.9)"/>
  <use href="#fir" transform="translate(216 50) scale(.63)"/>
  <path d="M10 90 32 70h189l24 20-8 3q-57-4-99 2-10 10-21 0-49-6-102-2Z"/>
  <g stroke="currentColor" stroke-linejoin="round" fill="var(--color-canvas)">
    <path d="M16 89 34 63q57-10 94 9 36-18 94-9l17 26q-60-5-103 4-9 9-17 0-43-9-103-4Z"/>
    <path d="M22 83 40 57q42-7 88 15 42-21 87-15l18 26q-57-6-105 10-50-16-106-10Z"/>
    <path d="M128 72v21M34 73q40-8 88 14m13 0q42-19 84-14M21 86q56-5 98 6m116-6q-56-5-98 6" fill="none"/>
    <path d="M50 61q38-1 66 12m-69-9q43-2 72 13m-77-9q40-3 68 11m43-10q23-10 52-8m-62 14q39-14 66-11m-70 15q43-16 74-11" opacity=".75" fill="none"/>
  </g>
  <path d="M156 81q12-4 19-4l12 29-10-4-7 7Z" fill="var(--clay)"/>
</svg>`)

var (
	blogListTmpl = template.Must(template.New("blogList").Parse(`<section class="wrap">
  <div class="catalog">
    <header class="catalog-head">
      <div class="catalog-title">
        <h1>文章目录</h1>
        <span role="status">{{.Total}} 篇</span>
        {{if or .CatSlug .TagSlug}}<a class="catalog-reset" href="/blog">全部文章</a>{{end}}
      </div>
      {{.Bookplate}}
    </header>
    <div class="directory-tools">
      <nav class="sections" aria-label="文章分类">
        <a href="/blog"{{if and (not .CatSlug) (not .TagSlug)}} class="active" aria-current="page"{{end}}>全部</a>
        {{range .Categories}}
        <a href="/categories/{{.Slug}}"{{if eq $.CatSlug .Slug}} class="active" aria-current="page"{{end}}>{{.Name}}<span class="tax-count">{{.Count}}</span></a>
        {{end}}
      </nav>
      <details class="tag-drawer"{{if .TagSlug}} open{{end}}>
        <summary class="tag-toggle"{{if .TagSlug}} data-selected="true"{{end}} aria-label="{{if .TagSlug}}{{.ActiveLabel}}{{else}}标签{{end}}">
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m12 2H2v10l9.29 9.29a1 1 0 0 0 1.42 0l8.58-8.58a1 1 0 0 0 0-1.42Z"/><circle cx="7" cy="7" r="1.5"/></svg>
          <span>{{if .TagSlug}}{{.ActiveLabel}}{{else}}标签{{end}}</span>
        </summary>
        {{if .Tags}}
        <div class="catalog-tags" id="catalog-tags">
          {{range .Tags}}
          <a href="/tags/{{.Slug}}"{{if eq $.TagSlug .Slug}} class="active" aria-current="page"{{end}}>#{{.Name}}<span class="tax-count">{{.Count}}</span></a>
          {{end}}
        </div>
        {{end}}
      </details>
    </div>
    {{if .Years}}
    {{range .Years}}
    <section class="volume">
      <h2>{{.Year}}</h2>
      <ul>
        {{range .Entries}}
        <li>
          <a href="{{.URL}}">
            <span class="leader"><span>{{.Title}}{{if .Private}}<svg class="lock" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" role="img" aria-label="私密"><rect width="18" height="11" x="3" y="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>{{end}}</span></span>
            <time datetime="{{.DateTime}}">{{.DateLabel}}</time>
          </a>
        </li>
        {{end}}
      </ul>
    </section>
    {{end}}
    {{else}}
    <div class="empty"><p>暂无公开文章。</p></div>
    {{end}}
    {{if gt .TotalPages 1}}
    <nav class="catalog-pager row" aria-label="分页导航">
      {{if .PrevURL}}<a class="secondary" href="{{.PrevURL}}">上一页</a>{{else}}<span></span>{{end}}
      <small>第 {{.Page}} / {{.TotalPages}} 页</small>
      {{if .NextURL}}<a class="secondary" href="{{.NextURL}}">下一页</a>{{else}}<span></span>{{end}}
    </nav>
    {{end}}
  </div>
</section>`))

	postChallengeTmpl = template.Must(template.New("challenge").Parse(`<section class="gate">
  <h1>受保护文章</h1>
  <form method="POST" action="{{.Action}}" class="stack">
    <label>访问口令
      <input name="password" type="password" required autocomplete="off" autofocus>
    </label>
    {{if .ErrorMsg}}<p role="alert">{{.ErrorMsg}}</p>{{end}}
    <button type="submit" class="primary">解锁阅读</button>
  </form>
</section>`))

	postDetailTmpl = template.Must(template.New("postDetail").Parse(`<div class="wrap {{if .TOC}}reading{{else}}page article-page{{end}}">
  {{if .TOC}}
  <aside class="rail" aria-label="文章目录">
    <strong class="wide">文章目录</strong>
    <button type="button" class="secondary mobile" data-toc-toggle aria-expanded="false">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M4 6h16M4 12h16M4 18h16"/></svg>
      目录
    </button>
    <nav data-toc-nav>
      {{range .TOC}}
      <a href="#{{.ID}}" data-toc-id="{{.ID}}" {{if eq .Level 3}}style="padding-left:14px"{{end}}>{{.Text}}</a>
      {{end}}
    </nav>
  </aside>
  {{end}}
  <article {{if .TrackViews}}data-post-view-id="{{.Post.ID}}"{{end}}>
    {{if ne .Post.Visibility "public"}}<p class="badge-row"><span class="badge private">{{if eq .Post.Visibility "private"}}私密{{else if eq .Post.Visibility "draft"}}草稿{{else if eq .Post.Visibility "password"}}口令保护{{else}}非公开{{end}}</span></p>{{end}}
    <header class="opening{{if not .Post.CoverURL}} has-art{{end}}">
      <div class="opening-copy">
        {{if .Post.CategoryName}}<a class="rubric" href="/categories/{{.Post.CategorySlug}}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" aria-hidden="true"><path d="M12 3v18M4.2 7.5l15.6 9M19.8 7.5l-15.6 9"/></svg>{{.Post.CategoryName}}</a>{{end}}
        <h1>{{.Post.Title}}</h1>
        <div class="meta">
          <time>{{.DateLabel}}</time>
          <i></i><span data-view-count>{{.Post.ViewCount}}</span> 阅读
        </div>
      </div>
      {{if not .Post.CoverURL}}<span class="opening-art">{{.Artwork}}</span>{{end}}
    </header>
    {{if .Post.CoverURL}}<img class="cover" src="{{.Post.CoverURL}}" alt="{{.Post.Title}}">{{end}}
    <div class="prose">
      {{.HTML}}
    </div>
    {{if .Post.Tags}}
    <div class="tags" aria-label="文章标签">
      {{range .Post.Tags}}
      <a href="/tags/{{.Slug}}">#{{.Name}}</a>
      {{end}}
    </div>
    {{end}}
  </article>
</div>`))
)
