package search

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/evan-1777/wolves_blog/internal/content"
	"github.com/evan-1777/wolves_blog/internal/store"
)

const (
	maxQueryRunes  = 100
	maxQueryTokens = 8
	maxPerPage     = 20
)

type Hit struct {
	DocKey     string `json:"docKey"`
	SourceType string `json:"sourceType"`
	SourceID   int64  `json:"sourceId"`
	URL        string `json:"url"`
	Title      string `json:"title"`
	Snippet    string `json:"snippet"`
	Taxonomy   string `json:"taxonomy,omitempty"`
	Date       string `json:"date"`
}

type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service {
	return &Service{store: st}
}

// EnsureBackfilled indexes existing public content if search_docs is empty and public records exist.
func (s *Service) EnsureBackfilled(ctx context.Context) error {
	var docCount int
	if err := s.store.DB().QueryRowContext(ctx, `SELECT COUNT(1) FROM search_docs`).Scan(&docCount); err != nil {
		return err
	}
	if docCount > 0 {
		return nil
	}
	var pubCount int
	if err := s.store.DB().QueryRowContext(ctx, `
		SELECT (SELECT COUNT(1) FROM posts WHERE visibility = 'public')
		     + (SELECT COUNT(1) FROM memos WHERE is_public = 1)
		     + (SELECT COUNT(1) FROM pages WHERE is_public = 1)
	`).Scan(&pubCount); err != nil {
		return err
	}
	if pubCount == 0 {
		return nil
	}
	return s.Rebuild(ctx)
}

// Rebuild wipes and re-indexes all public posts, memos, and pages transactionally.
func (s *Service) Rebuild(ctx context.Context) error {
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM search_docs`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM search_fts`); err != nil {
			return err
		}

		type srcRow struct {
			typ string
			id  int64
		}
		var rowsList []srcRow

		collect := func(srcType, query string) error {
			rows, err := tx.QueryContext(ctx, query)
			if err != nil {
				return err
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					return err
				}
				rowsList = append(rowsList, srcRow{srcType, id})
			}
			return rows.Err()
		}

		if err := collect("post", `SELECT id FROM posts WHERE visibility = 'public'`); err != nil {
			return err
		}
		if err := collect("memo", `SELECT id FROM memos WHERE is_public = 1`); err != nil {
			return err
		}
		if err := collect("page", `SELECT id FROM pages WHERE is_public = 1`); err != nil {
			return err
		}
		for _, item := range rowsList {
			if err := s.SyncDocTx(ctx, tx, item.typ, item.id); err != nil {
				return err
			}
		}
		return nil
	})
}

// SyncDocTx synchronizes one document (post, memo, or page) into search_docs and search_fts inside tx.
func (s *Service) SyncDocTx(ctx context.Context, tx *sql.Tx, sourceType string, sourceID int64) error {
	docKey := fmt.Sprintf("%s:%d", sourceType, sourceID)
	deleteDoc := func() error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM search_docs WHERE doc_key = ?`, docKey); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM search_fts WHERE doc_key = ?`, docKey)
		return err
	}

	var slugOrURL, title, bodyMD, taxonomy, sortTS string
	switch sourceType {
	case "post":
		var vis, slug, catName, createdAt string
		var pubAt sql.NullString
		err := tx.QueryRowContext(ctx, `
			SELECT p.slug, p.title, p.body_md, p.visibility, COALESCE(c.name, ''), p.published_at, p.created_at
			FROM posts p LEFT JOIN categories c ON c.id = p.category_id
			WHERE p.id = ?
		`, sourceID).Scan(&slug, &title, &bodyMD, &vis, &catName, &pubAt, &createdAt)
		if errors.Is(err, sql.ErrNoRows) || vis != "public" {
			return deleteDoc()
		}
		if err != nil {
			return err
		}
		slugOrURL = "/posts/" + slug
		sortTS = createdAt
		if pubAt.Valid && pubAt.String != "" {
			sortTS = pubAt.String
		}

		tagRows, err := tx.QueryContext(ctx, `
			SELECT t.name FROM post_tags pt JOIN tags t ON t.id = pt.tag_id WHERE pt.post_id = ? ORDER BY t.name
		`, sourceID)
		if err != nil {
			return err
		}
		var parts []string
		if catName != "" {
			parts = append(parts, catName)
		}
		for tagRows.Next() {
			var tn string
			if err := tagRows.Scan(&tn); err != nil {
				_ = tagRows.Close()
				return err
			}
			parts = append(parts, tn)
		}
		_ = tagRows.Close()
		taxonomy = strings.Join(parts, " ")

	case "memo":
		var linkURL string
		var pub int
		err := tx.QueryRowContext(ctx, `
			SELECT body_md, link_url, is_public, created_at FROM memos WHERE id = ?
		`, sourceID).Scan(&bodyMD, &linkURL, &pub, &sortTS)
		if errors.Is(err, sql.ErrNoRows) || pub == 0 {
			return deleteDoc()
		}
		if err != nil {
			return err
		}
		title = "随手记"
		if linkURL != "" {
			bodyMD = strings.TrimSpace(bodyMD + " " + linkURL)
		}
		slugOrURL = "/memos"

	case "page":
		var slug string
		var pub int
		err := tx.QueryRowContext(ctx, `
			SELECT slug, title, body_md, is_public, updated_at FROM pages WHERE id = ?
		`, sourceID).Scan(&slug, &title, &bodyMD, &pub, &sortTS)
		if errors.Is(err, sql.ErrNoRows) || pub == 0 {
			return deleteDoc()
		}
		if err != nil {
			return err
		}
		slugOrURL = "/pages/" + slug

	default:
		return nil
	}

	rendered, err := content.Render(bodyMD)
	if err != nil {
		return err
	}
	plain := rendered.PlainText
	combined := strings.TrimSpace(title + "\n" + plain + "\n" + taxonomy)
	combinedLower := strings.ToLower(combined)

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO search_docs (doc_key, source_type, source_id, slug_or_url, title, body_plain, taxonomy_text, combined_lower, sort_ts)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(doc_key) DO UPDATE SET
			slug_or_url = excluded.slug_or_url,
			title = excluded.title,
			body_plain = excluded.body_plain,
			taxonomy_text = excluded.taxonomy_text,
			combined_lower = excluded.combined_lower,
			sort_ts = excluded.sort_ts
	`, docKey, sourceType, sourceID, slugOrURL, title, plain, taxonomy, combinedLower, sortTS); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM search_fts WHERE doc_key = ?`, docKey); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO search_fts (doc_key, content) VALUES (?, ?)`, docKey, combined)
	return err
}

// Query searches public indexed content splitting on whitespace and combining FTS5 trigram (>=3 runes) with instr (<3 runes).
func (s *Service) Query(ctx context.Context, rawQuery string, limit, offset int, includeMemos bool) ([]Hit, int, error) {
	tokens := parseTokens(rawQuery)
	if len(tokens) == 0 {
		return []Hit{}, 0, nil
	}
	if limit <= 0 || limit > maxPerPage {
		limit = maxPerPage
	}
	offset = max(0, offset)

	visible := []string{
		`(d.source_type = 'post' AND EXISTS (SELECT 1 FROM posts p WHERE p.id = d.source_id AND p.visibility = 'public'))`,
		`(d.source_type = 'page' AND EXISTS (SELECT 1 FROM pages pg WHERE pg.id = d.source_id AND pg.is_public = 1))`,
	}
	if includeMemos {
		visible = append(visible, `(d.source_type = 'memo' AND EXISTS (SELECT 1 FROM memos m WHERE m.id = d.source_id AND m.is_public = 1))`)
	}
	conds := []string{"(" + strings.Join(visible, " OR ") + ")"}
	var args []any

	for _, tok := range tokens {
		if utf8.RuneCountInString(tok) >= 3 {
			conds = append(conds, `d.doc_key IN (SELECT doc_key FROM search_fts WHERE search_fts MATCH ?)`)
			args = append(args, quoteFTSLiteral(tok))
		} else {
			conds = append(conds, `instr(d.combined_lower, ?) > 0`)
			args = append(args, strings.ToLower(tok))
		}
	}

	where := strings.Join(conds, " AND ")
	var total int
	if err := s.store.DB().QueryRowContext(ctx, `SELECT COUNT(1) FROM search_docs d WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []Hit{}, 0, nil
	}

	firstTokLower := strings.ToLower(tokens[0])
	queryArgs := make([]any, 0, len(args)+3)
	queryArgs = append(queryArgs, args...)
	queryArgs = append(queryArgs, firstTokLower, limit, offset)

	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT d.doc_key, d.source_type, d.source_id, d.slug_or_url, d.title, d.body_plain, d.taxonomy_text, d.sort_ts
		FROM search_docs d
		WHERE `+where+`
		ORDER BY CASE WHEN instr(lower(d.title), ?) > 0 THEN 0 ELSE 1 END ASC, d.sort_ts DESC, d.source_id DESC
		LIMIT ? OFFSET ?
	`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	hits := make([]Hit, 0)
	for rows.Next() {
		var h Hit
		var bodyPlain, sortTS string
		if err := rows.Scan(&h.DocKey, &h.SourceType, &h.SourceID, &h.URL, &h.Title, &bodyPlain, &h.Taxonomy, &sortTS); err != nil {
			return nil, 0, err
		}
		h.Snippet = buildSnippet(bodyPlain, tokens, 130)
		if len(sortTS) >= 10 {
			h.Date = sortTS[:10]
		}
		hits = append(hits, h)
	}
	return hits, total, rows.Err()
}

func parseTokens(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	runes := []rune(raw)
	if len(runes) > maxQueryRunes {
		raw = string(runes[:maxQueryRunes])
	}
	fields := strings.Fields(raw)
	seen := make(map[string]struct{}, len(fields))
	var out []string
	for _, f := range fields {
		key := strings.ToLower(f)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, f)
		if len(out) >= maxQueryTokens {
			break
		}
	}
	return out
}

func quoteFTSLiteral(tok string) string {
	return `"` + strings.ReplaceAll(tok, `"`, `""`) + `"`
}

func buildSnippet(plain string, tokens []string, maxRunes int) string {
	if plain == "" {
		return ""
	}
	lowerPlain := strings.ToLower(plain)
	matchByte := -1
	for _, tok := range tokens {
		if idx := strings.Index(lowerPlain, strings.ToLower(tok)); idx >= 0 {
			matchByte = idx
			break
		}
	}
	runes := []rune(plain)
	if len(runes) <= maxRunes {
		return plain
	}
	startRune := 0
	if matchByte > 0 {
		prefixRunes := utf8.RuneCountInString(plain[:matchByte])
		startRune = max(0, prefixRunes-24)
	}
	endRune := min(len(runes), startRune+maxRunes)
	snippet := string(runes[startRune:endRune])
	if startRune > 0 {
		snippet = "..." + snippet
	}
	if endRune < len(runes) {
		snippet += "..."
	}
	return snippet
}
