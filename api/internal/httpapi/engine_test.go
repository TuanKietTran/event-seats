package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// send makes a request, with a session if cookie is set, checks the status and
// decodes the answer. Anything but JSON comes back as "text".
func send(t *testing.T, h http.Handler, cookie *http.Cookie, method, target, body string, wantStatus int) map[string]any {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != wantStatus {
		t.Fatalf("%s %s = %d %s, want %d", method, target, w.Code, w.Body, wantStatus)
	}
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		return map[string]any{"text": w.Body.String()}
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestBookingEngineOverHTTP walks one cinema booking through the API: template,
// event, voucher, hold, quote, checkout, sheet.
func TestBookingEngineOverHTTP(t *testing.T) {
	h, _, pool, _, _ := cancelFixture(t)
	cookie := sessionCookie(t, login(t, h))

	call := func(admin bool, method, target, body string, wantStatus int) map[string]any {
		t.Helper()
		if admin {
			return send(t, h, cookie, method, target, body, wantStatus)
		}
		return send(t, h, nil, method, target, body, wantStatus)
	}

	if n := len(call(false, http.MethodGet, "/api/templates", "", 200)["templates"].([]any)); n < 4 {
		t.Errorf("%d templates, want at least the 4 built-in ones", n)
	}

	starts := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	ev := call(true, http.MethodPost, "/api/events", fmt.Sprintf(
		`{"title":"HTTP film","starts_at":%q,"capacity":24,"template":"cinema","price_minor":100000}`, starts), 201)
	id := int64(ev["id"].(float64))
	event := fmt.Sprintf("/api/events/%d", id)
	code := fmt.Sprintf("HTTP-%d", id)
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM registrations WHERE event_id = $1`, id)
		_, _ = pool.Exec(ctx, `DELETE FROM vouchers WHERE code = $1`, code)
		_, _ = pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, id)
	})

	voucher := fmt.Sprintf(`{"code":%q,"kind":"percent","value":25,"event_ids":[%d]}`, strings.ToLower(code), id)
	call(false, http.MethodPost, "/api/vouchers", voucher, 401)
	call(true, http.MethodPost, "/api/vouchers", voucher, 201)
	call(true, http.MethodPost, "/api/vouchers", voucher, 409)

	hold := call(false, http.MethodPost, event+"/holds", `{"seat":"B3"}`, 201)
	call(false, http.MethodPost, event+"/holds", `{"seat":"B3"}`, 409)
	quote := call(false, http.MethodPost, event+"/voucher-quote", fmt.Sprintf(`{"code":%q}`, code), 200)
	if quote["total_minor"] != 75000.0 {
		t.Errorf("quote = %v, want a total of 75000", quote)
	}
	call(false, http.MethodPost, event+"/voucher-quote", `{"code":"NOPE-1"}`, 422)

	reg := call(false, http.MethodPost, event+"/registrations", fmt.Sprintf(
		`{"name":"=cmd()","email":"film@example.com","hold_token":%q,"voucher_code":%q,"answers":{"snacks":["popcorn"]}}`,
		hold["hold_token"], code), 201)
	if reg["seat"] != "B3" || reg["discount_minor"] != 25000.0 {
		t.Errorf("booking = %v, want seat B3 with 25000 off", reg)
	}
	waiting := call(false, http.MethodPost, event+"/registrations", `{"name":"Next","email":"next@example.com","seat":"B3"}`, 201)
	if waiting["status"] != "waitlisted" {
		t.Errorf("second booking of B3 = %v, want waitlisted", waiting)
	}

	detail := call(false, http.MethodGet, event, "", 200)
	if fmt.Sprint(detail["taken_seats"], detail["seat_waits"]) != "[B3] map[B3:1]" {
		t.Errorf("seat map = %v %v, want B3 taken with 1 waiting", detail["taken_seats"], detail["seat_waits"])
	}

	for _, admin := range []bool{true, false} {
		r := httptest.NewRequest(http.MethodGet, event, nil)
		if admin {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if got := strings.Contains(w.Header().Get("Cache-Control"), "no-store"); got != admin {
			t.Errorf("admin=%v: no-store=%v; only the view with emails must not be cached", admin, got)
		}
	}

	call(false, http.MethodGet, event+"/voucher-sheet", "", 401)
	if used := call(true, http.MethodGet, event+"/voucher-sheet", "", 200)["vouchers"].([]any)[0].(map[string]any)["used_here"]; used != 1.0 {
		t.Errorf("sheet says %v uses, want 1", used)
	}
	csv := call(true, http.MethodGet, event+"/voucher-sheet?format=csv", "", 200)["text"].(string)
	if !strings.Contains(csv, code+",'=cmd(),film@example.com,confirmed,B3,100000,25000,VND,") {
		t.Errorf("sheet csv = %q", csv)
	}

	call(true, http.MethodPatch, event, `{"booking_closes_at":null,"series":"Shorts"}`, 200)
	found := false
	for _, e := range call(false, http.MethodGet, "/api/events", "", 200)["events"].([]any) {
		found = found || e.(map[string]any)["id"] == float64(id) && e.(map[string]any)["series"] == "Shorts"
	}
	if !found {
		t.Error("the event list misses the event or its new series")
	}
}
