package web

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/evan-1777/wolves_blog/internal/store"
)

var (
	ErrInvalidContact   = errors.New("维护联系入口仅支持 https 或 mailto 链接")
	ErrInvalidPageScale = errors.New("页面缩放仅支持 80% 至 120% 的 5% 档位")
)

// SiteSettings mirrors the singleton site_settings row.
type SiteSettings struct {
	IsOpen             bool   `json:"isOpen"`
	SiteTitle          string `json:"siteTitle"`
	SiteSubtitle       string `json:"siteSubtitle"`
	MaintenanceTitle   string `json:"maintenanceTitle"`
	MaintenanceNote    string `json:"maintenanceNote"`
	MaintenanceContact string `json:"maintenanceContact"`
	CodeWrap           bool   `json:"codeWrap"`
	PageScale          int    `json:"pageScale"`
	ShowMemos          bool   `json:"showMemos"`
	UpdatedAt          string `json:"updatedAt"`
}

// PageZoom returns the validated CSS zoom factor for public pages.
func (s SiteSettings) PageZoom() string {
	if s.PageScale < 80 || s.PageScale > 120 || s.PageScale%5 != 0 {
		return "1"
	}
	return strconv.FormatFloat(float64(s.PageScale)/100, 'f', 2, 64)
}

// settingsPatch distinguishes omitted JSON fields from explicit zero values.
type settingsPatch struct {
	IsOpen             *bool   `json:"isOpen"`
	SiteTitle          *string `json:"siteTitle"`
	SiteSubtitle       *string `json:"siteSubtitle"`
	MaintenanceTitle   *string `json:"maintenanceTitle"`
	MaintenanceNote    *string `json:"maintenanceNote"`
	MaintenanceContact *string `json:"maintenanceContact"`
	CodeWrap           *bool   `json:"codeWrap"`
	PageScale          *int    `json:"pageScale"`
	ShowMemos          *bool   `json:"showMemos"`
}

// ValidateMaintenanceContact ensures contact is empty or an https / mailto URI.
func ValidateMaintenanceContact(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.ContainsAny(raw, " \t\r\n<>\"'") {
		return "", ErrInvalidContact
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", ErrInvalidContact
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		if u.Host == "" {
			return "", ErrInvalidContact
		}
		return raw, nil
	case "mailto":
		addr := u.Opaque
		if addr == "" || !strings.Contains(addr, "@") {
			return "", ErrInvalidContact
		}
		return raw, nil
	default:
		return "", ErrInvalidContact
	}
}

// GetSettings loads the current site_settings singleton.
func GetSettings(ctx context.Context, st *store.Store) (SiteSettings, error) {
	var out SiteSettings
	var isOpen, codeWrap, showMemos int
	err := st.DB().QueryRowContext(ctx, `
		SELECT is_open, site_title, site_subtitle, maintenance_title, maintenance_note,
		       maintenance_contact, code_wrap, page_scale, show_memos, updated_at
		FROM site_settings WHERE id = 1
	`).Scan(
		&isOpen, &out.SiteTitle, &out.SiteSubtitle, &out.MaintenanceTitle, &out.MaintenanceNote,
		&out.MaintenanceContact, &codeWrap, &out.PageScale, &showMemos, &out.UpdatedAt,
	)
	if err != nil {
		return SiteSettings{}, err
	}
	out.IsOpen = isOpen != 0
	out.CodeWrap = codeWrap != 0
	out.ShowMemos = showMemos != 0
	return out, nil
}

// UpdateSettings applies a complete settings payload for existing callers.
func UpdateSettings(ctx context.Context, st *store.Store, in SiteSettings) (SiteSettings, error) {
	patch := settingsPatch{
		IsOpen:             &in.IsOpen,
		SiteTitle:          &in.SiteTitle,
		SiteSubtitle:       &in.SiteSubtitle,
		MaintenanceTitle:   &in.MaintenanceTitle,
		MaintenanceNote:    &in.MaintenanceNote,
		MaintenanceContact: &in.MaintenanceContact,
		CodeWrap:           &in.CodeWrap,
		ShowMemos:          &in.ShowMemos,
	}
	if in.PageScale != 0 {
		patch.PageScale = &in.PageScale
	}
	return applySettingsPatch(ctx, st, patch)
}

func updateSettings(ctx context.Context, st *store.Store, patch settingsPatch) (SiteSettings, error) {
	return applySettingsPatch(ctx, st, patch)
}

func applySettingsPatch(ctx context.Context, st *store.Store, patch settingsPatch) (SiteSettings, error) {
	if patch.PageScale != nil {
		v := *patch.PageScale
		if v < 80 || v > 120 || v%5 != 0 {
			return SiteSettings{}, ErrInvalidPageScale
		}
	}
	var contact *string
	if patch.MaintenanceContact != nil {
		validated, err := ValidateMaintenanceContact(*patch.MaintenanceContact)
		if err != nil {
			return SiteSettings{}, err
		}
		contact = &validated
	}

	now := time.Now().UTC().Format(time.RFC3339)
	var out SiteSettings
	err := st.WriteTx(ctx, func(tx *sql.Tx) error {
		var isOpen, codeWrap, showMemos int
		if err := tx.QueryRowContext(ctx, `
			SELECT is_open, site_title, site_subtitle, maintenance_title, maintenance_note,
			       maintenance_contact, code_wrap, page_scale, show_memos, updated_at
			FROM site_settings WHERE id = 1
		`).Scan(
			&isOpen, &out.SiteTitle, &out.SiteSubtitle, &out.MaintenanceTitle, &out.MaintenanceNote,
			&out.MaintenanceContact, &codeWrap, &out.PageScale, &showMemos, &out.UpdatedAt,
		); err != nil {
			return err
		}
		out.IsOpen = isOpen != 0
		out.CodeWrap = codeWrap != 0
		out.ShowMemos = showMemos != 0

		if patch.IsOpen != nil {
			out.IsOpen = *patch.IsOpen
		}
		if patch.SiteTitle != nil {
			out.SiteTitle = strings.TrimSpace(*patch.SiteTitle)
			if out.SiteTitle == "" {
				out.SiteTitle = "Wolves"
			}
		}
		if patch.SiteSubtitle != nil {
			out.SiteSubtitle = strings.TrimSpace(*patch.SiteSubtitle)
		}
		if patch.MaintenanceTitle != nil {
			out.MaintenanceTitle = strings.TrimSpace(*patch.MaintenanceTitle)
			if out.MaintenanceTitle == "" {
				out.MaintenanceTitle = "站点维护中"
			}
		}
		if patch.MaintenanceNote != nil {
			out.MaintenanceNote = strings.TrimSpace(*patch.MaintenanceNote)
		}
		if contact != nil {
			out.MaintenanceContact = *contact
		}
		if patch.CodeWrap != nil {
			out.CodeWrap = *patch.CodeWrap
		}
		if patch.PageScale != nil {
			out.PageScale = *patch.PageScale
		}
		if patch.ShowMemos != nil {
			out.ShowMemos = *patch.ShowMemos
		}
		out.UpdatedAt = now

		isOpenInt := 0
		if out.IsOpen {
			isOpenInt = 1
		}
		codeWrapInt := 0
		if out.CodeWrap {
			codeWrapInt = 1
		}
		showMemosInt := 0
		if out.ShowMemos {
			showMemosInt = 1
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE site_settings
			SET is_open = ?, site_title = ?, site_subtitle = ?, maintenance_title = ?,
			    maintenance_note = ?, maintenance_contact = ?, code_wrap = ?, page_scale = ?, show_memos = ?, updated_at = ?
			WHERE id = 1
		`, isOpenInt, out.SiteTitle, out.SiteSubtitle, out.MaintenanceTitle,
			out.MaintenanceNote, out.MaintenanceContact, codeWrapInt, out.PageScale, showMemosInt, now)
		return err
	})
	if err != nil {
		return SiteSettings{}, err
	}
	return out, nil
}
