package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/adminauth"
	"github.com/TuanKietTran/event-seats/api/internal/mail"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// NewRouter wires all HTTP API endpoints and the embedded web UI.
// admin provides the admin session cookie authentication; a nil admin
// disables admin access (login 503, protected writes 401).
func NewRouter(pool *pgxpool.Pool, store *registration.Store, queueStarted func() bool, webFS fs.FS, admin *adminauth.Auth) http.Handler {
	return NewRouterWithOptions(pool, store, queueStarted, webFS, admin, Options{})
}

// Options carries the cancel-link mail wiring. Zero values mean mail
// disabled, http://localhost:8080 links and a 1h link TTL.
type Options struct {
	Mail          mail.Sender
	PublicBaseURL string
	CancelLinkTTL time.Duration
}

// NewRouterWithOptions is NewRouter with explicit cancel-link options.
func NewRouterWithOptions(pool *pgxpool.Pool, store *registration.Store, queueStarted func() bool, webFS fs.FS, admin *adminauth.Auth, opts Options) http.Handler {
	r := chi.NewMux()
	r.Use(middleware.Recoverer)

	if opts.Mail == nil {
		opts.Mail, _ = mail.NewSender("", "")
	}
	if opts.PublicBaseURL == "" {
		opts.PublicBaseURL = "http://localhost:8080"
	}
	if opts.CancelLinkTTL <= 0 {
		opts.CancelLinkTTL = time.Hour
	}
	h := &handler{
		store:         store,
		mail:          opts.Mail,
		publicBaseURL: strings.TrimRight(opts.PublicBaseURL, "/"),
		cancelLinkTTL: opts.CancelLinkTTL,
		cancelLimiter: newIPLimiter(10, time.Minute),
		// Generous enough for a family behind one address, tight enough that
		// one script cannot hold a whole hall or guess codes.
		holdLimiter:    newIPLimiter(30, time.Minute),
		voucherLimiter: newIPLimiter(20, time.Minute),
	}
	ah := newAdminHandler(admin)
	h.admin = ah

	r.Route("/api", func(api chi.Router) {
		api.Get("/health", Health(pool, queueStarted))
		api.Route("/admin", func(adm chi.Router) {
			adm.Post("/login", ah.loginHandler)
			adm.Post("/logout", ah.logoutHandler)
			adm.Get("/session", ah.sessionHandler)
		})
		api.Get("/events", h.listEvents)
		api.With(ah.requireAdmin).Post("/events", h.createEvent)
		api.With(ah.requireAdmin).Patch("/events/{eventID}", h.updateEvent)
		api.Get("/events/{eventID}", h.getEvent)
		api.Post("/events/{eventID}/holds", h.createHold)
		api.Post("/events/{eventID}/registrations", h.signup)
		api.Delete("/holds/{token}", h.releaseHold)

		api.Get("/templates", h.listTemplates)
		api.With(ah.requireAdmin).Put("/templates/{key}", h.saveTemplate)
		api.With(ah.requireAdmin).Delete("/templates/{key}", h.deleteTemplate)

		api.Post("/events/{eventID}/voucher-quote", h.quoteVoucher)
		api.With(ah.requireAdmin).Get("/events/{eventID}/voucher-sheet", h.voucherSheet)
		api.With(ah.requireAdmin).Get("/vouchers", h.listVouchers)
		api.With(ah.requireAdmin).Post("/vouchers", h.createVoucher)
		api.With(ah.requireAdmin).Patch("/vouchers/{voucherID}", h.updateVoucher)

		api.Post("/events/{eventID}/cancel-link", h.requestCancelLinkByEvent)
		api.Get("/registrations/{registrationID}", h.getRegistration)
		api.With(ah.requireAdmin).Post("/registrations/{registrationID}/cancel", h.cancelRegistration)
		api.Post("/registrations/{registrationID}/cancel-link", h.requestCancelLink)
		api.Get("/cancel-link/{token}", h.getCancelLink)
		api.Post("/cancel-link/{token}/confirm", h.confirmCancelLink)
		api.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "route not found")
		})
	})

	if webFS != nil {
		r.NotFound(spaHandler(webFS))
	}

	return r
}

type handler struct {
	store         *registration.Store
	mail          mail.Sender
	publicBaseURL string
	cancelLinkTTL time.Duration
	cancelLimiter *ipLimiter

	holdLimiter    *ipLimiter
	voucherLimiter *ipLimiter
	admin          *adminHandler
}

func parseIDParam(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	raw := chi.URLParam(r, name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid "+name)
		return 0, false
	}
	return id, true
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON request body")
	}
	return nil
}

func spaHandler(webFS fs.FS) http.HandlerFunc {
	fileServer := http.FileServer(http.FS(webFS))
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}
		if info, err := fs.Stat(webFS, clean); err == nil && !info.IsDir() {
			if clean == `sw.js` {
				// The worker script itself must revalidate so updates are
				// picked up promptly; it controls the whole origin.
				w.Header().Set(`Cache-Control`, `no-cache`)
				w.Header().Set(`Service-Worker-Allowed`, `/`)
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		// SPA fallback to index.html for client-side routes.
		if _, err := fs.Stat(webFS, "index.html"); err != nil {
			http.NotFound(w, r)
			return
		}
		index, err := fs.ReadFile(webFS, "index.html")
		if err != nil {
			http.Error(w, "failed to load app", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(index)
		}
	}
}
