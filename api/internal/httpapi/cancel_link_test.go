package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/db/migrations"
	"github.com/TuanKietTran/event-seats/api/internal/httpapi"
	"github.com/TuanKietTran/event-seats/api/internal/mail"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// fakeSender records every Send call.
type fakeSender struct{ to, subject, body []string }

func (f *fakeSender) Send(_ context.Context, to, subject, body string) error {
	f.to = append(f.to, to)
	f.subject = append(f.subject, subject)
	f.body = append(f.body, body)
	return nil
}

var _ mail.Sender = (*fakeSender)(nil)

// cancelFixture returns a router wired with a real store, a fake mail
// sender, admin auth, plus one confirmed registration. It skips without
// DATABASE_URL.
func cancelFixture(t *testing.T) (http.Handler, *fakeSender, *pgxpool.Pool, *registration.Store, int64) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	if err := migrations.Apply(ctx, url); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect pool: %v", err)
	}
	store := registration.NewStore(pool)

	ev, err := store.CreateEvent(ctx, fmt.Sprintf("Cancel Link E2E %d", time.Now().UnixNano()), time.Now().UTC().Add(24*time.Hour), 5, registration.CreateOptions{})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}
	reg, err := store.Signup(ctx, ev.ID, "Alice", "alice@example.com")
	if err != nil {
		t.Fatalf("signup: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM registrations WHERE id = $1`, reg.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, ev.ID)
		pool.Close()
	})

	sender := &fakeSender{}
	auth := httpapi.NewAdminAuth(testPassword, "false")
	h := httpapi.NewRouterWithOptions(pool, store, func() bool { return true }, nil, auth, httpapi.Options{
		Mail:          sender,
		PublicBaseURL: "http://base.example/",
		CancelLinkTTL: time.Hour,
	})
	return h, sender, pool, store, reg.ID
}

func TestCancelRouteRequiresAdmin(t *testing.T) {
	h, _, _, _, regID := cancelFixture(t)

	// Anonymous cancel is link-only.
	resp := do(t, h, http.MethodPost, fmt.Sprintf("/api/registrations/%d/cancel", regID), "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous cancel = %d, want 401", resp.StatusCode)
	}

	// Admin cookie reaches the handler.
	resp = login(t, h)
	cookie := sessionCookie(t, resp)
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/registrations/%d/cancel", regID), nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if got := w.Result().StatusCode; got != http.StatusOK {
		t.Fatalf("admin cancel = %d, want 200", got)
	}
}

func TestCancelLinkWrongEmailSendsNothing(t *testing.T) {
	h, sender, _, _, regID := cancelFixture(t)

	resp := do(t, h, http.MethodPost, fmt.Sprintf("/api/registrations/%d/cancel-link", regID), `{"email":"attacker@example.com"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	if len(sender.to) != 0 {
		t.Fatalf("mails sent = %d, want 0", len(sender.to))
	}
}

func TestCancelLinkRightEmailSendsOneMailAndLinkWorks(t *testing.T) {
	h, sender, _, _, regID := cancelFixture(t)

	// Wrong case still matches the stored address case-insensitively.
	resp := do(t, h, http.MethodPost, fmt.Sprintf("/api/registrations/%d/cancel-link", regID), `{"email":"ALICE@example.com"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	if len(sender.to) != 1 {
		t.Fatalf("mails sent = %d, want 1", len(sender.to))
	}
	if sender.to[0] != "alice@example.com" {
		t.Fatalf("recipient = %q, want the stored address", sender.to[0])
	}

	// Extract the token from the mailed link.
	idx := strings.Index(sender.body[0], "token=")
	if idx < 0 {
		t.Fatalf("mail body has no token link: %q", sender.body[0])
	}
	token := strings.TrimSpace(sender.body[0][idx+len("token="):])
	if end := strings.IndexAny(token, "\n "); end >= 0 {
		token = token[:end]
	}
	if token == "" {
		t.Fatal("empty token in mail")
	}

	// GET shows info and does not consume the token.
	resp = do(t, h, http.MethodGet, "/api/cancel-link/"+token, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET cancel-link = %d, want 200", resp.StatusCode)
	}
	resp = do(t, h, http.MethodGet, "/api/cancel-link/"+token, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second GET = %d, want 200 (must not consume)", resp.StatusCode)
	}

	// Confirm works, then the token is gone.
	resp = do(t, h, http.MethodPost, "/api/cancel-link/"+token+"/confirm", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm = %d, want 200", resp.StatusCode)
	}
	resp = do(t, h, http.MethodPost, "/api/cancel-link/"+token+"/confirm", "")
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("second confirm = %d, want 410", resp.StatusCode)
	}
}
