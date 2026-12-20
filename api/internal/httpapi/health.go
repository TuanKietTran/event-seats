package httpapi

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Health reports service health. started checks whether the River client is
// running; it may be nil before queue setup.
func Health(pool *pgxpool.Pool, started func() bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unreachable")
			return
		}
		if started != nil && !started() {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "queue not started")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	}
}
