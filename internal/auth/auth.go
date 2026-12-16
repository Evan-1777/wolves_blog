package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/evan-1777/wolves_blog/internal/store"
)

const (
	SessionCookieName = "wolves_session"
	DefaultSessionTTL = 8 * time.Hour

	rateLimitWindow   = 10 * time.Minute
	rateLimitMaxFails = 5
	// ponytail: single-instance in-memory rate-limit table capped at 4096 entries with lazy expiry.
	rateLimitMaxKeys = 4096

	argonTime    uint32 = 3
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 1
	argonKeyLen  uint32 = 32
)

var (
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	dummyHash, _          = HashPassword("dummy-constant-time-padding-secret")
)

// RateLimitError indicates excessive failed authentication attempts.
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e RateLimitError) Error() string {
	return fmt.Sprintf("auth: rate limited, retry after %ds", int(e.RetryAfter.Seconds())+1)
}

// User represents an owner/author account.
type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// Session represents a verified owner session.
type Session struct {
	ID        string
	User      User
	CSRFToken string
	ExpiresAt time.Time
}

// SessionGrant is returned after successful login or re-auth.
type SessionGrant struct {
	RawToken  string
	CSRFToken string
	ExpiresAt time.Time
	User      User
}

type failBucket struct {
	fails    []time.Time
	lastSeen time.Time
}

// Service handles owner initialization, password hashing, sessions, throttling, and CSRF/origin checks.
type Service struct {
	store          *store.Store
	siteURL        string
	cookieSecure   bool
	trustedProxies []netip.Prefix
	sessionTTL     time.Duration
	now            func() time.Time

	rlMu    sync.Mutex
	buckets map[string]*failBucket
}

// Options configures auth Service behavior.
type Options struct {
	SiteURL        string
	CookieSecure   bool
	TrustedProxies []netip.Prefix
	SessionTTL     time.Duration
	Now            func() time.Time
}

// New creates an auth Service.
func New(st *store.Store, opts Options) *Service {
	ttl := opts.SessionTTL
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Service{
		store:          st,
		siteURL:        strings.TrimSuffix(opts.SiteURL, "/"),
		cookieSecure:   opts.CookieSecure,
		trustedProxies: opts.TrustedProxies,
		sessionTTL:     ttl,
		now:            nowFn,
		buckets:        make(map[string]*failBucket),
	}
}

// HashPassword generates an Argon2id PHC hash with a random 16-byte salt.
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("auth: empty password")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(sum),
	), nil
}

// VerifyPassword verifies a plaintext password against a stored Argon2id PHC string.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	var mem, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &t, &p); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) == 0 {
		return false
	}
	computed := argon2.IDKey([]byte(password), salt, t, mem, p, uint32(len(expected)))
	return subtle.ConstantTimeCompare(computed, expected) == 1
}

// EnsureInitialOwner creates the initial owner when users is empty; if an owner already exists, initial env creds are ignored.
func (s *Service) EnsureInitialOwner(ctx context.Context, username, password string) error {
	var count int
	if err := s.store.DB().QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&count); err != nil {
		return fmt.Errorf("auth: count users: %w", err)
	}
	if count > 0 {
		return nil
	}
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return errors.New("auth: ADMIN_USER and ADMIN_PASS are required to initialize empty database")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	nowStr := s.now().UTC().Format(time.RFC3339)
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		var innerCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&innerCount); err != nil {
			return err
		}
		if innerCount > 0 {
			return nil
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO users (username, password_hash, role, created_at, updated_at) VALUES (?, ?, 'owner', ?, ?)`,
			username, hash, nowStr, nowStr,
		)
		return err
	})
}

// Login validates credentials with throttling and returns a persisted session grant.
func (s *Service) Login(ctx context.Context, clientIP, username, password string) (SessionGrant, error) {
	username = strings.TrimSpace(username)
	keys := s.rateLimitKeys(clientIP, username)
	if retryAfter, limited := s.checkLimited(keys); limited {
		return SessionGrant{}, RateLimitError{RetryAfter: retryAfter}
	}

	var id int64
	var dbUser, dbRole, dbHash string
	err := s.store.DB().QueryRowContext(
		ctx,
		`SELECT id, username, role, password_hash FROM users WHERE username = ?`,
		username,
	).Scan(&id, &dbUser, &dbRole, &dbHash)
	if errors.Is(err, sql.ErrNoRows) {
		// Keep timing uniform across unknown username and wrong password.
		VerifyPassword(password, dummyHash)
		s.recordFailure(keys)
		return SessionGrant{}, ErrInvalidCredentials
	}
	if err != nil {
		return SessionGrant{}, err
	}
	if !VerifyPassword(password, dbHash) {
		s.recordFailure(keys)
		return SessionGrant{}, ErrInvalidCredentials
	}

	s.clearFailures(keys)
	return s.issueSession(ctx, User{ID: id, Username: dbUser, Role: dbRole})
}

func (s *Service) issueSession(ctx context.Context, user User) (SessionGrant, error) {
	rawToken, err := randomToken(32)
	if err != nil {
		return SessionGrant{}, err
	}
	sessionID, err := randomToken(16)
	if err != nil {
		return SessionGrant{}, err
	}
	csrfToken, err := randomToken(24)
	if err != nil {
		return SessionGrant{}, err
	}

	now := s.now().UTC()
	expiresAt := now.Add(s.sessionTTL)
	tokenHash := HashToken(rawToken)

	err = s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		_, _ = tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.Format(time.RFC3339))
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sessions (id, user_id, token_hash, csrf_token, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			sessionID, user.ID, tokenHash, csrfToken, expiresAt.Format(time.RFC3339), now.Format(time.RFC3339),
		)
		return err
	})
	if err != nil {
		return SessionGrant{}, err
	}

	return SessionGrant{
		RawToken:  rawToken,
		CSRFToken: csrfToken,
		ExpiresAt: expiresAt,
		User:      user,
	}, nil
}

// Authenticate verifies a raw session token against non-expired persisted sessions.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (Session, bool, error) {
	if rawToken == "" {
		return Session{}, false, nil
	}
	tokenHash := HashToken(rawToken)
	var sess Session
	var expStr string
	err := s.store.DB().QueryRowContext(ctx, `
		SELECT s.id, u.id, u.username, u.role, s.csrf_token, s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
	`, tokenHash).Scan(&sess.ID, &sess.User.ID, &sess.User.Username, &sess.User.Role, &sess.CSRFToken, &expStr)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	exp, err := time.Parse(time.RFC3339, expStr)
	if err != nil || !s.now().UTC().Before(exp) {
		return Session{}, false, nil
	}
	sess.ExpiresAt = exp
	return sess, true, nil
}

// Revoke removes a session immediately.
func (s *Service) Revoke(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	tokenHash := HashToken(rawToken)
	return s.store.WriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
		return err
	})
}

// NewSessionCookie builds the persisted HttpOnly session cookie.
func (s *Service) NewSessionCookie(rawToken string, expiresAt time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(s.sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
}

// ClearSessionCookie returns an expired cookie that clears the browser session.
func (s *Service) ClearSessionCookie() *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
}

// VerifySameOrigin verifies that Origin (or fallback Referer) matches configured SITE_URL.
func (s *Service) VerifySameOrigin(r *http.Request) bool {
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		return strings.EqualFold(origin, s.siteURL)
	}
	if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
		u, err := url.Parse(ref)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return false
		}
		refOrigin := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
		return refOrigin == s.siteURL
	}
	return false
}

// VerifyCSRF checks same-origin and compares the CSRF token header or supplied token.
func (s *Service) VerifyCSRF(sess Session, r *http.Request, formToken string) bool {
	if !s.VerifySameOrigin(r) {
		return false
	}
	token := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
	if token == "" {
		token = strings.TrimSpace(formToken)
	}
	if token == "" || sess.CSRFToken == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(sess.CSRFToken)) == 1
}

// ClientIP extracts the caller IP, trusting forwarded headers only when RemoteAddr is inside TRUSTED_PROXIES.
func (s *Service) ClientIP(r *http.Request) string {
	remote := parseRemoteAddr(r.RemoteAddr)
	if !remote.IsValid() {
		return "unknown"
	}
	if !s.isTrustedProxy(remote) {
		return remote.String()
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			addr, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
			if err != nil {
				continue
			}
			if !s.isTrustedProxy(addr) {
				return addr.String()
			}
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if addr, err := netip.ParseAddr(xri); err == nil {
			return addr.String()
		}
	}
	return remote.String()
}

func (s *Service) isTrustedProxy(addr netip.Addr) bool {
	for _, pfx := range s.trustedProxies {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

func parseRemoteAddr(raw string) netip.Addr {
	if ap, err := netip.ParseAddrPort(raw); err == nil {
		return ap.Addr().Unmap()
	}
	if a, err := netip.ParseAddr(raw); err == nil {
		return a.Unmap()
	}
	return netip.Addr{}
}

func (s *Service) rateLimitKeys(clientIP, username string) []string {
	keys := []string{"ip:" + clientIP}
	if username != "" {
		keys = append(keys, "user:"+strings.ToLower(username))
	}
	return keys
}

func (s *Service) checkLimited(keys []string) (time.Duration, bool) {
	s.rlMu.Lock()
	defer s.rlMu.Unlock()

	now := s.now()
	cutoff := now.Add(-rateLimitWindow)
	var maxRetry time.Duration
	for _, k := range keys {
		b := s.buckets[k]
		if b == nil {
			continue
		}
		pruned := b.fails[:0]
		for _, ts := range b.fails {
			if ts.After(cutoff) {
				pruned = append(pruned, ts)
			}
		}
		b.fails = pruned
		if len(b.fails) == 0 {
			delete(s.buckets, k)
			continue
		}
		if len(b.fails) >= rateLimitMaxFails {
			retry := b.fails[0].Add(rateLimitWindow).Sub(now)
			if retry > maxRetry {
				maxRetry = retry
			}
		}
	}
	if maxRetry > 0 {
		return maxRetry, true
	}
	return 0, false
}

func (s *Service) recordFailure(keys []string) {
	s.rlMu.Lock()
	defer s.rlMu.Unlock()

	now := s.now()
	cutoff := now.Add(-rateLimitWindow)
	if len(s.buckets) >= rateLimitMaxKeys {
		s.evictExpiredLocked(cutoff)
	}
	for _, k := range keys {
		b := s.buckets[k]
		if b == nil {
			b = &failBucket{}
			s.buckets[k] = b
		}
		pruned := b.fails[:0]
		for _, ts := range b.fails {
			if ts.After(cutoff) {
				pruned = append(pruned, ts)
			}
		}
		b.fails = append(pruned, now)
		b.lastSeen = now
	}
}

func (s *Service) clearFailures(keys []string) {
	s.rlMu.Lock()
	defer s.rlMu.Unlock()
	for _, k := range keys {
		delete(s.buckets, k)
	}
}

func (s *Service) evictExpiredLocked(cutoff time.Time) {
	for k, b := range s.buckets {
		if b.lastSeen.Before(cutoff) {
			delete(s.buckets, k)
		}
	}
	if len(s.buckets) < rateLimitMaxKeys {
		return
	}
	// Evict oldest seen bucket if still at cap.
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, b := range s.buckets {
		if first || b.lastSeen.Before(oldestTime) {
			oldestKey = k
			oldestTime = b.lastSeen
			first = false
		}
	}
	if oldestKey != "" {
		delete(s.buckets, oldestKey)
	}
}

// CheckRateLimit verifies whether any of the keys is currently throttled.
func (s *Service) CheckRateLimit(keys ...string) (time.Duration, bool) {
	return s.checkLimited(keys)
}

// RecordRateFailure records a failed attempt against the provided keys.
func (s *Service) RecordRateFailure(keys ...string) {
	s.recordFailure(keys)
}

// ClearRateFailures resets throttle counters for the provided keys.
func (s *Service) ClearRateFailures(keys ...string) {
	s.clearFailures(keys)
}

// Now returns the configured service clock time in UTC.
func (s *Service) Now() time.Time {
	return s.now().UTC()
}

// CookieSecure reports whether cookies require HTTPS.
func (s *Service) CookieSecure() bool {
	return s.cookieSecure
}

// HashToken hashes raw session or unlock tokens with SHA-256 hex digest.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
