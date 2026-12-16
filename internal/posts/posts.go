package posts

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/content"
	"github.com/evan-1777/wolves_blog/internal/media"
	"github.com/evan-1777/wolves_blog/internal/store"
)

const DefaultUnlockTTL = 2 * time.Hour

var (
	ErrNotFound            = errors.New("文章不存在")
	ErrSlugConflict        = errors.New("文章 slug 已存在")
	ErrRevisionConflict    = errors.New("文章已被其他编辑会话更新，请核对最新版本")
	ErrValidation          = errors.New("文章参数无效")
	ErrPasswordRequired    = errors.New("密码保护文章首次设置时必须填写访问口令")
	ErrMediaNotFound       = errors.New("指定的封面媒体不存在")
	ErrInvalidPostPassword = errors.New("访问口令错误")
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type Category struct {
	ID    int64  `json:"id"`
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

type Tag struct {
	ID    int64  `json:"id"`
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

type Post struct {
	ID           int64   `json:"id"`
	UserID       int64   `json:"userId"`
	Slug         string  `json:"slug"`
	Title        string  `json:"title"`
	Summary      string  `json:"summary"`
	AutoSummary  string  `json:"autoSummary"`
	CoverMediaID *int64  `json:"coverMediaId"`
	CoverURL     string  `json:"coverUrl,omitempty"`
	BodyMD       string  `json:"bodyMd"`
	CategoryID   *int64  `json:"categoryId"`
	CategoryName string  `json:"categoryName,omitempty"`
	CategorySlug string  `json:"categorySlug,omitempty"`
	Tags         []Tag   `json:"tags"`
	Visibility   string  `json:"visibility"`
	HasPassword  bool    `json:"hasPassword"`
	AuthVersion  int     `json:"-"`
	PublishedAt  *string `json:"publishedAt"`
	Revision     int     `json:"revision"`
	ViewCount    int64   `json:"viewCount"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
}

type SaveInput struct {
	Slug         string   `json:"slug"`
	Title        string   `json:"title"`
	Summary      string   `json:"summary"`
	CoverMediaID *int64   `json:"coverMediaId"`
	BodyMD       string   `json:"bodyMd"`
	CategoryName string   `json:"categoryName"`
	Tags         []string `json:"tags"`
	Visibility   string   `json:"visibility"`
	Password     string   `json:"password"`
	Revision     int      `json:"revision"`
}

type ListFilter struct {
	Visibility   string
	Query        string
	CategorySlug string
	TagSlug      string
	Limit        int
	Offset       int
}

type ArchiveGroup struct {
	YearMonth string
	Posts     []Post
}

type SyncSearchHook func(ctx context.Context, tx *sql.Tx, sourceType string, sourceID int64) error

// Service manages posts, categories, tags, revisions, and single-post password grants.
type Service struct {
	store      *store.Store
	auth       *auth.Service
	unlockTTL  time.Duration
	syncSearch SyncSearchHook
}

func New(st *store.Store, authSvc *auth.Service, unlockTTL time.Duration) *Service {
	if unlockTTL <= 0 {
		unlockTTL = DefaultUnlockTTL
	}
	return &Service{
		store:     st,
		auth:      authSvc,
		unlockTTL: unlockTTL,
	}
}

func (s *Service) SetSearchSyncHook(fn SyncSearchHook) {
	s.syncSearch = fn
}

// Create creates a new post transactionally.
func (s *Service) Create(ctx context.Context, userID int64, in SaveInput) (Post, error) {
	norm, err := normalizeSaveInput(in, true, "")
	if err != nil {
		return Post{}, err
	}
	rendered, err := content.Render(norm.BodyMD)
	if err != nil {
		return Post{}, err
	}

	var pwHash string
	if norm.Visibility == "password" {
		pwHash, err = auth.HashPassword(norm.Password)
		if err != nil {
			return Post{}, err
		}
	}

	nowStr := s.auth.Now().Format(time.RFC3339)
	var pubAt sql.NullString
	if norm.Visibility == "public" {
		pubAt = sql.NullString{String: nowStr, Valid: true}
	}

	var postID int64
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if norm.CoverMediaID != nil {
			if err := ensureMediaExists(ctx, tx, *norm.CoverMediaID); err != nil {
				return err
			}
		}
		catID, err := ensureCategoryTx(ctx, tx, norm.CategoryName)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO posts (
				user_id, slug, title, summary, cover_media_id, body_md, category_id,
				visibility, password_hash, auth_version, published_at, revision, view_count, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, 1, 0, ?, ?)
		`, userID, norm.Slug, norm.Title, norm.Summary, nullableInt64(norm.CoverMediaID), norm.BodyMD, nullableInt64(catID),
			norm.Visibility, pwHash, pubAt, nowStr, nowStr)
		if err != nil {
			if isUniqueErr(err) {
				return ErrSlugConflict
			}
			return err
		}
		postID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if err := syncTagsTx(ctx, tx, postID, norm.Tags); err != nil {
			return err
		}
		if err := media.SyncRefsTx(ctx, tx, "post", postID, mergeMediaRefs(rendered.MediaIDs, norm.CoverMediaID)); err != nil {
			return err
		}
		if s.syncSearch != nil {
			if err := s.syncSearch(ctx, tx, "post", postID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Post{}, err
	}
	return s.GetByID(ctx, postID)
}

// Update updates an existing post with optimistic revision locking and blank-password preservation.
func (s *Service) Update(ctx context.Context, postID int64, in SaveInput) (Post, error) {
	if in.Revision <= 0 {
		return Post{}, ErrValidation
	}

	nowStr := s.auth.Now().Format(time.RFC3339)
	err := s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		var prevVis, prevHash string
		var prevAuthVer, curRev int
		var prevPubAt sql.NullString
		err := tx.QueryRowContext(ctx, `
			SELECT visibility, password_hash, auth_version, published_at, revision
			FROM posts WHERE id = ?
		`, postID).Scan(&prevVis, &prevHash, &prevAuthVer, &prevPubAt, &curRev)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if curRev != in.Revision {
			return ErrRevisionConflict
		}

		norm, err := normalizeSaveInput(in, false, prevVis)
		if err != nil {
			return err
		}
		rendered, err := content.Render(norm.BodyMD)
		if err != nil {
			return err
		}

		if norm.CoverMediaID != nil {
			if err := ensureMediaExists(ctx, tx, *norm.CoverMediaID); err != nil {
				return err
			}
		}
		catID, err := ensureCategoryTx(ctx, tx, norm.CategoryName)
		if err != nil {
			return err
		}

		nextHash := prevHash
		nextAuthVer := prevAuthVer
		switch {
		case norm.Visibility == "password" && prevVis != "password":
			nextHash, err = auth.HashPassword(norm.Password)
			if err != nil {
				return err
			}
			nextAuthVer++
		case norm.Visibility == "password" && prevVis == "password":
			if norm.Password != "" {
				nextHash, err = auth.HashPassword(norm.Password)
				if err != nil {
					return err
				}
				nextAuthVer++
			}
			// Blank password on password->password edit keeps prevHash & prevAuthVer intact!
		default:
			if prevVis == "password" {
				nextHash = ""
				nextAuthVer++
			} else {
				nextHash = ""
			}
		}

		nextPubAt := prevPubAt
		if norm.Visibility == "public" && !prevPubAt.Valid {
			nextPubAt = sql.NullString{String: nowStr, Valid: true}
		}

		res, err := tx.ExecContext(ctx, `
			UPDATE posts
			SET slug = ?, title = ?, summary = ?, cover_media_id = ?, body_md = ?, category_id = ?,
			    visibility = ?, password_hash = ?, auth_version = ?, published_at = ?,
			    revision = revision + 1, updated_at = ?
			WHERE id = ? AND revision = ?
		`, norm.Slug, norm.Title, norm.Summary, nullableInt64(norm.CoverMediaID), norm.BodyMD, nullableInt64(catID),
			norm.Visibility, nextHash, nextAuthVer, nextPubAt, nowStr, postID, in.Revision)
		if err != nil {
			if isUniqueErr(err) {
				return ErrSlugConflict
			}
			return err
		}
		aff, _ := res.RowsAffected()
		if aff == 0 {
			return ErrRevisionConflict
		}

		if err := syncTagsTx(ctx, tx, postID, norm.Tags); err != nil {
			return err
		}
		if err := media.SyncRefsTx(ctx, tx, "post", postID, mergeMediaRefs(rendered.MediaIDs, norm.CoverMediaID)); err != nil {
			return err
		}
		if s.syncSearch != nil {
			if err := s.syncSearch(ctx, tx, "post", postID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Post{}, err
	}
	return s.GetByID(ctx, postID)
}

// Delete removes a post and its references cleanly.
func (s *Service) Delete(ctx context.Context, postID int64) error {
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if err := media.SyncRefsTx(ctx, tx, "post", postID, nil); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM posts WHERE id = ?`, postID)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		if s.syncSearch != nil {
			if err := s.syncSearch(ctx, tx, "post", postID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) GetByID(ctx context.Context, id int64) (Post, error) {
	return s.getOne(ctx, `p.id = ?`, id)
}

func (s *Service) GetBySlug(ctx context.Context, slug string) (Post, error) {
	return s.getOne(ctx, `p.slug = ?`, slug)
}

func (s *Service) getOne(ctx context.Context, where string, arg any) (Post, error) {
	var p Post
	var catID, coverID sql.NullInt64
	var catName, catSlug, pubAt sql.NullString
	var pwHash string
	err := s.store.DB().QueryRowContext(ctx, `
		SELECT p.id, p.user_id, p.slug, p.title, p.summary, p.cover_media_id, p.body_md,
		       p.category_id, COALESCE(c.name, ''), COALESCE(c.slug, ''),
		       p.visibility, p.password_hash, p.auth_version, p.published_at,
		       p.revision, p.view_count, p.created_at, p.updated_at
		FROM posts p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE `+where, arg).Scan(
		&p.ID, &p.UserID, &p.Slug, &p.Title, &p.Summary, &coverID, &p.BodyMD,
		&catID, &catName, &catSlug,
		&p.Visibility, &pwHash, &p.AuthVersion, &pubAt,
		&p.Revision, &p.ViewCount, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Post{}, ErrNotFound
	}
	if err != nil {
		return Post{}, err
	}
	if coverID.Valid {
		v := coverID.Int64
		p.CoverMediaID = &v
		p.CoverURL = fmt.Sprintf("/media/%d", v)
	}
	if catID.Valid {
		v := catID.Int64
		p.CategoryID = &v
		p.CategoryName = catName.String
		p.CategorySlug = catSlug.String
	}
	if pubAt.Valid {
		v := pubAt.String
		p.PublishedAt = &v
	}
	p.HasPassword = pwHash != ""
	rendered, _ := content.Render(p.BodyMD)
	p.AutoSummary = content.Summarize(p.Summary, rendered.PlainText, 140)

	tags, err := s.tagsForPosts(ctx, []int64{p.ID})
	if err != nil {
		return Post{}, err
	}
	p.Tags = tags[p.ID]
	if p.Tags == nil {
		p.Tags = []Tag{}
	}
	return p, nil
}

type listScope int

const (
	listScopeAdmin listScope = iota
	listScopePublic
	listScopeOwner
)

// ListAdmin lists all posts matching filter for management views.
func (s *Service) ListAdmin(ctx context.Context, f ListFilter) ([]Post, int, error) {
	return s.list(ctx, f, listScopeAdmin)
}

// ListPublic strictly returns only visibility='public' posts in reverse chronological order.
func (s *Service) ListPublic(ctx context.Context, f ListFilter) ([]Post, int, error) {
	return s.list(ctx, f, listScopePublic)
}

// ListOwner returns public and private posts for the authenticated owner's blog reading views.
func (s *Service) ListOwner(ctx context.Context, f ListFilter) ([]Post, int, error) {
	return s.list(ctx, f, listScopeOwner)
}

func (s *Service) list(ctx context.Context, f ListFilter, scope listScope) ([]Post, int, error) {
	conds := []string{"1=1"}
	var args []any

	switch scope {
	case listScopePublic:
		conds = append(conds, "p.visibility = 'public'")
	case listScopeOwner:
		conds = append(conds, "p.visibility IN ('public', 'private')")
	default:
		if f.Visibility != "" && f.Visibility != "all" {
			conds = append(conds, "p.visibility = ?")
			args = append(args, f.Visibility)
		}
	}
	if f.CategorySlug != "" {
		conds = append(conds, "c.slug = ?")
		args = append(args, f.CategorySlug)
	}
	if f.TagSlug != "" {
		conds = append(conds, "EXISTS (SELECT 1 FROM post_tags pt JOIN tags t ON t.id = pt.tag_id WHERE pt.post_id = p.id AND t.slug = ?)")
		args = append(args, f.TagSlug)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		conds = append(conds, "(instr(lower(p.title), lower(?)) > 0 OR instr(lower(p.slug), lower(?)) > 0)")
		args = append(args, q, q)
	}

	where := strings.Join(conds, " AND ")
	var total int
	if err := s.store.DB().QueryRowContext(ctx, `
		SELECT COUNT(1) FROM posts p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := max(0, f.Offset)

	orderBy := "p.updated_at DESC, p.id DESC"
	if scope != listScopeAdmin {
		orderBy = "COALESCE(p.published_at, p.created_at) DESC, p.id DESC"
	}

	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT p.id, p.user_id, p.slug, p.title, p.summary, p.cover_media_id, p.body_md,
		       p.category_id, COALESCE(c.name, ''), COALESCE(c.slug, ''),
		       p.visibility, p.password_hash, p.auth_version, p.published_at,
		       p.revision, p.view_count, p.created_at, p.updated_at
		FROM posts p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE `+where+`
		ORDER BY `+orderBy+`
		LIMIT ? OFFSET ?
	`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]Post, 0)
	var ids []int64
	for rows.Next() {
		var p Post
		var catID, coverID sql.NullInt64
		var catName, catSlug, pubAt sql.NullString
		var pwHash string
		if err := rows.Scan(
			&p.ID, &p.UserID, &p.Slug, &p.Title, &p.Summary, &coverID, &p.BodyMD,
			&catID, &catName, &catSlug,
			&p.Visibility, &pwHash, &p.AuthVersion, &pubAt,
			&p.Revision, &p.ViewCount, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		if coverID.Valid {
			v := coverID.Int64
			p.CoverMediaID = &v
			p.CoverURL = fmt.Sprintf("/media/%d", v)
		}
		if catID.Valid {
			v := catID.Int64
			p.CategoryID = &v
			p.CategoryName = catName.String
			p.CategorySlug = catSlug.String
		}
		if pubAt.Valid {
			v := pubAt.String
			p.PublishedAt = &v
		}
		p.HasPassword = pwHash != ""
		rendered, _ := content.Render(p.BodyMD)
		p.AutoSummary = content.Summarize(p.Summary, rendered.PlainText, 140)
		p.Tags = []Tag{}
		items = append(items, p)
		ids = append(ids, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	tagMap, err := s.tagsForPosts(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range items {
		if ts := tagMap[items[i].ID]; ts != nil {
			items[i].Tags = ts
		}
	}
	return items, total, nil
}

// ListPublicCategories returns non-empty categories counting strictly public posts.
func (s *Service) ListPublicCategories(ctx context.Context) ([]Category, error) {
	return s.listCategories(ctx, false)
}

// ListOwnerCategories returns non-empty categories counting public and private posts for the owner.
func (s *Service) ListOwnerCategories(ctx context.Context) ([]Category, error) {
	return s.listCategories(ctx, true)
}

func (s *Service) listCategories(ctx context.Context, includePrivate bool) ([]Category, error) {
	visibility := "p.visibility = 'public'"
	if includePrivate {
		visibility = "p.visibility IN ('public', 'private')"
	}
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT c.id, c.slug, c.name, COUNT(p.id) AS cnt
		FROM categories c
		JOIN posts p ON p.category_id = c.id AND `+visibility+`
		GROUP BY c.id
		HAVING cnt > 0
		ORDER BY cnt DESC, c.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListPublicTags returns non-empty tags counting strictly public posts.
func (s *Service) ListPublicTags(ctx context.Context) ([]Tag, error) {
	return s.listTags(ctx, false)
}

// ListOwnerTags returns non-empty tags counting public and private posts for the owner.
func (s *Service) ListOwnerTags(ctx context.Context) ([]Tag, error) {
	return s.listTags(ctx, true)
}

func (s *Service) listTags(ctx context.Context, includePrivate bool) ([]Tag, error) {
	visibility := "p.visibility = 'public'"
	if includePrivate {
		visibility = "p.visibility IN ('public', 'private')"
	}
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT t.id, t.slug, t.name, COUNT(p.id) AS cnt
		FROM tags t
		JOIN post_tags pt ON pt.tag_id = t.id
		JOIN posts p ON p.id = pt.post_id AND `+visibility+`
		GROUP BY t.id
		HAVING cnt > 0
		ORDER BY cnt DESC, t.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Tag
	for rows.Next() {
		var tg Tag
		if err := rows.Scan(&tg.ID, &tg.Slug, &tg.Name, &tg.Count); err != nil {
			return nil, err
		}
		out = append(out, tg)
	}
	return out, rows.Err()
}

// ListArchive groups public posts by year-month using the specified location.
func (s *Service) ListArchive(ctx context.Context, loc *time.Location) ([]ArchiveGroup, error) {
	if loc == nil {
		loc = time.UTC
	}
	items, _, err := s.ListPublic(ctx, ListFilter{Limit: 1000})
	if err != nil {
		return nil, err
	}
	var groups []ArchiveGroup
	idx := make(map[string]int)
	for _, p := range items {
		tsStr := p.CreatedAt
		if p.PublishedAt != nil && *p.PublishedAt != "" {
			tsStr = *p.PublishedAt
		}
		t, err := time.Parse(time.RFC3339, tsStr)
		if err != nil {
			t = time.Now().UTC()
		}
		ym := t.In(loc).Format("2006-01")
		pos, ok := idx[ym]
		if !ok {
			pos = len(groups)
			idx[ym] = pos
			groups = append(groups, ArchiveGroup{YearMonth: ym})
		}
		groups[pos].Posts = append(groups[pos].Posts, p)
	}
	return groups, nil
}

// UnlockPost verifies the password for a password-protected post and issues a scoped grant.
func (s *Service) UnlockPost(ctx context.Context, clientIP, slug, password string) (postID int64, rawToken string, expiresAt time.Time, err error) {
	p, err := s.GetBySlug(ctx, slug)
	if err != nil {
		return 0, "", time.Time{}, err
	}
	if p.Visibility != "password" {
		return 0, "", time.Time{}, ErrNotFound
	}

	rlKey := fmt.Sprintf("unlock:%s:%d", clientIP, p.ID)
	if retryAfter, limited := s.auth.CheckRateLimit(rlKey); limited {
		return 0, "", time.Time{}, auth.RateLimitError{RetryAfter: retryAfter}
	}

	var storedHash string
	var authVer int
	if err := s.store.DB().QueryRowContext(ctx, `SELECT password_hash, auth_version FROM posts WHERE id = ?`, p.ID).Scan(&storedHash, &authVer); err != nil {
		return 0, "", time.Time{}, err
	}
	if !auth.VerifyPassword(password, storedHash) {
		s.auth.RecordRateFailure(rlKey)
		return 0, "", time.Time{}, ErrInvalidPostPassword
	}
	s.auth.ClearRateFailures(rlKey)

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return 0, "", time.Time{}, err
	}
	rawToken = base64.RawURLEncoding.EncodeToString(buf)
	tokenHash := auth.HashToken(rawToken)
	now := s.auth.Now()
	expiresAt = now.Add(s.unlockTTL)

	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		_, _ = tx.ExecContext(ctx, `DELETE FROM post_unlocks WHERE expires_at <= ?`, now.Format(time.RFC3339))
		_, err := tx.ExecContext(ctx, `
			INSERT INTO post_unlocks (token_hash, post_id, auth_version, expires_at, created_at)
			VALUES (?, ?, ?, ?, ?)
		`, tokenHash, p.ID, authVer, expiresAt.Format(time.RFC3339), now.Format(time.RFC3339))
		return err
	})
	if err != nil {
		return 0, "", time.Time{}, err
	}
	return p.ID, rawToken, expiresAt, nil
}

// VerifyUnlock checks whether rawToken grants access to postID at its current auth_version and password state.
func (s *Service) VerifyUnlock(ctx context.Context, postID int64, rawToken string) (bool, error) {
	if rawToken == "" {
		return false, nil
	}
	nowStr := s.auth.Now().Format(time.RFC3339)
	tokenHash := auth.HashToken(rawToken)
	var cnt int
	err := s.store.DB().QueryRowContext(ctx, `
		SELECT COUNT(1)
		FROM post_unlocks u
		JOIN posts p ON p.id = u.post_id
		WHERE u.token_hash = ?
		  AND u.post_id = ?
		  AND p.visibility = 'password'
		  AND u.auth_version = p.auth_version
		  AND u.expires_at > ?
	`, tokenHash, postID, nowStr).Scan(&cnt)
	if err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// IncrementViewCount atomically increments view_count for postID.
func (s *Service) IncrementViewCount(ctx context.Context, postID int64) (int64, error) {
	var next int64
	err := s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			UPDATE posts SET view_count = view_count + 1 WHERE id = ? RETURNING view_count
		`, postID).Scan(&next)
		return err
	})
	return next, err
}

func (s *Service) tagsForPosts(ctx context.Context, postIDs []int64) (map[int64][]Tag, error) {
	out := make(map[int64][]Tag, len(postIDs))
	if len(postIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(postIDs))
	args := make([]any, len(postIDs))
	for i, id := range postIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT pt.post_id, t.id, t.slug, t.name
		FROM post_tags pt
		JOIN tags t ON t.id = pt.tag_id
		WHERE pt.post_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY t.name ASC
	`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var postID int64
		var tg Tag
		if err := rows.Scan(&postID, &tg.ID, &tg.Slug, &tg.Name); err != nil {
			return nil, err
		}
		out[postID] = append(out[postID], tg)
	}
	return out, rows.Err()
}

func normalizeSaveInput(in SaveInput, isCreate bool, prevVis string) (SaveInput, error) {
	out := in
	out.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	if !slugPattern.MatchString(out.Slug) {
		return SaveInput{}, fmt.Errorf("%w: slug 仅允许小写字母、数字和连字符", ErrValidation)
	}
	out.Title = strings.TrimSpace(in.Title)
	out.Summary = strings.TrimSpace(in.Summary)
	out.CategoryName = strings.TrimSpace(in.CategoryName)
	if out.Visibility == "" {
		out.Visibility = "draft"
	}
	switch out.Visibility {
	case "public", "private", "draft", "password":
	default:
		return SaveInput{}, fmt.Errorf("%w: 无效可见性", ErrValidation)
	}
	if out.Visibility == "public" {
		if out.Title == "" || strings.TrimSpace(out.BodyMD) == "" {
			return SaveInput{}, fmt.Errorf("%w: 公开文章必须填写标题与正文", ErrValidation)
		}
	} else if out.Title == "" {
		return SaveInput{}, fmt.Errorf("%w: 文章标题不能为空", ErrValidation)
	}
	if out.Visibility == "password" {
		if (isCreate || prevVis != "password") && in.Password == "" {
			return SaveInput{}, ErrPasswordRequired
		}
	}

	// Deduplicate tags case-insensitively.
	seen := make(map[string]struct{}, len(in.Tags))
	var cleanTags []string
	for _, raw := range in.Tags {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		cleanTags = append(cleanTags, t)
	}
	out.Tags = cleanTags
	return out, nil
}

func ensureMediaExists(ctx context.Context, tx *sql.Tx, mediaID int64) error {
	var cnt int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM media WHERE id = ?`, mediaID).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		return ErrMediaNotFound
	}
	return nil
}

func ensureCategoryTx(ctx context.Context, tx *sql.Tx, name string) (*int64, error) {
	if name == "" {
		return nil, nil
	}
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM categories WHERE name = ?`, name).Scan(&id)
	if err == nil {
		return &id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	slug := makeTaxonomySlug(name, "cat")
	res, err := tx.ExecContext(ctx, `INSERT INTO categories (slug, name) VALUES (?, ?)`, slug, name)
	if err != nil {
		// Retry slug suffix on slug collision across distinct names.
		slug = slug + "-" + shortTimeSuffix()
		res, err = tx.ExecContext(ctx, `INSERT INTO categories (slug, name) VALUES (?, ?)`, slug, name)
		if err != nil {
			return nil, err
		}
	}
	id, err = res.LastInsertId()
	return &id, err
}

func syncTagsTx(ctx context.Context, tx *sql.Tx, postID int64, tags []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM post_tags WHERE post_id = ?`, postID); err != nil {
		return err
	}
	for _, name := range tags {
		var tagID int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE name = ?`, name).Scan(&tagID)
		if errors.Is(err, sql.ErrNoRows) {
			slug := makeTaxonomySlug(name, "tag")
			res, insErr := tx.ExecContext(ctx, `INSERT INTO tags (slug, name) VALUES (?, ?)`, slug, name)
			if insErr != nil {
				slug = slug + "-" + shortTimeSuffix()
				res, insErr = tx.ExecContext(ctx, `INSERT INTO tags (slug, name) VALUES (?, ?)`, slug, name)
				if insErr != nil {
					return insErr
				}
			}
			tagID, err = res.LastInsertId()
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO post_tags (post_id, tag_id) VALUES (?, ?)`, postID, tagID); err != nil {
			return err
		}
	}
	return nil
}

func makeTaxonomySlug(name, prefix string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return prefix + "-" + shortTimeSuffix()
	}
	return s
}

func shortTimeSuffix() string {
	buf := make([]byte, 3)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("%x", buf)
}

func mergeMediaRefs(bodyIDs []int64, coverID *int64) []int64 {
	if coverID == nil || *coverID <= 0 {
		return bodyIDs
	}
	out := append(append([]int64{}, bodyIDs...), *coverID)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func nullableInt64(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func isUniqueErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
