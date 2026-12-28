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

// login serves POST /api/admin/login: 204 + cookie on success, 401 on
// a wrong password, 429 past the per-IP failure throttle, 503 when admin is
// disabled.
func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	site := h.site(r)
	auth, check := h.admin.auth, h.admin.auth.CheckPassword
	if site.auth != nil {
		auth, check = site.auth, site.tenant.CheckPassword
	}
	if auth == nil {
		writeError(w, http.StatusServiceUnavailable, "admin_disabled", "admin login is disabled")
		return
	}
	now := nowFn()
	if !auth.AllowLogin(r, now) {
		writeError(w, http.StatusTooManyRequests, "throttled", "too many failed attempts, try again later")
		return
	}
	var req adminLoginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if !check(req.Password) {
		// Only failed logins count against the throttle; successful logins
		// must not consume the client's budget.
		auth.RecordFailure(r, now)
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return
	}
	auth.Login(w, r, now)
	w.WriteHeader(http.StatusNoContent)
}

// logout serves POST /api/admin/logout: 204 and an expired cookie.
func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if h.admin.auth == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	// On a tenant's site this ends both ways of being signed in there.
	if auth := h.site(r).auth; auth != nil {
		auth.Logout(w, r)
	}
	h.admin.auth.Logout(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// session serves GET /api/admin/session: {"admin":true} with a valid
// session, 401 otherwise.
func (h *handler) session(w http.ResponseWriter, r *http.Request) {
	if h.isAdmin(r) {
		// owner: may also manage tenants.
		writeJSON(w, http.StatusOK, map[string]any{"admin": true, "owner": h.isOwner(r)})
		return
	}
	writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
}

// requireAdmin guards state-changing admin routes with a valid session cookie
// and the cross-origin check.
func (h *handler) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.admin.auth == nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		if !adminauth.OriginAllowed(r) {
			writeError(w, http.StatusForbidden, "forbidden", "cross-origin request rejected")
			return
		}
		if h.isAdmin(r) {
			next.ServeHTTP(w, r)
			return
		}
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
	})
}

// isOwner reports whether the request carries the site owner's session.
func (h *handler) isOwner(r *http.Request) bool {
	return h.admin.auth != nil && h.admin.auth.HasSession(r, nowFn())
}

// isAdmin reports whether the caller may manage the request's tenant: its own
// admin, or the site owner.
func (h *handler) isAdmin(r *http.Request) bool {
	auth := h.site(r).auth
	return h.isOwner(r) || (auth != nil && auth.HasSession(r, nowFn()))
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
