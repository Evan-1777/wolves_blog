package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/evan-1777/wolves_blog/internal/store"
)

func TestAuthLifecycleThrottlingAndCSRF(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	svc := New(st, Options{
		SiteURL:      "https://blog.example.com",
		CookieSecure: true,
		TrustedProxies: []netip.Prefix{
			netip.MustParsePrefix("127.0.0.1/32"),
		},
		Now: func() time.Time { return now },
	})

	// Empty DB requires initial credentials.
	if err := svc.EnsureInitialOwner(context.Background(), "", ""); err == nil {
		t.Fatalf("expected error when initializing empty DB without creds")
	}
	if err := svc.EnsureInitialOwner(context.Background(), "evan", "s3cret-pass"); err != nil {
		t.Fatalf("init owner: %v", err)
	}

	// Verify DB does not store plaintext password.
	var storedHash string
	if err := st.DB().QueryRow(`SELECT password_hash FROM users WHERE username = 'evan'`).Scan(&storedHash); err != nil {
		t.Fatalf("query hash: %v", err)
	}
	if strings.Contains(storedHash, "s3cret-pass") || !strings.HasPrefix(storedHash, "$argon2id$") {
		t.Fatalf("unexpected password hash: %q", storedHash)
	}

	// Existing owner allows empty env creds and does not reset password.
	if err := svc.EnsureInitialOwner(context.Background(), "", ""); err != nil {
		t.Fatalf("re-run EnsureInitialOwner with empty creds: %v", err)
	}
	if err := svc.EnsureInitialOwner(context.Background(), "evan", "different-pass"); err != nil {
		t.Fatalf("re-run EnsureInitialOwner with different creds: %v", err)
	}

	// Wrong username vs wrong password return identical error.
	_, errWrongUser := svc.Login(context.Background(), "203.0.113.10", "nobody", "bad")
	_, errWrongPass := svc.Login(context.Background(), "203.0.113.10", "evan", "bad")
	if !errors.Is(errWrongUser, ErrInvalidCredentials) || !errors.Is(errWrongPass, ErrInvalidCredentials) || errWrongUser.Error() != errWrongPass.Error() {
		t.Fatalf("expected uniform invalid credentials error: user=%v pass=%v", errWrongUser, errWrongPass)
	}

	// 3 more failures from same IP reach 5 within 10 minutes -> 6th returns RateLimitError.
	for i := 0; i < 3; i++ {
		_, _ = svc.Login(context.Background(), "203.0.113.10", "evan", "bad")
	}
	_, errLimited := svc.Login(context.Background(), "203.0.113.10", "evan", "s3cret-pass")
	var rlErr RateLimitError
	if !errors.As(errLimited, &rlErr) || rlErr.RetryAfter <= 0 {
		t.Fatalf("expected rate limit error, got %v", errLimited)
	}

	// Advancing clock past 10m restores login.
	now = now.Add(11 * time.Minute)
	grant, err := svc.Login(context.Background(), "203.0.113.10", "evan", "s3cret-pass")
	if err != nil {
		t.Fatalf("login after cooldown failed: %v", err)
	}

	// Cookie flags follow https:// SITE_URL.
	ck := svc.NewSessionCookie(grant.RawToken, grant.ExpiresAt)
	if !ck.Secure || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", ck)
	}

	// Authenticate active session & verify CSRF/SameOrigin.
	sess, ok, err := svc.Authenticate(context.Background(), grant.RawToken)
	if err != nil || !ok {
		t.Fatalf("expected active session, ok=%v err=%v", ok, err)
	}
	crossOriginReq := httptest.NewRequest(http.MethodPost, "/portal/api/settings", nil)
	crossOriginReq.Header.Set("Origin", "https://evil.example")
	crossOriginReq.Header.Set("X-CSRF-Token", grant.CSRFToken)
	if svc.VerifyCSRF(sess, crossOriginReq, "") {
		t.Fatalf("cross-origin request must be rejected")
	}
	sameOriginReq := httptest.NewRequest(http.MethodPost, "/portal/api/settings", nil)
	sameOriginReq.Header.Set("Origin", "https://blog.example.com")
	sameOriginReq.Header.Set("X-CSRF-Token", grant.CSRFToken)
	if !svc.VerifyCSRF(sess, sameOriginReq, "") {
		t.Fatalf("same-origin valid CSRF request rejected")
	}

	// Trusted proxy header parsing vs untrusted spoofing.
	untrustedReq := httptest.NewRequest(http.MethodPost, "/", nil)
	untrustedReq.RemoteAddr = "198.51.100.5:4321"
	untrustedReq.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := svc.ClientIP(untrustedReq); got != "198.51.100.5" {
		t.Fatalf("untrusted proxy spoof accepted: %s", got)
	}
	trustedReq := httptest.NewRequest(http.MethodPost, "/", nil)
	trustedReq.RemoteAddr = "127.0.0.1:4321"
	trustedReq.Header.Set("X-Forwarded-For", "198.51.100.9, 127.0.0.1")
	if got := svc.ClientIP(trustedReq); got != "198.51.100.9" {
		t.Fatalf("trusted proxy client IP wrong: %s", got)
	}

	// Revocation invalidates old credential immediately.
	if err := svc.Revoke(context.Background(), grant.RawToken); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, ok, _ := svc.Authenticate(context.Background(), grant.RawToken); ok {
		t.Fatalf("revoked token still authenticated")
	}

	// Expiry check.
	grant2, err := svc.Login(context.Background(), "203.0.113.10", "evan", "s3cret-pass")
	if err != nil {
		t.Fatalf("second login failed: %v", err)
	}
	now = now.Add(9 * time.Hour)
	if _, ok, _ := svc.Authenticate(context.Background(), grant2.RawToken); ok {
		t.Fatalf("expired token still authenticated")
	}
}
