package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata"
)

// Config holds validated runtime configuration loaded from environment variables.
type Config struct {
	SiteURL        string
	CookieSecure   bool
	LoginPath      string
	DataDir        string
	ListenAddr     string
	AdminUser      string
	AdminPass      string
	TrustedProxies []netip.Prefix
	SiteLoc        *time.Location
}

var reservedFirstSegments = map[string]struct{}{
	"assets":      {},
	"blog":        {},
	"archive":     {},
	"categories":  {},
	"tags":        {},
	"posts":       {},
	"memos":       {},
	"pages":       {},
	"projects":    {},
	"search":      {},
	"api":         {},
	"media":       {},
	"rss.xml":     {},
	"favicon.ico": {},
	"robots.txt":  {},
	"healthz":     {},
	"admin":       {},
	"login":       {},
	"wp-admin":    {},
	"signin":      {},
	"dashboard":   {},
}

// LoadFromEnv loads and validates runtime configuration from environment variables.
func LoadFromEnv() (Config, error) {
	return Load(os.Getenv)
}

// Load validates configuration from an env lookup function.
func Load(getenv func(string) string) (Config, error) {
	siteRaw := strings.TrimSpace(getenv("SITE_URL"))
	if siteRaw == "" {
		return Config{}, errors.New("config: SITE_URL is required")
	}
	u, err := url.Parse(siteRaw)
	if err != nil {
		return Config{}, errors.New("config: SITE_URL is invalid")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return Config{}, errors.New("config: SITE_URL scheme must be http or https")
	}
	if u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Config{}, errors.New("config: SITE_URL must be an origin root URL without userinfo, query, or fragment")
	}
	if u.Path != "" && u.Path != "/" {
		return Config{}, errors.New("config: SITE_URL must not contain a subpath")
	}
	siteURL := scheme + "://" + strings.ToLower(u.Host)

	loginPath := getenv("LOGIN_PATH")
	if err := validateLoginPath(loginPath); err != nil {
		return Config{}, err
	}

	dataDir := strings.TrimSpace(getenv("DATA_DIR"))
	if dataDir == "" {
		return Config{}, errors.New("config: DATA_DIR is required")
	}

	listenAddr := strings.TrimSpace(getenv("LISTEN_ADDR"))
	if listenAddr == "" {
		listenAddr = ":8080"
	}

	proxies, err := parseTrustedProxies(getenv("TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, err
	}

	tzName := strings.TrimSpace(getenv("SITE_TZ"))
	if tzName == "" {
		tzName = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return Config{}, fmt.Errorf("config: invalid SITE_TZ %q", tzName)
	}

	return Config{
		SiteURL:        siteURL,
		CookieSecure:   scheme == "https",
		LoginPath:      loginPath,
		DataDir:        filepath.Clean(dataDir),
		ListenAddr:     listenAddr,
		AdminUser:      strings.TrimSpace(getenv("ADMIN_USER")),
		AdminPass:      getenv("ADMIN_PASS"),
		TrustedProxies: proxies,
		SiteLoc:        loc,
	}, nil
}

func validateLoginPath(p string) error {
	if p == "" {
		return errors.New("config: LOGIN_PATH is required")
	}
	if !strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return errors.New("config: LOGIN_PATH must start with '/' and not end with '/'")
	}
	if strings.ContainsAny(p, " \t\r\n?#\\") || strings.Contains(p, "//") || strings.Contains(p, "..") {
		return errors.New("config: LOGIN_PATH contains disallowed characters or segments")
	}
	trimmed := strings.TrimPrefix(p, "/")
	seg, _, _ := strings.Cut(trimmed, "/")
	if _, reserved := reservedFirstSegments[strings.ToLower(seg)]; reserved {
		return errors.New("config: LOGIN_PATH conflicts with a reserved route")
	}
	return nil
}

func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for part := range strings.SplitSeq(raw, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			pfx, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("config: invalid TRUSTED_PROXIES prefix %q", item)
			}
			out = append(out, pfx.Masked())
		} else {
			addr, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("config: invalid TRUSTED_PROXIES address %q", item)
			}
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return out, nil
}
