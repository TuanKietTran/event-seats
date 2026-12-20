package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/adminauth"
	"github.com/TuanKietTran/event-seats/api/internal/httpapi"
)

const testPassword = "s3cret-pass"

// newAdminRouter builds a router wired with admin auth (cookie security off
// so tests can assert on cookies without TLS).
func newAdminRouter(t *testing.T, password string) http.Handler {
	t.Helper()
	var auth *adminauth.Auth
	if password != "" {
		auth = httpapi.NewAdminAuth(password, "false")
	}
	return httpapi.NewRouter(nil, nil, func() bool { return false }, nil, auth)
}

func do(t *testing.T, h http.Handler, method, target, body string) *http.Response {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func login(t *testing.T, h http.Handler) *http.Response {
	t.Helper()
	resp := do(t, h, http.MethodPost, "/api/admin/login", `{"password":"`+testPassword+`"}`)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("login status = %d, want 204", resp.StatusCode)
	}
	return resp
}

func sessionCookie(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == "es_admin" {
			return c
		}
	}
	t.Fatal("no es_admin cookie set")
	return nil
}

func TestAdminLoginOK(t *testing.T) {
	h := newAdminRouter(t, testPassword)
	resp := login(t, h)
	cookie := sessionCookie(t, resp)
	if !cookie.HttpOnly {
		t.Error("cookie not HttpOnly")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie SameSite = %v, want Strict", cookie.SameSite)
	}
	if cookie.Path != "/" {
		t.Errorf("cookie path = %q, want /", cookie.Path)
	}
	if cookie.MaxAge != 8*60*60 {
		t.Errorf("cookie MaxAge = %d, want 28800", cookie.MaxAge)
	}
}

func TestAdminLoginWrongPassword(t *testing.T) {
	h := newAdminRouter(t, testPassword)
	resp := do(t, h, http.MethodPost, "/api/admin/login", `{"password":"wrong"}`)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAdminLoginDisabled(t *testing.T) {
	h := newAdminRouter(t, "")
	resp := do(t, h, http.MethodPost, "/api/admin/login", `{"password":"x"}`)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("login status = %d, want 503", resp.StatusCode)
	}
	// Protected writes must be 401 when admin is disabled.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(`{}`)))
	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("disabled POST /api/events = %d, want 401", w.Result().StatusCode)
	}
}

func TestAdminLoginThrottle(t *testing.T) {
	h := newAdminRouter(t, testPassword)
	for i := 0; i < 5; i++ {
		resp := do(t, h, http.MethodPost, "/api/admin/login", `{"password":"wrong"}`)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, resp.StatusCode)
		}
	}
	resp := do(t, h, http.MethodPost, "/api/admin/login", `{"password":"wrong"}`)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("6th attempt status = %d, want 429", resp.StatusCode)
	}
	// A different client IP is not throttled.
	req := httptest.NewRequest(http.MethodPost, "/api/admin/login",
		strings.NewReader(`{"password":"wrong"}`))
	req.RemoteAddr = "9.9.9.9:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("other client status = %d, want 401", w.Result().StatusCode)
	}
}

func TestAdminCookieTamperRejected(t *testing.T) {
	h := newAdminRouter(t, testPassword)
	resp := login(t, h)
	cookie := sessionCookie(t, resp)

	req := httptest.NewRequest(http.MethodGet, "/api/admin/session", nil)
	req.AddCookie(&http.Cookie{Name: "es_admin", Value: cookie.Value + "x"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("tampered cookie status = %d, want 401", w.Result().StatusCode)
	}
}

func TestAdminCookieExpiryRejected(t *testing.T) {
	h := newAdminRouter(t, testPassword)
	value, err := httpapi.SignedCookie(testPassword, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("sign cookie: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/admin/session", nil)
	req.AddCookie(&http.Cookie{Name: "es_admin", Value: value})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("expired cookie status = %d, want 401", w.Result().StatusCode)
	}
}

func TestAdminSessionAndLogout(t *testing.T) {
	h := newAdminRouter(t, testPassword)
	// Session without cookie is 401.
	if resp := do(t, h, http.MethodGet, "/api/admin/session", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session without cookie = %d, want 401", resp.StatusCode)
	}
	resp := login(t, h)
	cookie := sessionCookie(t, resp)

	req := httptest.NewRequest(http.MethodGet, "/api/admin/session", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Result().StatusCode != http.StatusOK {
		t.Fatalf("session with cookie = %d, want 200", w.Result().StatusCode)
	}

	// Logout expires the cookie.
	req = httptest.NewRequest(http.MethodPost, "/api/admin/logout", nil)
	req.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Result().StatusCode != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", w.Result().StatusCode)
	}
	expiredCookie := false
	for _, c := range w.Result().Cookies() {
		if c.Name == "es_admin" && c.MaxAge <= 0 {
			expiredCookie = true
			cookie = c
		}
	}
	if !expiredCookie {
		t.Error("logout did not expire cookie")
	}

	// Session with the expired cookie is 401.
	req = httptest.NewRequest(http.MethodGet, "/api/admin/session", nil)
	req.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("session after logout = %d, want 401", w.Result().StatusCode)
	}
}

func TestAdminProtectedRouteRequiresCookie(t *testing.T) {
	h := newAdminRouter(t, testPassword)
	// POST /api/events without a cookie is 401 (before the store is touched,
	// so no database is needed).
	resp := do(t, h, http.MethodPost, "/api/events", `{"title":"x","capacity":1}`)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /api/events without cookie = %d, want 401", resp.StatusCode)
	}
	// Cross-origin requests are 403.
	req := httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(`{"title":"x"}`))
	req.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Result().StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin = %d, want 403", w.Result().StatusCode)
	}
	// Same-origin with a valid cookie passes the guard (the handler then
	// fails on the missing database, which proves the guard let it through).
	resp = login(t, h)
	cookie := sessionCookie(t, resp)
	req = httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(`{"title":"x"}`))
	req.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if code := w.Result().StatusCode; code != http.StatusInternalServerError && code != http.StatusBadRequest {
		t.Errorf("authenticated POST /api/events = %d, want handler reached (500/400)", code)
	}
}
