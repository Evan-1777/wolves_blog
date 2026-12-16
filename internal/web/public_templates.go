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

type blogListViewData struct {
	Heading     string
	ActiveLabel string
	Posts       []postSummaryView
	Categories  []posts.Category
	Tags        []posts.Tag
	CatSlug     string
	TagSlug     string
	Page        int
	TotalPages  int
	PrevURL     string
	NextURL     string
}

type archiveGroupView struct {
	YearMonth string
	Posts     []postSummaryView
}

type postDetailViewData struct {
	Post       posts.Post
	DateLabel  string
	HTML       template.HTML
	Artwork    template.HTML
	TOC        []content.TOCItem
	TrackViews bool
}

var (
	blogListTmpl = template.Must(template.New("blogList").Parse(`<section class="wrap page">
  <div class="row">
    <h1>{{.Heading}}</h1>
    {{if or .CatSlug .TagSlug}}<a class="secondary" href="/blog">全部文章</a>{{end}}
  </div>
  {{if or .Categories .Tags}}
  <div class="tags" aria-label="分类与标签筛选">
    {{range .Categories}}
      <a href="/categories/{{.Slug}}" {{if eq $.CatSlug .Slug}}class="selected"{{end}}>{{.Name}} ({{.Count}})</a>
    {{end}}
    {{range .Tags}}
      <a href="/tags/{{.Slug}}" {{if eq $.TagSlug .Slug}}class="selected"{{end}}>#{{.Name}} ({{.Count}})</a>
    {{end}}
  </div>
  {{end}}
  {{if .Posts}}
  <div class="panel">
    {{range .Posts}}
    <a class="articleRow" href="/posts/{{.Slug}}">
      {{if .CoverURL}}<img src="{{.CoverURL}}" alt="{{.Title}}" loading="lazy">{{end}}
      <div class="entry-main">
        <div class="entry-title">
          <h3>{{.Title}}</h3>
          {{if ne .Visibility "public"}}<span class="badge private">私密</span>{{end}}
        </div>
        {{if .AutoSummary}}<p class="entry-summary">{{.AutoSummary}}</p>{{end}}
        <div class="meta">
          <time>{{.DateLabel}}</time>
          {{if .CategoryName}}<i></i><span>{{.CategoryName}}</span>{{end}}
          <i></i><span>{{.ViewCount}} 阅读</span>
        </div>
      </div>
    </a>
    {{end}}
  </div>
  {{else}}
  <div class="empty"><p>暂无公开文章。</p></div>
  {{end}}
  {{if gt .TotalPages 1}}
  <nav class="row" aria-label="分页导航">
    {{if .PrevURL}}<a class="secondary" href="{{.PrevURL}}">上一页</a>{{else}}<span></span>{{end}}
    <small>第 {{.Page}} / {{.TotalPages}} 页</small>
    {{if .NextURL}}<a class="secondary" href="{{.NextURL}}">下一页</a>{{else}}<span></span>{{end}}
  </nav>
  {{end}}
</section>`))

	archiveTmpl = template.Must(template.New("archive").Parse(`<section class="wrap page">
  <h1>时间归档</h1>
  {{if .Groups}}
    {{range .Groups}}
    <h2>{{.YearMonth}}</h2>
    <div class="panel">
      {{range .Posts}}
      <a class="articleRow" href="/posts/{{.Slug}}">
        <div class="row" style="width:100%">
          <h3>{{.Title}}</h3>
          <time>{{.DateLabel}}</time>
        </div>
      </a>
      {{end}}
    </div>
    {{end}}
  {{else}}
    <div class="empty"><p>暂无归档内容。</p></div>
  {{end}}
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
