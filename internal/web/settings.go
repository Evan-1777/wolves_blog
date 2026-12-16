package web

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/evan-1777/wolves_blog/internal/store"
)

var ErrInvalidContact = errors.New("维护联系入口仅支持 https 或 mailto 链接")

// SiteSettings mirrors the singleton site_settings row.
type SiteSettings struct {
	IsOpen             bool   `json:"isOpen"`
	SiteTitle          string `json:"siteTitle"`
	SiteSubtitle       string `json:"siteSubtitle"`
	MaintenanceTitle   string `json:"maintenanceTitle"`
	MaintenanceNote    string `json:"maintenanceNote"`
	MaintenanceContact string `json:"maintenanceContact"`
	UpdatedAt          string `json:"updatedAt"`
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
	var isOpen int
	err := st.DB().QueryRowContext(ctx, `
		SELECT is_open, site_title, site_subtitle, maintenance_title, maintenance_note, maintenance_contact, updated_at
		FROM site_settings WHERE id = 1
	`).Scan(&isOpen, &out.SiteTitle, &out.SiteSubtitle, &out.MaintenanceTitle, &out.MaintenanceNote, &out.MaintenanceContact, &out.UpdatedAt)
	if err != nil {
		return SiteSettings{}, err
	}
	out.IsOpen = isOpen != 0
	return out, nil
}

// UpdateSettings validates and updates site_settings atomically.
func UpdateSettings(ctx context.Context, st *store.Store, in SiteSettings) (SiteSettings, error) {
	title := strings.TrimSpace(in.SiteTitle)
	if title == "" {
		title = "Wolves"
	}
	maintTitle := strings.TrimSpace(in.MaintenanceTitle)
	if maintTitle == "" {
		maintTitle = "站点维护中"
	}
	maintNote := strings.TrimSpace(in.MaintenanceNote)
	contact, err := ValidateMaintenanceContact(in.MaintenanceContact)
	if err != nil {
		return SiteSettings{}, err
	}
	subtitle := strings.TrimSpace(in.SiteSubtitle)
	now := time.Now().UTC().Format(time.RFC3339)
	isOpenInt := 0
	if in.IsOpen {
		isOpenInt = 1
	}

	err = st.WriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			UPDATE site_settings
			SET is_open = ?, site_title = ?, site_subtitle = ?, maintenance_title = ?, maintenance_note = ?, maintenance_contact = ?, updated_at = ?
			WHERE id = 1
		`, isOpenInt, title, subtitle, maintTitle, maintNote, contact, now)
		return err
	})
	if err != nil {
		return SiteSettings{}, err
	}
	return GetSettings(ctx, st)
}
