package web

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/evan-1777/wolves_blog/internal/content"
	"github.com/evan-1777/wolves_blog/internal/media"
	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
)

type exportSnapshot struct {
	Settings SiteSettings
	Media    []media.Item
	Posts    []posts.Post
	Memos    []portal.Memo
	Pages    []portal.Page
	Projects []portal.Project
	Cards    []portal.HomeCard
}

type verifiedMediaFile struct {
	Item       media.Item
	ExportName string
	File       *os.File
}

func (h *Handler) handleAdminExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	h.media.DeleteRLock()
	defer h.media.DeleteRUnlock()

	snap, err := h.collectExportSnapshot(r)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "读取导出快照失败")
		return
	}

	// Pre-flight check all DB-tracked media files BEFORE sending HTTP 200 headers.
	verified := make([]verifiedMediaFile, 0, len(snap.Media))
	closeVerified := func() {
		for _, v := range verified {
			_ = v.File.Close()
		}
	}
	for _, m := range snap.Media {
		f, openErr := os.Open(h.media.FilePath(m))
		if openErr != nil {
			closeVerified()
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("媒体文件缺失或不可读，中止导出: %s", m.OriginalName))
			return
		}
		info, statErr := f.Stat()
		if statErr != nil || info.IsDir() {
			_ = f.Close()
			closeVerified()
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("媒体文件状态异常，中止导出: %s", m.OriginalName))
			return
		}
		verified = append(verified, verifiedMediaFile{
			Item:       m,
			ExportName: content.ExportMediaFilename(m.ID, m.OriginalName),
			File:       f,
		})
	}
	defer closeVerified()

	maps := content.ExportMaps{
		MediaFiles: make(map[int64]string, len(verified)),
		PostFiles:  make(map[string]string, len(snap.Posts)),
		PageFiles:  make(map[string]string, len(snap.Pages)),
	}
	for _, vf := range verified {
		maps.MediaFiles[vf.Item.ID] = vf.ExportName
	}
	for _, p := range snap.Posts {
		maps.PostFiles[p.Slug] = fmt.Sprintf("%d-%s.md", p.ID, p.Slug)
	}
	for _, pg := range snap.Pages {
		maps.PageFiles[pg.Slug] = fmt.Sprintf("%d-%s.md", pg.ID, pg.Slug)
	}

	nowStr := h.auth.Now().In(h.cfg.SiteLoc).Format("20060102-150405")
	setNoStore(w)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="wolves-export-%s.zip"`, nowStr))
	w.WriteHeader(http.StatusOK)

	zw := zip.NewWriter(w)
	defer func() { _ = zw.Close() }()

	// 1. Media files (exact verified handles).
	for _, vf := range verified {
		entry, err := zw.Create("media/" + vf.ExportName)
		if err != nil {
			return
		}
		if _, err := io.Copy(entry, vf.File); err != nil {
			return
		}
		_ = vf.File.Close()
	}

	// 2. Posts (all 4 states, rewritten relative paths & cover).
	for _, p := range snap.Posts {
		fm := map[string]any{
			"id":         p.ID,
			"slug":       p.Slug,
			"title":      p.Title,
			"visibility": p.Visibility,
			"createdAt":  p.CreatedAt,
			"updatedAt":  p.UpdatedAt,
		}
		if p.Summary != "" {
			fm["summary"] = p.Summary
		}
		if p.PublishedAt != nil {
			fm["publishedAt"] = *p.PublishedAt
		}
		if p.CategoryName != "" {
			fm["category"] = p.CategoryName
		}
		if len(p.Tags) > 0 {
			names := make([]string, len(p.Tags))
			for i, tg := range p.Tags {
				names[i] = tg.Name
			}
			fm["tags"] = names
		}
		if p.CoverMediaID != nil {
			if name, ok := maps.MediaFiles[*p.CoverMediaID]; ok {
				fm["cover"] = "../media/" + url.PathEscape(name)
			}
		}
		rewritten := content.RewriteMarkdownForExport(p.BodyMD, "posts", maps)
		if err := writeFrontmatterZipFile(zw, "posts/"+maps.PostFiles[p.Slug], fm, rewritten); err != nil {
			return
		}
	}

	// 3. Memos.
	for _, m := range snap.Memos {
		fm := map[string]any{
			"id":        m.ID,
			"isPublic":  m.IsPublic,
			"createdAt": m.CreatedAt,
		}
		if m.LinkURL != "" {
			fm["linkUrl"] = m.LinkURL
		}
		rewritten := content.RewriteMarkdownForExport(m.BodyMD, "memos", maps)
		if err := writeFrontmatterZipFile(zw, fmt.Sprintf("memos/%d.md", m.ID), fm, rewritten); err != nil {
			return
		}
	}

	// 4. Independent pages.
	for _, pg := range snap.Pages {
		fm := map[string]any{
			"id":        pg.ID,
			"slug":      pg.Slug,
			"title":     pg.Title,
			"isPublic":  pg.IsPublic,
			"showInNav": pg.ShowInNav,
			"sortOrder": pg.SortOrder,
		}
		rewritten := content.RewriteMarkdownForExport(pg.BodyMD, "pages", maps)
		if err := writeFrontmatterZipFile(zw, "pages/"+maps.PageFiles[pg.Slug], fm, rewritten); err != nil {
			return
		}
	}

	// 5. Portal metadata & manifest (strictly zero credentials/sessions/hashes).
	_ = writeJSONZipFile(zw, "portal/projects.json", snap.Projects)
	_ = writeJSONZipFile(zw, "portal/cards.json", snap.Cards)
	_ = writeJSONZipFile(zw, "portal/settings.json", snap.Settings)
	_ = writeJSONZipFile(zw, "manifest.json", map[string]any{
		"exportedAt": h.auth.Now().Format(time.RFC3339),
		"media":      snap.Media,
	})
}

func (h *Handler) collectExportSnapshot(r *http.Request) (exportSnapshot, error) {
	ctx := r.Context()
	var snap exportSnapshot
	err := h.store.ReadTx(ctx, func(tx *sql.Tx) error {
		// Settings
		var isOpen int
		var codeWrap int
		var showMemos int
		if err := tx.QueryRowContext(ctx, `
			SELECT is_open, site_title, site_subtitle, maintenance_title, maintenance_note, maintenance_contact,
			       code_wrap, page_scale, show_memos, updated_at
			FROM site_settings WHERE id = 1
		`).Scan(
			&isOpen, &snap.Settings.SiteTitle, &snap.Settings.SiteSubtitle,
			&snap.Settings.MaintenanceTitle, &snap.Settings.MaintenanceNote,
			&snap.Settings.MaintenanceContact, &codeWrap, &snap.Settings.PageScale, &showMemos, &snap.Settings.UpdatedAt,
		); err != nil {
			return err
		}
		snap.Settings.IsOpen = isOpen != 0
		snap.Settings.CodeWrap = codeWrap != 0
		snap.Settings.ShowMemos = showMemos != 0

		// Media
		mRows, err := tx.QueryContext(ctx, `SELECT id, original_name, stored_name, mime_type, kind, size_bytes, sha256, created_at FROM media ORDER BY id ASC`)
		if err != nil {
			return err
		}
		for mRows.Next() {
			var it media.Item
			if err := mRows.Scan(&it.ID, &it.OriginalName, &it.StoredName, &it.MimeType, &it.Kind, &it.SizeBytes, &it.SHA256, &it.CreatedAt); err != nil {
				_ = mRows.Close()
				return err
			}
			it.URL = fmt.Sprintf("/media/%d", it.ID)
			snap.Media = append(snap.Media, it)
		}
		_ = mRows.Close()

		// Posts + tags
		pRows, err := tx.QueryContext(ctx, `
			SELECT p.id, p.user_id, p.slug, p.title, p.summary, p.cover_media_id, p.body_md,
			       p.category_id, COALESCE(c.name, ''), p.visibility, p.published_at,
			       p.revision, p.view_count, p.created_at, p.updated_at
			FROM posts p LEFT JOIN categories c ON c.id = p.category_id ORDER BY p.id ASC
		`)
		if err != nil {
			return err
		}
		for pRows.Next() {
			var p posts.Post
			var catID, covID sql.NullInt64
			var pubAt sql.NullString
			if err := pRows.Scan(
				&p.ID, &p.UserID, &p.Slug, &p.Title, &p.Summary, &covID, &p.BodyMD,
				&catID, &p.CategoryName, &p.Visibility, &pubAt,
				&p.Revision, &p.ViewCount, &p.CreatedAt, &p.UpdatedAt,
			); err != nil {
				_ = pRows.Close()
				return err
			}
			if covID.Valid {
				v := covID.Int64
				p.CoverMediaID = &v
			}
			if pubAt.Valid {
				v := pubAt.String
				p.PublishedAt = &v
			}
			snap.Posts = append(snap.Posts, p)
		}
		_ = pRows.Close()

		tRows, err := tx.QueryContext(ctx, `
			SELECT pt.post_id, t.id, t.slug, t.name FROM post_tags pt JOIN tags t ON t.id = pt.tag_id ORDER BY t.name
		`)
		if err != nil {
			return err
		}
		tagMap := make(map[int64][]posts.Tag)
		for tRows.Next() {
			var pid int64
			var tg posts.Tag
			if err := tRows.Scan(&pid, &tg.ID, &tg.Slug, &tg.Name); err != nil {
				_ = tRows.Close()
				return err
			}
			tagMap[pid] = append(tagMap[pid], tg)
		}
		_ = tRows.Close()
		for i := range snap.Posts {
			snap.Posts[i].Tags = tagMap[snap.Posts[i].ID]
		}

		// Memos
		memoRows, err := tx.QueryContext(ctx, `SELECT id, user_id, body_md, link_url, is_public, created_at, updated_at FROM memos ORDER BY id ASC`)
		if err != nil {
			return err
		}
		for memoRows.Next() {
			var m portal.Memo
			var pub int
			if err := memoRows.Scan(&m.ID, &m.UserID, &m.BodyMD, &m.LinkURL, &pub, &m.CreatedAt, &m.UpdatedAt); err != nil {
				_ = memoRows.Close()
				return err
			}
			m.IsPublic = pub != 0
			snap.Memos = append(snap.Memos, m)
		}
		_ = memoRows.Close()

		// Pages
		pgRows, err := tx.QueryContext(ctx, `SELECT id, user_id, slug, title, body_md, is_public, show_in_nav, sort_order, created_at, updated_at FROM pages ORDER BY id ASC`)
		if err != nil {
			return err
		}
		for pgRows.Next() {
			var pg portal.Page
			var pub, nav int
			if err := pgRows.Scan(&pg.ID, &pg.UserID, &pg.Slug, &pg.Title, &pg.BodyMD, &pub, &nav, &pg.SortOrder, &pg.CreatedAt, &pg.UpdatedAt); err != nil {
				_ = pgRows.Close()
				return err
			}
			pg.IsPublic = pub != 0
			pg.ShowInNav = nav != 0
			snap.Pages = append(snap.Pages, pg)
		}
		_ = pgRows.Close()

		// Projects
		projRows, err := tx.QueryContext(ctx, `SELECT id, user_id, name, description, url, icon_media_id, is_public, sort_order, created_at, updated_at FROM projects ORDER BY sort_order ASC, id ASC`)
		if err != nil {
			return err
		}
		for projRows.Next() {
			var pr portal.Project
			var iconID sql.NullInt64
			var pub int
			if err := projRows.Scan(&pr.ID, &pr.UserID, &pr.Name, &pr.Description, &pr.URL, &iconID, &pub, &pr.SortOrder, &pr.CreatedAt, &pr.UpdatedAt); err != nil {
				_ = projRows.Close()
				return err
			}
			if iconID.Valid {
				v := iconID.Int64
				pr.IconMediaID = &v
			}
			pr.IsPublic = pub != 0
			snap.Projects = append(snap.Projects, pr)
		}
		_ = projRows.Close()

		// Home cards
		cRows, err := tx.QueryContext(ctx, `SELECT id, kind, title, visible, sort_order, config_json, created_at, updated_at FROM home_cards ORDER BY sort_order ASC, id ASC`)
		if err != nil {
			return err
		}
		for cRows.Next() {
			var c portal.HomeCard
			var vis int
			var cfgStr string
			if err := cRows.Scan(&c.ID, &c.Kind, &c.Title, &vis, &c.SortOrder, &cfgStr, &c.CreatedAt, &c.UpdatedAt); err != nil {
				_ = cRows.Close()
				return err
			}
			c.Visible = vis != 0
			c.Config = map[string]any{}
			_ = json.Unmarshal([]byte(cfgStr), &c.Config)
			snap.Cards = append(snap.Cards, c)
		}
		_ = cRows.Close()
		return nil
	})
	return snap, err
}

func writeFrontmatterZipFile(zw *zip.Writer, path string, fm map[string]any, body string) error {
	yamlBytes, err := yaml.Marshal(fm)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(yamlBytes)
	buf.WriteString("---\n\n")
	buf.WriteString(body)
	w, err := zw.Create(path)
	if err != nil {
		return err
	}
	_, err = w.Write(buf.Bytes())
	return err
}

func writeJSONZipFile(zw *zip.Writer, path string, val any) error {
	data, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return err
	}
	w, err := zw.Create(path)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
