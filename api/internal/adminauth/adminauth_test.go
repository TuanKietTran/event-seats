package adminauth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/adminauth"
)

const password = "correct-horse"

func TestValidCookie(t *testing.T) {
	a := adminauth.New(password, "false")
	now := time.Now()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/admin/login", nil)
	a.Login(w, r, now)
	var value string
	for _, c := range w.Result().Cookies() {
		if c.Name == adminauth.CookieName {
			value = c.Value
		}
	}
	if value == "" {
		t.Fatal("no cookie issued")
	}
	if !a.Valid(value, now) {
		t.Error("fresh cookie rejected")
	}
	if a.Valid(value, now.Add(adminauth.TTL+time.Minute)) {
		t.Error("cookie valid after TTL")
	}
	if a.Valid(strings.TrimSuffix(value, "x")+"y", now) {
		t.Error("tampered cookie accepted")
	}
	if a.Valid("garbage", now) {
		t.Error("malformed cookie accepted")
	}
}

func TestThrottle(t *testing.T) {
	a := adminauth.New(password, "false")
	now := time.Now()
	r := httptest.NewRequest(http.MethodPost, "/login", nil)
	r.RemoteAddr = "1.2.3.4:5678"
	// Try 5 failed logins - each one records a failure
	// The throttle blocks after 5 failures in the last minute
	for i := 0; i < 5; i++ {
		// Each failed attempt: check AllowLogin then RecordFailure
		// We simulate this pattern
		if !a.AllowLogin(r, now) {
			t.Fatalf("attempt %d denied early", i+1)
		}
		a.RecordFailure(r, now)
	}
	// 6th attempt should be blocked
	if a.AllowLogin(r, now) {
		t.Error("6th attempt allowed - throttle not working")
	}
	// Reset the throttle window by creating a new IP's window
	// (we can't directly access throttle, but we can test with a new request)
	r2 := httptest.NewRequest(http.MethodPost, "/login", nil)
	r2.RemoteAddr = "5.5.5.5:1234"
	// New IP should not be throttled
	if !a.AllowLogin(r2, now) {
		t.Error("new IP denied - throttle should not affect new IP")
	}
	// X-Forwarded-For first hop wins over RemoteAddr test
	r3 := httptest.NewRequest(http.MethodPost, "/login", nil)
	r3.RemoteAddr = "9.9.9.9:1"
	r3.Header.Set("X-Forwarded-For", "8.8.8.8, 7.7.7.7")
	got := adminauth.ClientKey(r3)
	if got != "8.8.8.8" {
		t.Errorf("ClientKey = %q, want 8.8.8.8", got)
	}
}

func TestOriginAllowed(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/events", nil)
	r.Host = "seats.example"
	if !adminauth.OriginAllowed(r) {
		t.Error("missing Origin rejected")
	}
	r.Header.Set("Origin", "https://seats.example")
	if !adminauth.OriginAllowed(r) {
		t.Error("same host rejected")
	}
	r.Header.Set("Origin", "https://evil.example")
	if adminauth.OriginAllowed(r) {
		t.Error("different host accepted")
	}
}

func TestPasswordMatches(t *testing.T) {
	if !adminauth.PasswordMatches("abc", "abc") {
		t.Error("equal passwords rejected")
	}
	if adminauth.PasswordMatches("abc", "abd") {
		t.Error("different passwords accepted")
	}
}

func TestEmptyPasswordRejectsCookies(t *testing.T) {
	// New("", "auto") creates an Auth with enabled=false, so no cookie can ever validate.
	a := adminauth.New("", "auto")
	now := time.Now()
	// A valid-looking cookie signed with an empty key should be rejected
	if a.Valid("dummy-value", now) {
		t.Error("empty-password Auth should reject all cookies")
	}
	// Also reject tampered cookie
	if a.Valid("garbage", now) {
		t.Error("empty-password Auth should reject garbage")
	}
}
