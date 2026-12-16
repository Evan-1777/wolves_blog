package web

import (
	"html/template"
	"time"

	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
)

type memoView struct {
	portal.Memo
	DateLabel string
	BodyHTML  template.HTML
}

type bentoCardView struct {
	portal.HomeCard
	ProfileName string
	ProfileBio  string
	AvatarURL   string
	PostsMode   string
	Featured    *postSummaryView
	LatestPosts []postSummaryView
	Tags        []posts.Tag
	Memos       []memoView
	Projects    []portal.Project
	CustomHTML  template.HTML
	MediaURL    string
	Stats       portal.SiteStats
	ShowPosts   bool
	ShowMemos   bool
	ShowTags    bool
	ShowViews   bool
}

func formatRFC3339Date(raw string, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

var (
	memosTmpl = template.Must(template.New("memos").Parse(`<section class="wrap page">
  <h1>随手记</h1>
  {{if .Memos}}
  <div class="panel">
    {{range .Memos}}
    <div class="memo">
      <time>{{.DateLabel}}</time>
      {{if .BodyHTML}}<div class="prose" style="font-size:16px;line-height:1.8">{{.BodyHTML}}</div>{{end}}
      {{if .LinkURL}}<p style="margin:6px 0 0"><a href="{{.LinkURL}}" target="_blank" rel="noopener noreferrer">{{.LinkURL}}</a></p>{{end}}
    </div>
    {{end}}
  </div>
  {{else}}
  <div class="empty"><p>暂无公开短记。</p></div>
  {{end}}
  {{if gt .TotalPages 1}}
  <nav class="row" aria-label="分页导航">
    {{if .PrevURL}}<a class="secondary" href="{{.PrevURL}}">上一页</a>{{else}}<span></span>{{end}}
    <small>第 {{.Page}} / {{.TotalPages}} 页</small>
    {{if .NextURL}}<a class="secondary" href="{{.NextURL}}">下一页</a>{{else}}<span></span>{{end}}
  </nav>
  {{end}}
</section>`))

	customPageTmpl = template.Must(template.New("customPage").Parse(`<section class="wrap page">
  <h1>{{.Page.Title}}</h1>
  <div class="prose">{{.BodyHTML}}</div>
</section>`))

	projectsTmpl = template.Must(template.New("projects").Parse(`<section class="wrap page">
  <h1>作品与工具</h1>
  {{if .Projects}}
  <div class="panel">
    {{range .Projects}}
    <div class="project">
      {{if .IconURL}}<img src="{{.IconURL}}" alt="{{.Name}}" style="width:44px;height:44px;border-radius:10px;object-fit:cover;flex:none">{{end}}
      <div>
        <h3>{{.Name}}</h3>
        {{if .Description}}<p style="margin:0;color:var(--color-ink-muted);font-size:15px">{{.Description}}</p>{{end}}
      </div>
      {{if .URL}}<a class="secondary" href="{{.URL}}" target="_blank" rel="noopener noreferrer">访问</a>{{end}}
    </div>
    {{end}}
  </div>
  {{else}}
  <div class="empty"><p>暂无公开项目。</p></div>
  {{end}}
</section>`))

	bentoHomeTmpl = template.Must(template.New("bentoHome").Parse(`<section class="wrap" style="padding-bottom:48px">
  {{if .Cards}}
  <div class="bento">
    {{range .Cards}}
      {{if and (eq .Kind "posts") (eq .PostsMode "featured")}}
        {{if .Featured}}
        <a href="/posts/{{.Featured.Slug}}" class="feature{{if not .Featured.CoverURL}} alternate has-art{{end}}">
          {{if .Featured.CoverURL}}<img src="{{.Featured.CoverURL}}" alt="{{.Featured.Title}}">{{end}}
          <span class="flag">{{.Title}}</span>
          <div class="featureCopy">
            <h1>{{.Featured.Title}}</h1>
            <div class="meta">
              <time>{{.Featured.DateLabel}}</time>
              {{if .Featured.CategoryName}}<i></i><span>{{.Featured.CategoryName}}</span>{{end}}
            </div>
            {{if .Featured.AutoSummary}}<p class="featureSummary">{{.Featured.AutoSummary}}</p>{{end}}
          </div>
          {{if not .Featured.CoverURL}}<span class="feature-art">{{$.Landscape}}</span>{{end}}
        </a>
        {{else}}
        <div class="panel feature-empty">
          <h2>{{.Title}}</h2>
          <p class="empty" style="padding:28px 0">暂无精选公开文章。</p>
        </div>
        {{end}}
      {{else if eq .Kind "profile"}}
        <div class="panel profile">
          {{if .AvatarURL}}<img src="{{.AvatarURL}}" alt="{{.ProfileName}}">{{end}}
          <h2>{{.ProfileName}}</h2>
          {{if .ProfileBio}}<p>{{.ProfileBio}}</p>{{end}}
          <div class="row">
            <a class="secondary" href="/blog">阅读文章</a>
            <a href="/projects">作品集</a>
          </div>
        </div>
      {{else if and (eq .Kind "posts") (eq .PostsMode "latest")}}
        <div class="panel latest">
          <div class="row" style="margin-bottom:12px">
            <h2>{{.Title}}</h2>
            <a href="/blog">全部文章 →</a>
          </div>
          {{if .LatestPosts}}
            {{range .LatestPosts}}
            <a class="articleRow" href="/posts/{{.Slug}}">
              {{if .CoverURL}}<img src="{{.CoverURL}}" alt="{{.Title}}" loading="lazy">{{end}}
              <div class="entry-main">
                <div class="entry-title">
                  <h3>{{.Title}}</h3>
                  {{if ne .Visibility "public"}}<span class="badge private">私密</span>{{end}}
                </div>
                {{if .AutoSummary}}<p class="entry-summary">{{.AutoSummary}}</p>{{end}}
                <div class="meta"><time>{{.DateLabel}}</time>{{if .CategoryName}}<i></i><span>{{.CategoryName}}</span>{{end}}</div>
              </div>
            </a>
            {{end}}
          {{else}}
            <p class="empty" style="padding:24px 0">暂无公开文章。</p>
          {{end}}
          {{if .Tags}}
          <div class="tags" style="margin-top:16px">
            {{range .Tags}}<a href="/tags/{{.Slug}}">#{{.Name}}</a>{{end}}
          </div>
          {{end}}
        </div>
      {{else if eq .Kind "memos"}}
        <div class="panel">
          <div class="row" style="margin-bottom:8px">
            <h2>{{.Title}}</h2>
            <a href="/memos">更多 →</a>
          </div>
          {{if .Memos}}
            {{range .Memos}}
            <div class="memo">
              <time>{{.DateLabel}}</time>
              {{if .BodyHTML}}<div class="prose" style="font-size:15px;line-height:1.7">{{.BodyHTML}}</div>{{end}}
              {{if .LinkURL}}<a href="{{.LinkURL}}" target="_blank" rel="noopener noreferrer">{{.LinkURL}}</a>{{end}}
            </div>
            {{end}}
          {{else}}
            <p class="empty" style="padding:24px 0">暂无近期短记。</p>
          {{end}}
        </div>
      {{else if eq .Kind "projects"}}
        <div class="panel">
          <div class="row" style="margin-bottom:8px">
            <h2>{{.Title}}</h2>
            <a href="/projects">全部 →</a>
          </div>
          {{if .Projects}}
            {{range .Projects}}
            <div class="project">
              <div>
                <h3>{{.Name}}</h3>
                {{if .Description}}<small>{{.Description}}</small>{{end}}
              </div>
              {{if .URL}}<a class="secondary" href="{{.URL}}" target="_blank" rel="noopener noreferrer">打开</a>{{end}}
            </div>
            {{end}}
          {{else}}
            <p class="empty" style="padding:24px 0">暂无公开项目。</p>
          {{end}}
        </div>
      {{else if eq .Kind "custom"}}
        {{if .MediaURL}}
        <div class="photo">
          <img src="{{.MediaURL}}" alt="{{.Title}}">
          <div>
            <h2>{{.Title}}</h2>
            {{if .CustomHTML}}<div style="font-size:15px;opacity:.92">{{.CustomHTML}}</div>{{end}}
          </div>
        </div>
        {{else}}
        <div class="panel">
          <h2>{{.Title}}</h2>
          {{if .CustomHTML}}<div class="prose" style="font-size:15px;line-height:1.8">{{.CustomHTML}}</div>{{else}}<p class="empty" style="padding:24px 0">暂无内容。</p>{{end}}
        </div>
        {{end}}
      {{else if eq .Kind "stats"}}
        <div class="panel">
          <h2>{{.Title}}</h2>
          <dl>
            {{if .ShowPosts}}<div><dt>公开文章</dt><dd>{{.Stats.PostCount}}</dd></div>{{end}}
            {{if .ShowMemos}}<div><dt>随手短记</dt><dd>{{.Stats.MemoCount}}</dd></div>{{end}}
            {{if .ShowTags}}<div><dt>标签</dt><dd>{{.Stats.TagCount}}</dd></div>{{end}}
            {{if .ShowViews}}<div><dt>总阅读</dt><dd>{{.Stats.ViewCount}}</dd></div>{{end}}
          </dl>
        </div>
      {{end}}
    {{end}}
  </div>
  {{else}}
  <div class="empty">
    <p>首页卡片暂未展示，可前往博客或归档浏览文章。</p>
    <p><a class="secondary" href="/blog">进入博客</a></p>
  </div>
  {{end}}
</section>`))
)
