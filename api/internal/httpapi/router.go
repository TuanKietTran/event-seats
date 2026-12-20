package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// NewRouter wires all HTTP API endpoints and the embedded web UI.
func NewRouter(pool *pgxpool.Pool, store *registration.Store, queueStarted func() bool, webFS fs.FS) http.Handler {
	r := chi.NewMux()
	r.Use(middleware.Recoverer)

	h := &handler{store: store}

	r.Route("/api", func(api chi.Router) {
		api.Get("/health", Health(pool, queueStarted))
		api.Get("/events", h.listEvents)
		api.Post("/events", h.createEvent)
		api.Patch("/events/{eventID}", h.updateEvent)
		api.Get("/events/{eventID}", h.getEvent)
		api.Post("/events/{eventID}/registrations", h.signup)
		api.Get("/registrations/{registrationID}", h.getRegistration)
		api.Post("/registrations/{registrationID}/cancel", h.cancelRegistration)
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
	store *registration.Store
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
