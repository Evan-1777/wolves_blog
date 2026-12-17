package web

import (
	"html/template"
	"io"

	"github.com/evan-1777/wolves_blog/internal/portal"
)

const brandPath = "M1 5 9 3l5 17L21 2l6 1 3 17L38 2l5 3-13 26h-6l-3-16-6 16-6 1z"
const faviconLink = `<link rel="icon" type="image/svg+xml" href="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 44 34'%3E%3Cpath fill='%23cd6944' d='` + brandPath + `'/%3E%3C/svg%3E">`
const brandMarkSVG = `<svg width="37" height="32" viewBox="0 0 43 34" fill="currentColor" aria-hidden="true"><path d="` + brandPath + `"/></svg>`

const themeInitScript = `<script>(function(){try{var s=localStorage.getItem("wolves.theme");var d=s?s==="dark":window.matchMedia("(prefers-color-scheme: dark)").matches;if(d){document.documentElement.classList.add("dark");document.documentElement.style.colorScheme="dark";}}catch(_){}})();</script>`

const sunSVG = `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>`
const moonSVG = `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>`
const searchSVG = `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`
const menuSVG = `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="4" x2="20" y1="12" y2="12"/><line x1="4" x2="20" y1="6" y2="6"/><line x1="4" x2="20" y1="18" y2="18"/></svg>`

type pageShellData struct {
	Title       string
	Description string
	ActiveNav   string
	Settings    SiteSettings
	ShowMemos   bool
	BodyHTML    template.HTML
	FeedURL     string
	NavPages    []portal.Page
	PublicJS    string
	PublicCSS   []string
}

type maintenancePageData struct {
	Settings  SiteSettings
	PublicJS  string
	PublicCSS []string
}

type loginPageData struct {
	Title     string
	Action    string
	Username  string
	ErrorMsg  string
	PublicJS  string
	PublicCSS []string
}

type adminShellData struct {
	SiteTitle string
	LoginPath string
	CSRFToken string
	EntryJS   string
	EntryCSS  []string
}

var (
	publicShellTmpl = template.Must(template.New("publicShell").Parse(`<!DOCTYPE html>
<html lang="zh-CN" data-wrap="{{if .Settings.CodeWrap}}true{{else}}false{{end}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
{{if .Description}}<meta name="description" content="{{.Description}}">{{end}}
{{if .FeedURL}}<link rel="alternate" type="application/rss+xml" title="{{.Settings.SiteTitle}}" href="{{.FeedURL}}">{{end}}
` + faviconLink + themeInitScript + `
{{range .PublicCSS}}<link rel="stylesheet" href="/assets/public/{{.}}">
{{end}}</head>
<body style="zoom: {{.Settings.PageZoom}}">
<header class="wrap mast">
  <a href="/" class="brand" aria-label="{{.Settings.SiteTitle}} 首页">` + brandMarkSVG + `<span>{{.Settings.SiteTitle}}</span></a>
  <nav data-site-nav aria-label="主导航">
    <a href="/" {{if eq .ActiveNav "home"}}class="current"{{end}}>首页</a>
    <a href="/blog" {{if eq .ActiveNav "blog"}}class="current"{{end}}>博客</a>
    {{if .ShowMemos}}<a href="/memos" {{if eq .ActiveNav "memos"}}class="current"{{end}}>短记</a>{{end}}
    <a href="/projects" {{if eq .ActiveNav "projects"}}class="current"{{end}}>作品</a>
    {{range .NavPages}}
    <a href="/pages/{{.Slug}}" {{if eq $.ActiveNav (printf "page:%s" .Slug)}}class="current"{{end}}>{{.Title}}</a>
    {{end}}
  </nav>
  <div class="inline">
    <a href="/search" class="ico" aria-label="搜索" title="搜索 (Ctrl+K)">` + searchSVG + `</a>
    <button type="button" class="ico" data-theme-toggle aria-label="切换主题"><span data-icon="sun" hidden>` + sunSVG + `</span><span data-icon="moon">` + moonSVG + `</span></button>
    <button type="button" class="ico mobile" data-menu-toggle aria-label="打开导航" aria-expanded="false">` + menuSVG + `</button>
  </div>
</header>
<main id="app-content">
{{.BodyHTML}}
</main>
<footer class="wrap row">
  <small>{{.Settings.SiteTitle}} · 个人门户与长文记录</small>
  <div class="inline">
    <a href="/rss.xml">RSS</a>
  </div>
</footer>
{{if .PublicJS}}<script type="module" src="/assets/public/{{.PublicJS}}"></script>{{end}}
</body>
</html>`))

	maintenanceTmpl = template.Must(template.New("maintenance").Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Settings.MaintenanceTitle}} - {{.Settings.SiteTitle}}</title>
` + faviconLink + themeInitScript + `
{{range .PublicCSS}}<link rel="stylesheet" href="/assets/public/{{.}}">
{{end}}</head>
<body>
<main id="app-content" class="gate">
  <span class="brand" aria-hidden="true">` + brandMarkSVG + `<span>{{.Settings.SiteTitle}}</span></span>
  <h1>{{.Settings.MaintenanceTitle}}</h1>
  <p>{{.Settings.MaintenanceNote}}</p>
  {{if .Settings.MaintenanceContact}}<a href="{{.Settings.MaintenanceContact}}" rel="noopener noreferrer">联系站长</a>{{end}}
</main>
{{if .PublicJS}}<script type="module" src="/assets/public/{{.PublicJS}}"></script>{{end}}
</body>
</html>`))

	loginTmpl = template.Must(template.New("login").Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>站长登录 - {{.Title}}</title>
` + faviconLink + themeInitScript + `
{{range .PublicCSS}}<link rel="stylesheet" href="/assets/public/{{.}}">
{{end}}</head>
<body>
<main id="app-content" class="gate">
  <div class="row" style="width:100%">
    <span class="brand">` + brandMarkSVG + `<span>{{.Title}}</span></span>
    <button type="button" class="ico" data-theme-toggle aria-label="切换主题"><span data-icon="sun" hidden>` + sunSVG + `</span><span data-icon="moon">` + moonSVG + `</span></button>
  </div>
  <h1>站长验证</h1>
  <form method="POST" action="{{.Action}}" class="stack">
    <label>账号
      <input name="username" type="text" required autocomplete="username" value="{{.Username}}">
    </label>
    <label>口令
      <input name="password" type="password" required autocomplete="current-password">
    </label>
    {{if .ErrorMsg}}<p role="alert">{{.ErrorMsg}}</p>{{end}}
    <button type="submit" class="primary">登录工作台</button>
  </form>
</main>
{{if .PublicJS}}<script type="module" src="/assets/public/{{.PublicJS}}"></script>{{end}}
</body>
</html>`))

	adminShellTmpl = template.Must(template.New("adminShell").Parse(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>工作台 - {{.SiteTitle}}</title>
<meta name="csrf-token" content="{{.CSRFToken}}">
<meta name="admin-base" content="{{.LoginPath}}">
` + faviconLink + themeInitScript + `
{{range .EntryCSS}}<link rel="stylesheet" href="{{$.LoginPath}}/{{.}}">
{{end}}
</head>
<body>
<div id="root"></div>
<script type="module" src="{{.LoginPath}}/{{.EntryJS}}"></script>
</body>
</html>`))
)

func renderPublicShell(w io.Writer, d pageShellData) error {
	return publicShellTmpl.Execute(w, d)
}

func renderMaintenance(w io.Writer, d maintenancePageData) error {
	return maintenanceTmpl.Execute(w, d)
}

func renderLogin(w io.Writer, d loginPageData) error {
	return loginTmpl.Execute(w, d)
}

func renderAdminShell(w io.Writer, d adminShellData) error {
	return adminShellTmpl.Execute(w, d)
}
