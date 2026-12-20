package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func body(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fixtureEvent returns the event of the fixture registration and removes every
// registration this test adds to it afterwards (runs before the fixture's own
// cleanup).
func fixtureEvent(t *testing.T, store *registration.Store, regID int64) int64 {
	t.Helper()
	var eventID int64
	if err := store.Pool().QueryRow(t.Context(), `SELECT event_id FROM registrations WHERE id = $1`, regID).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = store.Pool().Exec(context.Background(), `DELETE FROM registrations WHERE event_id = $1`, eventID)
	})
	return eventID
}

func adminGet(t *testing.T, h http.Handler, cookie *http.Cookie, target string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Result()
}

// signupVia signs a person up through the HTTP API and returns the decoded
// signup response.
func signupVia(t *testing.T, h http.Handler, eventID int64, name, email string) map[string]any {
	t.Helper()
	resp := do(t, h, http.MethodPost, fmt.Sprintf("/api/events/%d/registrations", eventID),
		fmt.Sprintf(`{"name":%q,"email":%q}`, name, email))
	raw := body(t, resp)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("signup = %d %s", resp.StatusCode, raw)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAnonymousEventDetailHidesWhoIsRegistered(t *testing.T) {
	h, _, _, store, regID := cancelFixture(t) // Alice already holds a seat
	eventID := fixtureEvent(t, store, regID)
	signupVia(t, h, eventID, "Bob Builder", "bob@secret.example")

	resp := do(t, h, http.MethodGet, fmt.Sprintf("/api/events/%d", eventID), "")
	raw := body(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	for _, leak := range []string{"Alice", "Bob", "alice@", "bob@", "secret.example", `"id":`, "access_token"} {
		// the event object itself has "id"; check only the registrations part
		part := raw[strings.Index(raw, `"registrations"`):]
		if strings.Contains(part, leak) {
			t.Errorf("anonymous registrations leak %q: %s", leak, part)
		}
	}
	var parsed struct {
		Registrations []map[string]any `json:"registrations"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Registrations) != 2 {
		t.Fatalf("registrations = %d, want 2 active entries", len(parsed.Registrations))
	}
	for _, r := range parsed.Registrations {
		for k, v := range r {
			switch k {
			case "status", "waitlist_position":
			case "name", "email":
				// kept only for stale browser tabs; must always be empty
				if v != "" {
					t.Errorf("public %s = %v, want empty", k, v)
				}
			default:
				t.Errorf("unexpected public field %q", k)
			}
		}
	}
}

func TestAdminEventDetailKeepsFullData(t *testing.T) {
	h, _, _, store, regID := cancelFixture(t)
	eventID := fixtureEvent(t, store, regID)
	cookie := sessionCookie(t, login(t, h))
	raw := body(t, adminGet(t, h, cookie, fmt.Sprintf("/api/events/%d", eventID)))
	for _, want := range []string{"Alice", "alice@example.com", `"email"`, `"id"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("admin detail lacks %q", want)
		}
	}
}

func TestRegistrationLookupNeedsTheToken(t *testing.T) {
	h, _, _, store, regID := cancelFixture(t)
	eventID := fixtureEvent(t, store, regID)
	out := signupVia(t, h, eventID, "Carol", "carol@example.com")
	token, _ := out["access_token"].(string)
	if token == "" {
		t.Fatalf("signup response has no access_token: %v", out)
	}
	id := int64(out["id"].(float64))
	target := fmt.Sprintf("/api/registrations/%d", id)

	get := func(hdr string) *http.Response {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if hdr != "" {
			req.Header.Set("X-Registration-Token", hdr)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Result()
	}
	if got := get("").StatusCode; got != http.StatusNotFound {
		t.Errorf("no token = %d, want 404", got)
	}
	if got := get("not-the-token").StatusCode; got != http.StatusNotFound {
		t.Errorf("wrong token = %d, want 404", got)
	}
	// an unknown id answers exactly like a wrong token
	req := httptest.NewRequest(http.MethodGet, "/api/registrations/987654321", nil)
	req.Header.Set("X-Registration-Token", token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown id = %d, want 404", w.Code)
	}
	resp := get(token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("right token = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(body(t, resp), "Carol") {
		t.Error("owner should see their own record")
	}
	// admin needs no token
	cookie := sessionCookie(t, login(t, h))
	if got := adminGet(t, h, cookie, target).StatusCode; got != http.StatusOK {
		t.Errorf("admin lookup = %d, want 200", got)
	}
}

func TestOldRegistrationWithoutTokenIsNotPublic(t *testing.T) {
	h, _, pool, store, regID := cancelFixture(t)
	_ = store
	if _, err := pool.Exec(t.Context(), `UPDATE registrations SET access_token_hash = NULL WHERE id = $1`, regID); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/registrations/%d", regID), nil)
	req.Header.Set("X-Registration-Token", "anything")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("token-less registration = %d, want 404", w.Code)
	}
}

func TestCancelLinkByEventUsesStoredAddressOnly(t *testing.T) {
	h, sender, _, store, regID := cancelFixture(t)
	eventID := fixtureEvent(t, store, regID)
	target := fmt.Sprintf("/api/events/%d/cancel-link", eventID)

	resp := do(t, h, http.MethodPost, target, `{"email":"nobody@example.com"}`)
	if resp.StatusCode != http.StatusAccepted || len(sender.to) != 0 {
		t.Fatalf("unknown email: status %d, mails %d, want 202 and 0", resp.StatusCode, len(sender.to))
	}
	resp = do(t, h, http.MethodPost, target, `{"email":"ALICE@example.com"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status %d, want 202", resp.StatusCode)
	}
	if len(sender.to) != 1 || sender.to[0] != "alice@example.com" {
		t.Fatalf("mail recipients = %v, want exactly the stored address", sender.to)
	}
	if !strings.Contains(sender.body[0], "http://base.example/cancel?token=") {
		t.Errorf("mail has no cancel link: %q", sender.body[0])
	}
}
