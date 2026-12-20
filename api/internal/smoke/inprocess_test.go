package smoke

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/db/migrations"
	"github.com/TuanKietTran/event-seats/api/internal/httpapi"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// memoryMail is a mail.Sender that keeps what it is asked to send.
type memoryMail struct {
	mu   sync.Mutex
	sent map[string][]string
}

func (m *memoryMail) Send(_ context.Context, to, _ string, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sent == nil {
		m.sent = map[string][]string{}
	}
	m.sent[strings.ToLower(to)] = append(m.sent[strings.ToLower(to)], text)
	return nil
}

func (m *memoryMail) bodies(_ *testing.T, address string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.sent[strings.ToLower(address)]...)
}

func (m *memoryMail) forget(*testing.T) {}

// TestSmokeInProcess runs the whole suite against the real router and a
// throwaway database. Skipped without DATABASE_URL, like the other DB tests.
func TestSmokeInProcess(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	if err := migrations.Apply(ctx, dsn); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := registration.NewStore(pool)

	const password = "smoke-test-password"
	mailbox := &memoryMail{}
	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	handler = httpapi.NewRouterWithOptions(pool, store, func() bool { return true }, nil,
		httpapi.NewAdminAuth(password, "false"),
		httpapi.Options{Mail: mailbox, PublicBaseURL: srv.URL, CancelLinkTTL: time.Hour})

	runSuite(t, config{
		baseURL:       srv.URL,
		adminPassword: password,
		writes:        true,
		mail:          mailbox,
		mailDomain:    "smoke.example",
		mailWait:      5 * time.Second,
		noMailWait:    time.Nanosecond, // the in-memory mailbox is synchronous
	})
}
