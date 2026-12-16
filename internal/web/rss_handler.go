package web

import (
	"encoding/xml"
	"net/http"
	"time"

	"github.com/evan-1777/wolves_blog/internal/posts"
)

type rssEnvelope struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Language    string    `xml:"language"`
	Items       []rssItem `xml:"item"`
}

type rssGUID struct {
	IsPermaLink bool   `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

type rssItem struct {
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	GUID        rssGUID `xml:"guid"`
	PubDate     string  `xml:"pubDate"`
	Description string  `xml:"description"`
}

func (h *Handler) serveRSS(w http.ResponseWriter, r *http.Request, settings SiteSettings) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, _, err := h.posts.ListPublic(r.Context(), posts.ListFilter{Limit: 20})
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	rssItems := make([]rssItem, 0, len(items))
	for _, p := range items {
		link := h.cfg.SiteURL + "/posts/" + p.Slug
		tsStr := p.CreatedAt
		if p.PublishedAt != nil && *p.PublishedAt != "" {
			tsStr = *p.PublishedAt
		}
		pubTime, err := time.Parse(time.RFC3339, tsStr)
		if err != nil {
			pubTime = h.auth.Now()
		}
		rssItems = append(rssItems, rssItem{
			Title:       p.Title,
			Link:        link,
			GUID:        rssGUID{IsPermaLink: true, Value: link},
			PubDate:     pubTime.In(h.cfg.SiteLoc).Format(time.RFC1123Z),
			Description: p.AutoSummary,
		})
	}

	doc := rssEnvelope{
		Version: "2.0",
		Channel: rssChannel{
			Title:       settings.SiteTitle,
			Link:        h.cfg.SiteURL + "/",
			Description: settings.SiteSubtitle,
			Language:    "zh-CN",
			Items:       rssItems,
		},
	}

	setNoStore(w)
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(doc)
}
