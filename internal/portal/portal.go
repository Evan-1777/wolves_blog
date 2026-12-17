package portal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/evan-1777/wolves_blog/internal/content"
	"github.com/evan-1777/wolves_blog/internal/media"
	"github.com/evan-1777/wolves_blog/internal/posts"
	"github.com/evan-1777/wolves_blog/internal/store"
)

var (
	ErrNotFound     = errors.New("内容不存在")
	ErrValidation   = errors.New("参数格式无效")
	ErrSlugConflict = errors.New("slug 已存在")
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type Memo struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"userId"`
	BodyMD    string `json:"bodyMd"`
	LinkURL   string `json:"linkUrl"`
	IsPublic  bool   `json:"isPublic"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type MemoInput struct {
	BodyMD   string `json:"bodyMd"`
	LinkURL  string `json:"linkUrl"`
	IsPublic bool   `json:"isPublic"`
}

type Page struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"userId"`
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	BodyMD    string `json:"bodyMd"`
	IsPublic  bool   `json:"isPublic"`
	ShowInNav bool   `json:"showInNav"`
	SortOrder int    `json:"sortOrder"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type PageInput struct {
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	BodyMD    string `json:"bodyMd"`
	IsPublic  bool   `json:"isPublic"`
	ShowInNav bool   `json:"showInNav"`
	SortOrder int    `json:"sortOrder"`
}

type Project struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"userId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	IconMediaID *int64 `json:"iconMediaId"`
	IconURL     string `json:"iconUrl,omitempty"`
	IsPublic    bool   `json:"isPublic"`
	SortOrder   int    `json:"sortOrder"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

type ProjectInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	IconMediaID *int64 `json:"iconMediaId"`
	IsPublic    bool   `json:"isPublic"`
	SortOrder   int    `json:"sortOrder"`
}

var ValidCardKinds = []string{"profile", "posts", "memos", "projects", "custom", "stats"}

type HomeCard struct {
	ID        int64          `json:"id"`
	Kind      string         `json:"kind"`
	Title     string         `json:"title"`
	Visible   bool           `json:"visible"`
	SortOrder int            `json:"sortOrder"`
	Config    map[string]any `json:"config"`
	CreatedAt string         `json:"createdAt"`
	UpdatedAt string         `json:"updatedAt"`
}

type CardInput struct {
	Kind    string         `json:"kind"`
	Title   string         `json:"title"`
	Visible bool           `json:"visible"`
	Config  map[string]any `json:"config"`
}

type SiteStats struct {
	PostCount int   `json:"postCount"`
	MemoCount int   `json:"memoCount"`
	TagCount  int   `json:"tagCount"`
	ViewCount int64 `json:"viewCount"`
}

type Service struct {
	store      *store.Store
	now        func() time.Time
	syncSearch posts.SyncSearchHook
}

func New(st *store.Store, nowFn func() time.Time) *Service {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Service{store: st, now: nowFn}
}

func (s *Service) SetSearchSyncHook(fn posts.SyncSearchHook) {
	s.syncSearch = fn
}

// IsExtraPublic satisfies media.PublicRefChecker for memo, page, project, and card references.
func (s *Service) IsExtraPublic(ctx context.Context, sourceType string, sourceID int64) (bool, error) {
	var q string
	switch sourceType {
	case "memo":
		q = `SELECT COUNT(1) FROM memos m JOIN site_settings s ON s.id = 1 WHERE m.id = ? AND m.is_public = 1 AND s.show_memos = 1`
	case "page":
		q = `SELECT COUNT(1) FROM pages WHERE id = ? AND is_public = 1`
	case "project":
		q = `SELECT COUNT(1) FROM projects WHERE id = ? AND is_public = 1`
	case "card":
		q = `SELECT COUNT(1) FROM home_cards WHERE id = ? AND visible = 1`
	default:
		return false, nil
	}
	var cnt int
	err := s.store.DB().QueryRowContext(ctx, q, sourceID).Scan(&cnt)
	return cnt > 0, err
}

// --- Memos ---

func (s *Service) CreateMemo(ctx context.Context, userID int64, in MemoInput) (Memo, error) {
	norm, err := normalizeMemoInput(in)
	if err != nil {
		return Memo{}, err
	}
	rendered, err := content.Render(norm.BodyMD)
	if err != nil {
		return Memo{}, err
	}
	nowStr := s.now().UTC().Format(time.RFC3339)
	var id int64
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO memos (user_id, body_md, link_url, is_public, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, userID, norm.BodyMD, norm.LinkURL, boolInt(norm.IsPublic), nowStr, nowStr)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if err := media.SyncRefsTx(ctx, tx, "memo", id, rendered.MediaIDs); err != nil {
			return err
		}
		if s.syncSearch != nil {
			return s.syncSearch(ctx, tx, "memo", id)
		}
		return nil
	})
	if err != nil {
		return Memo{}, err
	}
	return s.GetMemo(ctx, id)
}

func (s *Service) UpdateMemo(ctx context.Context, id int64, in MemoInput) (Memo, error) {
	norm, err := normalizeMemoInput(in)
	if err != nil {
		return Memo{}, err
	}
	rendered, err := content.Render(norm.BodyMD)
	if err != nil {
		return Memo{}, err
	}
	nowStr := s.now().UTC().Format(time.RFC3339)
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE memos SET body_md = ?, link_url = ?, is_public = ?, updated_at = ?
			WHERE id = ?
		`, norm.BodyMD, norm.LinkURL, boolInt(norm.IsPublic), nowStr, id)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		if err := media.SyncRefsTx(ctx, tx, "memo", id, rendered.MediaIDs); err != nil {
			return err
		}
		if s.syncSearch != nil {
			return s.syncSearch(ctx, tx, "memo", id)
		}
		return nil
	})
	if err != nil {
		return Memo{}, err
	}
	return s.GetMemo(ctx, id)
}

func (s *Service) DeleteMemo(ctx context.Context, id int64) error {
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if err := media.SyncRefsTx(ctx, tx, "memo", id, nil); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM memos WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		if s.syncSearch != nil {
			return s.syncSearch(ctx, tx, "memo", id)
		}
		return nil
	})
}

func (s *Service) GetMemo(ctx context.Context, id int64) (Memo, error) {
	var m Memo
	var pub int
	err := s.store.DB().QueryRowContext(ctx, `
		SELECT id, user_id, body_md, link_url, is_public, created_at, updated_at
		FROM memos WHERE id = ?
	`, id).Scan(&m.ID, &m.UserID, &m.BodyMD, &m.LinkURL, &pub, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Memo{}, ErrNotFound
	}
	m.IsPublic = pub != 0
	return m, err
}

func (s *Service) ListMemos(ctx context.Context, publicOnly bool, limit, offset int) ([]Memo, int, error) {
	where := "1=1"
	if publicOnly {
		where = "is_public = 1"
	}
	var total int
	if err := s.store.DB().QueryRowContext(ctx, `SELECT COUNT(1) FROM memos WHERE `+where).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 20
	}
	offset = max(0, offset)
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT id, user_id, body_md, link_url, is_public, created_at, updated_at
		FROM memos WHERE `+where+`
		ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]Memo, 0)
	for rows.Next() {
		var m Memo
		var pub int
		if err := rows.Scan(&m.ID, &m.UserID, &m.BodyMD, &m.LinkURL, &pub, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, 0, err
		}
		m.IsPublic = pub != 0
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// --- Pages ---

func (s *Service) CreatePage(ctx context.Context, userID int64, in PageInput) (Page, error) {
	norm, err := normalizePageInput(in)
	if err != nil {
		return Page{}, err
	}
	rendered, err := content.Render(norm.BodyMD)
	if err != nil {
		return Page{}, err
	}
	nowStr := s.now().UTC().Format(time.RFC3339)
	var id int64
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO pages (user_id, slug, title, body_md, is_public, show_in_nav, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, userID, norm.Slug, norm.Title, norm.BodyMD, boolInt(norm.IsPublic), boolInt(norm.ShowInNav), norm.SortOrder, nowStr, nowStr)
		if err != nil {
			if isUniqueErr(err) {
				return ErrSlugConflict
			}
			return err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if err := media.SyncRefsTx(ctx, tx, "page", id, rendered.MediaIDs); err != nil {
			return err
		}
		if s.syncSearch != nil {
			return s.syncSearch(ctx, tx, "page", id)
		}
		return nil
	})
	if err != nil {
		return Page{}, err
	}
	return s.GetPageByID(ctx, id)
}

func (s *Service) UpdatePage(ctx context.Context, id int64, in PageInput) (Page, error) {
	norm, err := normalizePageInput(in)
	if err != nil {
		return Page{}, err
	}
	rendered, err := content.Render(norm.BodyMD)
	if err != nil {
		return Page{}, err
	}
	nowStr := s.now().UTC().Format(time.RFC3339)
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE pages SET slug = ?, title = ?, body_md = ?, is_public = ?, show_in_nav = ?, sort_order = ?, updated_at = ?
			WHERE id = ?
		`, norm.Slug, norm.Title, norm.BodyMD, boolInt(norm.IsPublic), boolInt(norm.ShowInNav), norm.SortOrder, nowStr, id)
		if err != nil {
			if isUniqueErr(err) {
				return ErrSlugConflict
			}
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		if err := media.SyncRefsTx(ctx, tx, "page", id, rendered.MediaIDs); err != nil {
			return err
		}
		if s.syncSearch != nil {
			return s.syncSearch(ctx, tx, "page", id)
		}
		return nil
	})
	if err != nil {
		return Page{}, err
	}
	return s.GetPageByID(ctx, id)
}

func (s *Service) DeletePage(ctx context.Context, id int64) error {
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if err := media.SyncRefsTx(ctx, tx, "page", id, nil); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM pages WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		if s.syncSearch != nil {
			return s.syncSearch(ctx, tx, "page", id)
		}
		return nil
	})
}

func (s *Service) GetPageByID(ctx context.Context, id int64) (Page, error) {
	return s.getPage(ctx, `id = ?`, id)
}

func (s *Service) GetPublicPageBySlug(ctx context.Context, slug string) (Page, error) {
	return s.getPage(ctx, `slug = ? AND is_public = 1`, slug)
}

func (s *Service) getPage(ctx context.Context, where string, arg any) (Page, error) {
	var p Page
	var pub, nav int
	err := s.store.DB().QueryRowContext(ctx, `
		SELECT id, user_id, slug, title, body_md, is_public, show_in_nav, sort_order, created_at, updated_at
		FROM pages WHERE `+where, arg).Scan(&p.ID, &p.UserID, &p.Slug, &p.Title, &p.BodyMD, &pub, &nav, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	p.IsPublic = pub != 0
	p.ShowInNav = nav != 0
	return p, err
}

func (s *Service) ListPages(ctx context.Context, navOnly bool) ([]Page, error) {
	where := "1=1"
	if navOnly {
		where = "is_public = 1 AND show_in_nav = 1"
	}
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT id, user_id, slug, title, body_md, is_public, show_in_nav, sort_order, created_at, updated_at
		FROM pages WHERE `+where+` ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]Page, 0)
	for rows.Next() {
		var p Page
		var pub, nav int
		if err := rows.Scan(&p.ID, &p.UserID, &p.Slug, &p.Title, &p.BodyMD, &pub, &nav, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.IsPublic = pub != 0
		p.ShowInNav = nav != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// --- Projects ---

func (s *Service) CreateProject(ctx context.Context, userID int64, in ProjectInput) (Project, error) {
	norm, err := normalizeProjectInput(in)
	if err != nil {
		return Project{}, err
	}
	nowStr := s.now().UTC().Format(time.RFC3339)
	var id int64
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if norm.IconMediaID != nil {
			if err := ensureMediaTx(ctx, tx, *norm.IconMediaID); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO projects (user_id, name, description, url, icon_media_id, is_public, sort_order, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, userID, norm.Name, norm.Description, norm.URL, nullableInt64(norm.IconMediaID), boolInt(norm.IsPublic), norm.SortOrder, nowStr, nowStr)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return err
		}
		var refs []int64
		if norm.IconMediaID != nil {
			refs = []int64{*norm.IconMediaID}
		}
		return media.SyncRefsTx(ctx, tx, "project", id, refs)
	})
	if err != nil {
		return Project{}, err
	}
	return s.GetProject(ctx, id)
}

func (s *Service) UpdateProject(ctx context.Context, id int64, in ProjectInput) (Project, error) {
	norm, err := normalizeProjectInput(in)
	if err != nil {
		return Project{}, err
	}
	nowStr := s.now().UTC().Format(time.RFC3339)
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if norm.IconMediaID != nil {
			if err := ensureMediaTx(ctx, tx, *norm.IconMediaID); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE projects SET name = ?, description = ?, url = ?, icon_media_id = ?, is_public = ?, sort_order = ?, updated_at = ?
			WHERE id = ?
		`, norm.Name, norm.Description, norm.URL, nullableInt64(norm.IconMediaID), boolInt(norm.IsPublic), norm.SortOrder, nowStr, id)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		var refs []int64
		if norm.IconMediaID != nil {
			refs = []int64{*norm.IconMediaID}
		}
		return media.SyncRefsTx(ctx, tx, "project", id, refs)
	})
	if err != nil {
		return Project{}, err
	}
	return s.GetProject(ctx, id)
}

func (s *Service) DeleteProject(ctx context.Context, id int64) error {
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if err := media.SyncRefsTx(ctx, tx, "project", id, nil); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Service) GetProject(ctx context.Context, id int64) (Project, error) {
	var p Project
	var iconID sql.NullInt64
	var pub int
	err := s.store.DB().QueryRowContext(ctx, `
		SELECT id, user_id, name, description, url, icon_media_id, is_public, sort_order, created_at, updated_at
		FROM projects WHERE id = ?
	`, id).Scan(&p.ID, &p.UserID, &p.Name, &p.Description, &p.URL, &iconID, &pub, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if iconID.Valid {
		v := iconID.Int64
		p.IconMediaID = &v
		p.IconURL = fmt.Sprintf("/media/%d", v)
	}
	p.IsPublic = pub != 0
	return p, err
}

func (s *Service) ListProjects(ctx context.Context, publicOnly bool) ([]Project, error) {
	where := "1=1"
	if publicOnly {
		where = "is_public = 1"
	}
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT id, user_id, name, description, url, icon_media_id, is_public, sort_order, created_at, updated_at
		FROM projects WHERE `+where+` ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]Project, 0)
	for rows.Next() {
		var p Project
		var iconID sql.NullInt64
		var pub int
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Description, &p.URL, &iconID, &pub, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if iconID.Valid {
			v := iconID.Int64
			p.IconMediaID = &v
			p.IconURL = fmt.Sprintf("/media/%d", v)
		}
		p.IsPublic = pub != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// --- Home Cards ---

func (s *Service) ListCards(ctx context.Context, visibleOnly bool) ([]HomeCard, error) {
	where := "1=1"
	if visibleOnly {
		where = "visible = 1"
	}
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT id, kind, title, visible, sort_order, config_json, created_at, updated_at
		FROM home_cards WHERE `+where+` ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]HomeCard, 0)
	for rows.Next() {
		var c HomeCard
		var vis int
		var cfgStr string
		if err := rows.Scan(&c.ID, &c.Kind, &c.Title, &vis, &c.SortOrder, &cfgStr, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Visible = vis != 0
		c.Config = map[string]any{}
		_ = json.Unmarshal([]byte(cfgStr), &c.Config)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) GetCard(ctx context.Context, id int64) (HomeCard, error) {
	var c HomeCard
	var vis int
	var cfgStr string
	err := s.store.DB().QueryRowContext(ctx, `
		SELECT id, kind, title, visible, sort_order, config_json, created_at, updated_at
		FROM home_cards WHERE id = ?
	`, id).Scan(&c.ID, &c.Kind, &c.Title, &vis, &c.SortOrder, &cfgStr, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return HomeCard{}, ErrNotFound
	}
	c.Visible = vis != 0
	c.Config = map[string]any{}
	_ = json.Unmarshal([]byte(cfgStr), &c.Config)
	return c, err
}

func (s *Service) CreateCard(ctx context.Context, userID int64, in CardInput) (HomeCard, error) {
	normCfg, mediaIDs, err := validateCardConfig(in.Kind, in.Config)
	if err != nil {
		return HomeCard{}, err
	}
	cfgBytes, _ := json.Marshal(normCfg)
	nowStr := s.now().UTC().Format(time.RFC3339)

	var id int64
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		var maxOrder sql.NullInt64
		_ = tx.QueryRowContext(ctx, `SELECT MAX(sort_order) FROM home_cards`).Scan(&maxOrder)
		nextOrder := 0
		if maxOrder.Valid {
			nextOrder = int(maxOrder.Int64) + 1
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO home_cards (user_id, kind, title, visible, sort_order, config_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, userID, in.Kind, strings.TrimSpace(in.Title), boolInt(in.Visible), nextOrder, string(cfgBytes), nowStr, nowStr)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if !in.Visible {
			mediaIDs = nil
		}
		return media.SyncRefsTx(ctx, tx, "card", id, mediaIDs)
	})
	if err != nil {
		return HomeCard{}, err
	}
	return s.GetCard(ctx, id)
}

func (s *Service) UpdateCard(ctx context.Context, id int64, in CardInput) (HomeCard, error) {
	normCfg, mediaIDs, err := validateCardConfig(in.Kind, in.Config)
	if err != nil {
		return HomeCard{}, err
	}
	cfgBytes, _ := json.Marshal(normCfg)
	nowStr := s.now().UTC().Format(time.RFC3339)

	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE home_cards SET kind = ?, title = ?, visible = ?, config_json = ?, updated_at = ?
			WHERE id = ?
		`, in.Kind, strings.TrimSpace(in.Title), boolInt(in.Visible), string(cfgBytes), nowStr, id)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		if !in.Visible {
			mediaIDs = nil
		}
		return media.SyncRefsTx(ctx, tx, "card", id, mediaIDs)
	})
	if err != nil {
		return HomeCard{}, err
	}
	return s.GetCard(ctx, id)
}

func (s *Service) DeleteCard(ctx context.Context, id int64) error {
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		if err := media.SyncRefsTx(ctx, tx, "card", id, nil); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM home_cards WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Service) ReorderCards(ctx context.Context, ids []int64) error {
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM home_cards`)
		if err != nil {
			return err
		}
		existing := make(map[int64]struct{})
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return err
			}
			existing[id] = struct{}{}
		}
		_ = rows.Close()
		if len(ids) != len(existing) {
			return fmt.Errorf("%w: 排序 ID 数量不匹配", ErrValidation)
		}
		seen := make(map[int64]struct{}, len(ids))
		for _, id := range ids {
			if _, ok := existing[id]; !ok {
				return fmt.Errorf("%w: 包含未知卡片 ID", ErrValidation)
			}
			if _, dup := seen[id]; dup {
				return fmt.Errorf("%w: 包含重复卡片 ID", ErrValidation)
			}
			seen[id] = struct{}{}
		}
		for idx, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE home_cards SET sort_order = ? WHERE id = ?`, idx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// GetStats computes public-only site counters for the Bento stats card.
func (s *Service) GetStats(ctx context.Context) (SiteStats, error) {
	var st SiteStats
	if err := s.store.DB().QueryRowContext(ctx, `SELECT COUNT(1), COALESCE(SUM(view_count), 0) FROM posts WHERE visibility = 'public'`).Scan(&st.PostCount, &st.ViewCount); err != nil {
		return SiteStats{}, err
	}
	if err := s.store.DB().QueryRowContext(ctx, `SELECT COUNT(1) FROM memos WHERE is_public = 1`).Scan(&st.MemoCount); err != nil {
		return SiteStats{}, err
	}
	if err := s.store.DB().QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT pt.tag_id)
		FROM post_tags pt
		JOIN posts p ON p.id = pt.post_id
		WHERE p.visibility = 'public'
	`).Scan(&st.TagCount); err != nil {
		return SiteStats{}, err
	}
	return st, nil
}

func validateCardConfig(kind string, cfg map[string]any) (map[string]any, []int64, error) {
	if !slices.Contains(ValidCardKinds, kind) {
		return nil, nil, fmt.Errorf("%w: 不支持的卡片类型", ErrValidation)
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	out := map[string]any{}
	var mediaIDs []int64

	switch kind {
	case "profile":
		out["name"] = stringVal(cfg["name"])
		out["bio"] = stringVal(cfg["bio"])
		if mid, ok := int64Val(cfg["avatarMediaId"]); ok && mid > 0 {
			out["avatarMediaId"] = mid
			mediaIDs = append(mediaIDs, mid)
		}
	case "posts":
		mode := stringVal(cfg["mode"])
		if mode == "" {
			mode = "latest"
		}
		if mode != "featured" && mode != "latest" {
			return nil, nil, fmt.Errorf("%w: posts 卡片模式仅支持 featured 或 latest", ErrValidation)
		}
		out["mode"] = mode
		if mode == "featured" {
			if pid, ok := int64Val(cfg["featuredPostId"]); ok && pid > 0 {
				out["featuredPostId"] = pid
			}
		} else {
			out["limit"] = clampLimit(cfg["limit"], 4)
		}
	case "memos", "projects":
		out["limit"] = clampLimit(cfg["limit"], 4)
	case "custom":
		body := stringVal(cfg["bodyMd"])
		out["bodyMd"] = body
		if rendered, err := content.Render(body); err == nil {
			mediaIDs = append(mediaIDs, rendered.MediaIDs...)
		}
		if mid, ok := int64Val(cfg["mediaId"]); ok && mid > 0 {
			out["mediaId"] = mid
			mediaIDs = append(mediaIDs, mid)
		}
	case "stats":
		out["showPosts"] = boolVal(cfg["showPosts"], true)
		out["showMemos"] = boolVal(cfg["showMemos"], true)
		out["showTags"] = boolVal(cfg["showTags"], true)
		out["showViews"] = boolVal(cfg["showViews"], true)
	}
	return out, mediaIDs, nil
}

func normalizeMemoInput(in MemoInput) (MemoInput, error) {
	out := in
	out.BodyMD = strings.TrimSpace(in.BodyMD)
	out.LinkURL = strings.TrimSpace(in.LinkURL)
	if out.BodyMD == "" && out.LinkURL == "" {
		return MemoInput{}, fmt.Errorf("%w: 短记正文或链接至少填写一项", ErrValidation)
	}
	if out.LinkURL != "" && !isHTTPURL(out.LinkURL) {
		return MemoInput{}, fmt.Errorf("%w: 短记链接仅允许 http 或 https", ErrValidation)
	}
	return out, nil
}

func normalizePageInput(in PageInput) (PageInput, error) {
	out := in
	out.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	out.Title = strings.TrimSpace(in.Title)
	if !slugPattern.MatchString(out.Slug) || out.Title == "" {
		return PageInput{}, fmt.Errorf("%w: 页面需要合法 slug 与标题", ErrValidation)
	}
	return out, nil
}

func normalizeProjectInput(in ProjectInput) (ProjectInput, error) {
	out := in
	out.Name = strings.TrimSpace(in.Name)
	out.Description = strings.TrimSpace(in.Description)
	out.URL = strings.TrimSpace(in.URL)
	if out.Name == "" {
		return ProjectInput{}, fmt.Errorf("%w: 项目名称不能为空", ErrValidation)
	}
	if out.URL != "" && !isHTTPURL(out.URL) {
		return ProjectInput{}, fmt.Errorf("%w: 项目外链仅允许 http 或 https", ErrValidation)
	}
	return out, nil
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

func ensureMediaTx(ctx context.Context, tx *sql.Tx, id int64) error {
	var cnt int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM media WHERE id = ?`, id).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		return fmt.Errorf("%w: 媒体 ID 不存在", ErrValidation)
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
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

func stringVal(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func int64Val(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}

func boolVal(v any, def bool) bool {
	b, ok := v.(bool)
	if !ok {
		return def
	}
	return b
}

func clampLimit(v any, def int) int {
	n, ok := int64Val(v)
	if !ok || n < 1 {
		return def
	}
	if n > 20 {
		return 20
	}
	return int(n)
}
