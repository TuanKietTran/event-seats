package httpapi

import (
	"net/http"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/adminauth"
)

// nowFn is swapped in tests to control session expiry.
var nowFn = time.Now

// adminHandler serves the cookie-based admin session endpoints. It holds the
// session auth; a nil auth means admin is disabled.
type adminHandler struct {
	auth *adminauth.Auth
}

type adminLoginRequest struct {
	Password string `json:"password"`
}

// loginHandler serves POST /api/admin/login: 204 + cookie on success, 401 on
// a wrong password, 429 past the per-IP failure throttle, 503 when admin is
// disabled.
func (h *adminHandler) loginHandler(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		writeError(w, http.StatusServiceUnavailable, "admin_disabled", "admin login is disabled")
		return
	}
	now := nowFn()
	if !h.auth.AllowLogin(r, now) {
		writeError(w, http.StatusTooManyRequests, "throttled", "too many failed attempts, try again later")
		return
	}
	var req adminLoginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if !h.auth.CheckPassword(req.Password) {
		// Only failed logins count against the throttle; successful logins
		// must not consume the client's budget.
		h.auth.RecordFailure(r, now)
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return
	}
	h.auth.Login(w, r, now)
	w.WriteHeader(http.StatusNoContent)
}

// logoutHandler serves POST /api/admin/logout: 204 and an expired cookie.
func (h *adminHandler) logoutHandler(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	h.auth.Logout(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// sessionHandler serves GET /api/admin/session: {"admin":true} with a valid
// session, 401 otherwise.
func (h *adminHandler) sessionHandler(w http.ResponseWriter, r *http.Request) {
	if h.auth != nil {
		if cookie, err := r.Cookie(adminauth.CookieName); err == nil && h.auth.Valid(cookie.Value, nowFn()) {
			writeJSON(w, http.StatusOK, map[string]any{"admin": true})
			return
		}
	}
	writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
}

// requireAdmin guards state-changing admin routes with a valid session cookie
// and the cross-origin check.
func (h *adminHandler) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.auth == nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		if !adminauth.OriginAllowed(r) {
			writeError(w, http.StatusForbidden, "forbidden", "cross-origin request rejected")
			return
		}
		if cookie, err := r.Cookie(adminauth.CookieName); err == nil && h.auth.Valid(cookie.Value, nowFn()) {
			next.ServeHTTP(w, r)
			return
		}
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
	})
}

// isAdmin reports whether the request carries a valid admin session cookie.
func (h *adminHandler) isAdmin(r *http.Request) bool {
	if h == nil || h.auth == nil {
		return false
	}
	cookie, err := r.Cookie(adminauth.CookieName)
	return err == nil && h.auth.Valid(cookie.Value, nowFn())
}

// SignedCookie issues a valid session cookie value for the given password
// and expiry. It exists so tests can craft valid-but-expired cookies.
func SignedCookie(password string, expiry time.Time) (string, error) {
	return adminauth.SignedCookie(password, expiry)
}

// newAdminHandler wraps the session auth into the endpoint bundle. The
// password stays in adminauth for comparison; the handler keeps a reference
// to both for login.
func newAdminHandler(auth *adminauth.Auth) *adminHandler {
	if auth == nil {
		return &adminHandler{}
	}
	return &adminHandler{auth: auth}
}

// NewAdminAuth builds admin session auth from the configured password and
// cookie mode ("auto", "true" or "false"). An empty password disables
// admin: login answers 503 and protected routes 401.
func NewAdminAuth(password, cookieMode string) *adminauth.Auth {
	return adminauth.New(password, cookieMode)
}
