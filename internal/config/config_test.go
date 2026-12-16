package config

import (
	"strings"
	"testing"
)

func TestLoadValidation(t *testing.T) {
	base := map[string]string{
		"SITE_URL":   "https://Blog.Example.com:8443/",
		"LOGIN_PATH": "/portal-gate",
		"DATA_DIR":   "/tmp/wolves-data",
	}
	envFrom := func(overrides map[string]string) func(string) string {
		m := make(map[string]string, len(base))
		for k, v := range base {
			m[k] = v
		}
		for k, v := range overrides {
			m[k] = v
		}
		return func(k string) string { return m[k] }
	}

	cfg, err := Load(envFrom(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.SiteURL != "https://blog.example.com:8443" {
		t.Fatalf("unexpected SiteURL: %s", cfg.SiteURL)
	}
	if !cfg.CookieSecure {
		t.Fatalf("expected CookieSecure=true for https")
	}

	httpCfg, err := Load(envFrom(map[string]string{"SITE_URL": "http://127.0.0.1:8080"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if httpCfg.CookieSecure {
		t.Fatalf("expected CookieSecure=false for http")
	}

	cases := []struct {
		name      string
		overrides map[string]string
		secretVal string
	}{
		{"missing site_url", map[string]string{"SITE_URL": ""}, ""},
		{"site_url subpath", map[string]string{"SITE_URL": "https://example.com/sub"}, ""},
		{"site_url query", map[string]string{"SITE_URL": "https://example.com?a=1"}, ""},
		{"missing login_path", map[string]string{"LOGIN_PATH": ""}, ""},
		{"login_path trailing slash", map[string]string{"LOGIN_PATH": "/secret-gate/"}, "/secret-gate/"},
		{"login_path reserved /admin", map[string]string{"LOGIN_PATH": "/admin"}, ""},
		{"login_path reserved prefix", map[string]string{"LOGIN_PATH": "/api/secret"}, ""},
		{"login_path reserved /blog", map[string]string{"LOGIN_PATH": "/blog"}, ""},
		{"missing data_dir", map[string]string{"DATA_DIR": ""}, ""},
		{"bad trusted proxy", map[string]string{"TRUSTED_PROXIES": "not-an-ip"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(envFrom(tc.overrides))
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			if tc.secretVal != "" && strings.Contains(err.Error(), tc.secretVal) {
				t.Fatalf("error leaked secret value: %v", err)
			}
		})
	}
}
