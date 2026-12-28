package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TuanKietTran/event-seats/api/internal/adminauth"
	"github.com/TuanKietTran/event-seats/api/internal/mail"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// ipLimiter is a small in-memory sliding-window limiter keyed by client IP.
type ipLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
}

func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{limit: limit, window: window, hits: make(map[string][]time.Time)}
}

func (l *ipLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	kept := l.hits[ip][:0]
	for _, at := range l.hits[ip] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= l.limit {
		l.hits[ip] = kept
		return false
	}
	l.hits[ip] = append(kept, now)
	// Drop stale entries so the map cannot grow without bound.
	if len(l.hits) > 1000 {
		for k, times := range l.hits {
			if len(times) == 0 || !times[len(times)-1].After(cutoff) {
				delete(l.hits, k)
			}
		}
	}
	return true
}

// clientIP returns the limiter key for the request: the first
// X-Forwarded-For hop when present, else the remote address (same key the
// admin login throttle uses).
func clientIP(r *http.Request) string {
	return adminauth.ClientKey(r)
}

type cancelLinkRequest struct {
	Email string `json:"email"`
}

// requestCancelLink always answers 202 so it cannot enumerate registrations
// or emails. A link is emailed to the stored address only when the supplied
// email matches an active registration. Tokens and links are never logged.
func (h *handler) requestCancelLink(w http.ResponseWriter, r *http.Request) {
	accepted := func() {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "accepted"})
	}
	if !h.cancelLimiter.allow(clientIP(r), time.Now()) {
		accepted()
		return
	}
	regID, err := strconv.ParseInt(chi.URLParam(r, "registrationID"), 10, 64)
	if err != nil || regID <= 0 || h.stores == nil {
		accepted()
		return
	}
	var req cancelLinkRequest
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)

	token, storedEmail, created, err := h.db(r).RequestCancelLink(r.Context(), regID, req.Email, h.cancelLinkTTL)
	if err != nil {
		slog.Error("request cancel link", "registration_id", regID, "error", err)
		accepted()
		return
	}
	if created {
		link := h.publicBaseURL + h.site(r).base + "/cancel?token=" + url.QueryEscape(token)
		text := "Use this link to cancel your seat:\n\n" + link +
			"\n\nThe link works once and expires soon. If you did not ask for it, ignore this email.\n"
		if err := h.mail.Send(r.Context(), storedEmail, "Cancel your seat", text); err != nil && !errors.Is(err, mail.ErrDisabled) {
			slog.Error("send cancel link", "registration_id", regID, "error", err)
		}
	}
	accepted()
}

// getCancelLink is prefetch-safe: it reports the registration without
// consuming the token.
func (h *handler) getCancelLink(w http.ResponseWriter, r *http.Request) {
	info, err := h.db(r).CancelLinkInfo(r.Context(), chi.URLParam(r, "token"))
	if errors.Is(err, registration.ErrCancelTokenGone) {
		writeError(w, http.StatusGone, "gone", "cancel link is no longer valid")
		return
	}
	if err != nil {
		slog.Error("cancel link info", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "failed to load cancel link")
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (h *handler) confirmCancelLink(w http.ResponseWriter, r *http.Request) {
	reg, err := h.db(r).ConfirmCancelLink(r.Context(), chi.URLParam(r, "token"))
	if errors.Is(err, registration.ErrCancelTokenGone) {
		writeError(w, http.StatusGone, "gone", "cancel link is no longer valid")
		return
	}
	if errors.Is(err, registration.ErrInvalidTransition) {
		writeError(w, http.StatusConflict, "invalid_transition", err.Error())
		return
	}
	if err != nil {
		slog.Error("confirm cancel link", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "failed to cancel registration")
		return
	}
	writeJSON(w, http.StatusOK, reg)
}

// requestCancelLinkByEvent is the public "email me a cancel link" entry: the
// visitor names the event and the signup email, never a registration id. Like
// requestCancelLink it always answers 202.
func (h *handler) requestCancelLinkByEvent(w http.ResponseWriter, r *http.Request) {
	accepted := func() {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "accepted"})
	}
	if !h.cancelLimiter.allow(clientIP(r), time.Now()) {
		accepted()
		return
	}
	eventID, err := strconv.ParseInt(chi.URLParam(r, "eventID"), 10, 64)
	if err != nil || eventID <= 0 || h.stores == nil {
		accepted()
		return
	}
	var req cancelLinkRequest
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)

	token, storedEmail, created, err := h.db(r).RequestCancelLinkByEmail(r.Context(), eventID, req.Email, h.cancelLinkTTL)
	if err != nil {
		slog.Error("request cancel link by event", "event_id", eventID, "error", err)
		accepted()
		return
	}
	if created {
		link := h.publicBaseURL + h.site(r).base + "/cancel?token=" + url.QueryEscape(token)
		text := "Use this link to cancel your seat:\n\n" + link +
			"\n\nThe link works once and expires soon. If you did not ask for it, ignore this email.\n"
		if err := h.mail.Send(r.Context(), storedEmail, "Cancel your seat", text); err != nil && !errors.Is(err, mail.ErrDisabled) {
			slog.Error("send cancel link", "event_id", eventID, "error", err)
		}
	}
	accepted()
}
