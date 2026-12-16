package media

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/store"
)

const MaxUploadBytes int64 = 20 << 20 // 20 MiB

var (
	ErrTooLarge        = errors.New("文件大小超过 20MB 限制")
	ErrUnsupportedType = errors.New("不支持或伪装的文件类型")
	ErrNotFound        = errors.New("媒体文件不存在")
	ErrInUse           = errors.New("该媒体文件仍被引用，无法删除")
)

type RefInfo struct {
	SourceType string `json:"sourceType"`
	SourceID   int64  `json:"sourceId"`
	Label      string `json:"label"`
	Status     string `json:"status"`
}

type Item struct {
	ID           int64     `json:"id"`
	OriginalName string    `json:"originalName"`
	StoredName   string    `json:"-"`
	MimeType     string    `json:"mimeType"`
	Kind         string    `json:"kind"`
	SizeBytes    int64     `json:"sizeBytes"`
	SHA256       string    `json:"sha256"`
	CreatedAt    string    `json:"createdAt"`
	URL          string    `json:"url"`
	Refs         []RefInfo `json:"refs"`
}

// PublicRefChecker reports whether a non-post source item (memo, page, card, project) is publicly visible.
type PublicRefChecker func(ctx context.Context, sourceType string, sourceID int64) (bool, error)

// Service manages safe uploads, reference lookup, authorization, and deletion locks.
type Service struct {
	store         *store.Store
	now           func() time.Time
	deleteMu      sync.RWMutex
	extraCheckers PublicRefChecker
}

func New(st *store.Store, nowFn func() time.Time) *Service {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Service{store: st, now: nowFn}
}

// SetExtraPublicChecker registers a visibility lookup hook for Phase 2 content types.
func (s *Service) SetExtraPublicChecker(fn PublicRefChecker) {
	s.extraCheckers = fn
}

// DeleteRLock acquires a shared read lock so export ZIP creation prevents concurrent file deletion.
func (s *Service) DeleteRLock() {
	s.deleteMu.RLock()
}

// DeleteRUnlock releases the shared read lock.
func (s *Service) DeleteRUnlock() {
	s.deleteMu.RUnlock()
}

// Upload streams, validates, hashes, and persists an uploaded file safely.
func (s *Service) Upload(ctx context.Context, userID int64, originalName string, r io.Reader) (Item, error) {
	cleanOrig := sanitizeOriginalName(originalName)
	ext := strings.ToLower(filepath.Ext(cleanOrig))
	if ext == "" {
		return Item{}, ErrUnsupportedType
	}

	tmp, err := os.CreateTemp(s.store.UploadDir(), "upload-*.tmp")
	if err != nil {
		return Item{}, fmt.Errorf("media: create temp: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		_ = tmp.Close()
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	limited := io.LimitReader(r, MaxUploadBytes+1)
	var head [512]byte
	headN := 0
	var total int64
	buf := make([]byte, 32*1024)
	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			if headN < len(head) {
				cp := min(n, len(head)-headN)
				copy(head[headN:], buf[:cp])
				headN += cp
			}
			total += int64(n)
			if total > MaxUploadBytes {
				return Item{}, ErrTooLarge
			}
			if _, wErr := tmp.Write(buf[:n]); wErr != nil {
				return Item{}, wErr
			}
			_, _ = hasher.Write(buf[:n])
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return Item{}, readErr
		}
	}
	if total == 0 {
		return Item{}, ErrUnsupportedType
	}
	if err := tmp.Close(); err != nil {
		return Item{}, err
	}

	kind, canonicalMime, ok := validateType(ext, head[:headN])
	if !ok {
		return Item{}, ErrUnsupportedType
	}

	randHex, err := randomHex(16)
	if err != nil {
		return Item{}, err
	}
	storedName := randHex + ext
	finalPath := filepath.Join(s.store.UploadDir(), storedName)
	shaHex := hex.EncodeToString(hasher.Sum(nil))
	nowStr := s.now().UTC().Format(time.RFC3339)

	var insertedID int64
	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO media (user_id, original_name, stored_name, mime_type, kind, size_bytes, sha256, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, userID, cleanOrig, storedName, canonicalMime, kind, total, shaHex, nowStr)
		if err != nil {
			return err
		}
		insertedID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if err := os.Rename(tmpPath, finalPath); err != nil {
			return fmt.Errorf("media: move uploaded file: %w", err)
		}
		cleanupTmp = false
		return nil
	})
	if err != nil {
		if !cleanupTmp {
			_ = os.Remove(finalPath)
		}
		return Item{}, err
	}

	return Item{
		ID:           insertedID,
		OriginalName: cleanOrig,
		StoredName:   storedName,
		MimeType:     canonicalMime,
		Kind:         kind,
		SizeBytes:    total,
		SHA256:       shaHex,
		CreatedAt:    nowStr,
		URL:          fmt.Sprintf("/media/%d", insertedID),
		Refs:         []RefInfo{},
	}, nil
}

// List returns all uploaded media items along with their current content references.
func (s *Service) List(ctx context.Context) ([]Item, error) {
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT id, original_name, stored_name, mime_type, kind, size_bytes, sha256, created_at
		FROM media
		ORDER BY id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]Item, 0)
	byID := make(map[int64]int)
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.OriginalName, &it.StoredName, &it.MimeType, &it.Kind, &it.SizeBytes, &it.SHA256, &it.CreatedAt); err != nil {
			return nil, err
		}
		it.URL = fmt.Sprintf("/media/%d", it.ID)
		it.Refs = []RefInfo{}
		byID[it.ID] = len(items)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}

	refRows, err := s.store.DB().QueryContext(ctx, `
		SELECT mr.media_id, mr.source_type, mr.source_id,
		       COALESCE(p.title, ''), COALESCE(p.visibility, '')
		FROM media_refs mr
		LEFT JOIN posts p ON mr.source_type = 'post' AND mr.source_id = p.id
		ORDER BY mr.source_type, mr.source_id
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = refRows.Close() }()

	for refRows.Next() {
		var mediaID, srcID int64
		var srcType, label, status string
		if err := refRows.Scan(&mediaID, &srcType, &srcID, &label, &status); err != nil {
			return nil, err
		}
		idx, ok := byID[mediaID]
		if !ok {
			continue
		}
		if label == "" {
			label = fmt.Sprintf("%s #%d", srcType, srcID)
		}
		items[idx].Refs = append(items[idx].Refs, RefInfo{
			SourceType: srcType,
			SourceID:   srcID,
			Label:      label,
			Status:     status,
		})
	}
	return items, refRows.Err()
}

// GetByID fetches one media metadata record.
func (s *Service) GetByID(ctx context.Context, id int64) (Item, error) {
	var it Item
	err := s.store.DB().QueryRowContext(ctx, `
		SELECT id, original_name, stored_name, mime_type, kind, size_bytes, sha256, created_at
		FROM media WHERE id = ?
	`, id).Scan(&it.ID, &it.OriginalName, &it.StoredName, &it.MimeType, &it.Kind, &it.SizeBytes, &it.SHA256, &it.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}
	it.URL = fmt.Sprintf("/media/%d", it.ID)
	return it, nil
}

// Delete deletes an unreferenced media item and removes its file from disk.
func (s *Service) Delete(ctx context.Context, id int64) error {
	s.deleteMu.Lock()
	defer s.deleteMu.Unlock()

	var storedName string
	err := s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT stored_name FROM media WHERE id = ?`, id).Scan(&storedName)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		var refCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM media_refs WHERE media_id = ?`, id).Scan(&refCount); err != nil {
			return err
		}
		if refCount > 0 {
			return ErrInUse
		}
		var coverCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM posts WHERE cover_media_id = ?`, id).Scan(&coverCount); err != nil {
			return err
		}
		if coverCount > 0 {
			return ErrInUse
		}

		_, err = tx.ExecContext(ctx, `DELETE FROM media WHERE id = ?`, id)
		return err
	})
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.store.UploadDir(), storedName))
	return nil
}

// CanRead authorizes reading /media/{id} for owners, public references, or unlocked password posts.
func (s *Service) CanRead(ctx context.Context, id int64, isOwner bool, rawUnlockTokens []string) (Item, bool, error) {
	it, err := s.GetByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return Item{}, false, nil
	}
	if err != nil {
		return Item{}, false, err
	}
	if isOwner {
		return it, true, nil
	}

	// Check public post references (either body ref or cover_media_id).
	var pubCount int
	err = s.store.DB().QueryRowContext(ctx, `
		SELECT COUNT(1)
		FROM posts p
		WHERE p.visibility = 'public' AND (
			p.cover_media_id = ?
			OR EXISTS (SELECT 1 FROM media_refs mr WHERE mr.media_id = ? AND mr.source_type = 'post' AND mr.source_id = p.id)
		)
	`, id, id).Scan(&pubCount)
	if err != nil {
		return Item{}, false, err
	}
	if pubCount > 0 {
		return it, true, nil
	}

	// Check non-post references (memos, pages, projects, cards) if registered.
	if s.extraCheckers != nil {
		rows, err := s.store.DB().QueryContext(ctx, `
			SELECT source_type, source_id FROM media_refs
			WHERE media_id = ? AND source_type != 'post'
		`, id)
		if err != nil {
			return Item{}, false, err
		}
		type refPair struct {
			srcType string
			srcID   int64
		}
		var pairs []refPair
		for rows.Next() {
			var p refPair
			if err := rows.Scan(&p.srcType, &p.srcID); err != nil {
				_ = rows.Close()
				return Item{}, false, err
			}
			pairs = append(pairs, p)
		}
		_ = rows.Close()
		for _, p := range pairs {
			ok, err := s.extraCheckers(ctx, p.srcType, p.srcID)
			if err != nil {
				return Item{}, false, err
			}
			if ok {
				return it, true, nil
			}
		}
	}

	// Check unlocked password-protected posts referencing this media.
	if len(rawUnlockTokens) > 0 {
		nowStr := s.now().UTC().Format(time.RFC3339)
		for _, raw := range rawUnlockTokens {
			if raw == "" {
				continue
			}
			tokenHash := auth.HashToken(raw)
			var okCount int
			err := s.store.DB().QueryRowContext(ctx, `
				SELECT COUNT(1)
				FROM post_unlocks u
				JOIN posts p ON p.id = u.post_id
				WHERE u.token_hash = ?
				  AND p.visibility = 'password'
				  AND u.auth_version = p.auth_version
				  AND u.expires_at > ?
				  AND (
					p.cover_media_id = ?
					OR EXISTS (SELECT 1 FROM media_refs mr WHERE mr.media_id = ? AND mr.source_type = 'post' AND mr.source_id = p.id)
				  )
			`, tokenHash, nowStr, id, id).Scan(&okCount)
			if err != nil {
				return Item{}, false, err
			}
			if okCount > 0 {
				return it, true, nil
			}
		}
	}

	return Item{}, false, nil
}

// FilePath returns the on-disk path inside DATA_DIR/uploads for an Item.
func (s *Service) FilePath(it Item) string {
	return filepath.Join(s.store.UploadDir(), filepath.Base(it.StoredName))
}

// SyncRefsTx replaces media_refs for (sourceType, sourceID) with IDs verified to exist in media.
func SyncRefsTx(ctx context.Context, tx *sql.Tx, sourceType string, sourceID int64, mediaIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_refs WHERE source_type = ? AND source_id = ?`, sourceType, sourceID); err != nil {
		return err
	}
	seen := make(map[int64]struct{}, len(mediaIDs))
	for _, id := range mediaIDs {
		if id <= 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM media WHERE id = ?`, id).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO media_refs (media_id, source_type, source_id) VALUES (?, ?, ?)`,
			id, sourceType, sourceID,
		); err != nil {
			return err
		}
	}
	return nil
}

func validateType(ext string, sample []byte) (kind string, canonicalMime string, ok bool) {
	detected := strings.ToLower(strings.Split(http.DetectContentType(sample), ";")[0])

	switch ext {
	case ".png":
		return "image", "image/png", detected == "image/png"
	case ".jpg", ".jpeg":
		return "image", "image/jpeg", detected == "image/jpeg"
	case ".gif":
		return "image", "image/gif", detected == "image/gif"
	case ".webp":
		return "image", "image/webp", detected == "image/webp"
	case ".pdf":
		return "file", "application/pdf", detected == "application/pdf"
	case ".zip":
		return "file", "application/zip", detected == "application/zip"
	case ".gz":
		return "file", "application/gzip", detected == "application/x-gzip" || detected == "application/gzip"
	case ".txt", ".md", ".json":
		// Reject binary or HTML disguised as plain text.
		if !strings.HasPrefix(detected, "text/plain") {
			return "", "", false
		}
		lower := strings.ToLower(string(sample))
		if strings.Contains(lower, "<html") || strings.Contains(lower, "<script") {
			return "", "", false
		}
		return "file", "text/plain; charset=utf-8", true
	default:
		return "", "", false
	}
}

func sanitizeOriginalName(raw string) string {
	base := filepath.Base(strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"))
	base = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || slices.Contains([]rune{'<', '>', ':', '"', '/', '\\', '|', '?', '*'}, r) {
			return '_'
		}
		return r
	}, base)
	if base == "" || base == "." || base == ".." {
		return "upload.bin"
	}
	return base
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
