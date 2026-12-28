// Package adminauth implements the cookie-based admin session used by the
// event-seats API: a signed, expiring session cookie, constant-time password
// comparison, a per-client-IP login throttle and an Origin check for
// state-changing requests.
package adminauth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// CookieName is the name of the admin session cookie.
const CookieName = "es_admin"

// TTL is how long an admin session stays valid.
const TTL = 8 * time.Hour

// Auth holds the admin session key and cookie settings, plus a small login
// throttle keyed by client IP.
type Auth struct {
	enabled      bool
	key          []byte
	secure       bool   // forced Secure when true
	autoSecure   bool   // derive Secure per request when true
	passwordHash []byte // sha256 of the configured admin password
	cookie       string // cookie name
	path         string // where the browser sends it

	*limiter
}

// limiter counts failed logins per client. All realms share one, so trying
// tenants in turn gains nothing.
type limiter struct {
	mu       sync.Mutex
	throttle map[string]*throttleWindow
}

type throttleWindow struct {
	first time.Time
	count int
}

// New builds admin auth. An empty password disables admin access entirely.
// cookieMode is "auto" (Secure when TLS or X-Forwarded-Proto=https), "true"
// or "false".
func New(password, cookieMode string) *Auth {
	if password == "" {
		return &Auth{cookie: CookieName, path: "/", limiter: &limiter{throttle: map[string]*throttleWindow{}}}
	}
	a := &Auth{
		enabled:      true,
		key:          key(password),
		passwordHash: digest(password),
		cookie:       CookieName,
		path:         "/",
		limiter:      &limiter{throttle: map[string]*throttleWindow{}},
	}
	switch cookieMode {
	case "true":
		a.secure = true
	case "false":
		// Secure off.
	default:
		a.autoSecure = true
	}
	return a
}

// Realm returns auth for one tenant. Its sessions use their own key and cookie,
// so a tenant's session opens neither another tenant nor the site. secret is
// the tenant's stored password hash: a new password ends the old sessions.
// The password itself is checked by the caller; without one nobody gets in.
func (a *Auth) Realm(slug, secret, path string) *Auth {
	mac := hmac.New(sha256.New, a.key)
	mac.Write([]byte("tenant\x00" + slug + "\x00" + secret))
	return &Auth{
		enabled:    a.enabled && secret != "",
		key:        mac.Sum(nil),
		secure:     a.secure,
		autoSecure: a.autoSecure,
		cookie:     "es_tenant_" + slug,
		path:       path,
		limiter:    a.limiter,
	}
}

// HasSession reports whether the request carries a valid session.
func (a *Auth) HasSession(r *http.Request, now time.Time) bool {
	cookie, err := r.Cookie(a.cookie)
	return err == nil && a.Valid(cookie.Value, now)
}

// key derives the session HMAC key from the password.
func key(password string) []byte {
	sum := sha256.Sum256([]byte("event-seats-session:" + password))
	return sum[:]
}

// digest is the sha256 of s, used for constant-time password comparison.
func digest(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// sign encodes payload bytes and signs the encoding.
func sign(key []byte, enc string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(enc))
	return enc + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Login writes a signed session cookie onto the response: HttpOnly,
// SameSite=Strict, Max-Age 8h, Secure per the auth configuration.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request, now time.Time) {
	payload := make([]byte, 24) // uint64 expiry + 16 random bytes
	binary.BigEndian.PutUint64(payload, uint64(now.Add(TTL).Unix()))
	if _, err := rand.Read(payload[8:]); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	enc := base64.RawURLEncoding.EncodeToString(payload)
	http.SetCookie(w, &http.Cookie{
		Name:     a.cookie,
		Value:    sign(a.key, enc),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Path:     a.path,
		MaxAge:   int(TTL.Seconds()),
		Secure:   a.CookieSecure(r),
	})
}

// Logout expires the session cookie immediately.
func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     a.cookie,
		Value:    "",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Path:     a.path,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		Secure:   a.CookieSecure(r),
	})
}

// CookieSecure reports whether the session cookie must carry Secure.
func (a *Auth) CookieSecure(r *http.Request) bool {
	if !a.autoSecure {
		return a.secure
	}
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// Valid reports whether a cookie value carries a fresh HMAC-SHA256 signature
// and has not expired at now. A disabled Auth (empty key) never validates, so
// a cookie signed with an empty key can never pass.
func (a *Auth) Valid(value string, now time.Time) bool {
	if !a.enabled {
		return false
	}
	enc, sig, found := strings.Cut(value, ".")
	if !found {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil || len(payload) != 24 {
		return false
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, a.key)
	mac.Write([]byte(enc))
	if !hmac.Equal(mac.Sum(nil), sigBytes) {
		return false
	}
	return now.Unix() < int64(binary.BigEndian.Uint64(payload[:8]))
}

// PasswordMatches compares passwords in constant time over sha256 digests.
func PasswordMatches(expected, provided string) bool {
	return subtle.ConstantTimeCompare(digest(expected), digest(provided)) == 1
}

// CheckPassword reports whether provided is the configured admin password,
// compared in constant time over sha256 digests.
func (a *Auth) CheckPassword(provided string) bool {
	if !a.enabled || a.passwordHash == nil {
		return false
	}
	return subtle.ConstantTimeCompare(a.passwordHash, digest(provided)) == 1
}

// AllowLogin reports whether a login attempt from this client is allowed
// under the per-IP throttle: blocked while the client has recorded
// maxFailures failures within the last minute. It records nothing; successful
// logins must call RecordFailure after a failed password check.
func (a *Auth) AllowLogin(r *http.Request, now time.Time) bool {
	ip := ClientKey(r)
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.throttle[ip]
	if !ok || now.Sub(w.first) >= throttleWindowDuration {
		return true
	}
	return w.count < maxFailures
}

// RecordFailure counts a failed login attempt for this client under the
// per-IP throttle and prunes stale entries when the map grows large.
func (a *Auth) RecordFailure(r *http.Request, now time.Time) {
	ip := ClientKey(r)
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.throttle[ip]
	if !ok || now.Sub(w.first) >= throttleWindowDuration {
		w = &throttleWindow{first: now}
		a.throttle[ip] = w
	}
	w.count++
	if len(a.throttle) > maxThrottleEntries {
		cutoff := now.Add(-throttleWindowDuration)
		for k, win := range a.throttle {
			if win.first.Before(cutoff) {
				delete(a.throttle, k)
			}
		}
	}
}

// maxFailures is the number of failed logins per minute that blocks a client.
const maxFailures = 5

// throttleWindowDuration is the sliding window for the login throttle.
const throttleWindowDuration = time.Minute

// maxThrottleEntries caps the throttle map size; beyond it, stale entries
// (older than throttleWindowDuration) are pruned on the next failure.
const maxThrottleEntries = 1000

// ClientKey picks the throttle key: the first X-Forwarded-For hop when
// present, otherwise the remote address.
func ClientKey(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(first)
	}
	// Without the port: it changes with every connection, and the limits with it.
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// OriginAllowed rejects state-changing requests whose Origin header names a
// different host than the request. A missing Origin is fine.
func OriginAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// SignedCookie builds a valid session cookie value for an explicit expiry.
// It exists so tests can craft valid-but-expired cookies; production code
// should use Auth.Login.
func SignedCookie(password string, expiry time.Time) (string, error) {
	payload := make([]byte, 24)
	binary.BigEndian.PutUint64(payload, uint64(expiry.Unix()))
	if _, err := rand.Read(payload[8:]); err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, key(password))
	mac.Write([]byte(enc))
	return enc + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}
