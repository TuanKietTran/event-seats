// Package smoke holds the end-to-end checks of a running event-seats server:
// health, the anonymous/admin boundary, what the public may see, and the
// one-time emailed cancel link. The same steps run two ways:
//
//   - TestSmokeInProcess: against the real router and a throwaway Postgres
//     (DATABASE_URL), with an in-memory mailbox. Part of `go test ./...`.
//   - TestSmokeRemote: against any deployed instance, configured by env
//     (SMOKE_BASE_URL, ...). See README, "Smoke tests". Skipped when unset.
package smoke

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// mailbox lets the suite read the mail the server sent.
type mailbox interface {
	// bodies returns the text of every mail sent to address so far.
	bodies(t *testing.T, address string) []string
	// forget removes what the suite created (best effort).
	forget(t *testing.T)
}

type config struct {
	baseURL       string
	adminPassword string // empty: admin steps are skipped
	writes        bool   // create events and registrations
	mail          mailbox
	mailDomain    string
	mailWait      time.Duration
	noMailWait    time.Duration // how long to watch for a mail that must NOT arrive
	checkPage     bool          // the server also serves the web UI (GET /cancel?token=...)
}

type resp struct {
	status int
	header http.Header
	body   []byte
}

func (r resp) json(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(r.body, &out); err != nil {
		t.Fatalf("status %d, body is not a JSON object: %.120s", r.status, r.body)
	}
	return out
}

type client struct {
	base string
	http *http.Client
}

func newClient(base string) *client {
	return &client{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{
			Timeout:       20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *client) do(t *testing.T, method, path string, body any, hdr map[string]string) resp {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return resp{status: res.StatusCode, header: res.Header, body: b}
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var cancelURL = regexp.MustCompile(`https?://[^\s"'<>]+/cancel\?token=([A-Za-z0-9_-]+)`)

func (cfg config) waitForCancelToken(t *testing.T, address string) string {
	t.Helper()
	deadline := time.Now().Add(cfg.mailWait)
	for {
		for _, b := range cfg.mail.bodies(t, address) {
			if m := cancelURL.FindStringSubmatch(strings.ReplaceAll(b, "&amp;", "&")); m != nil {
				return m[1]
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no cancel mail for %s within %s", address, cfg.mailWait)
		}
		time.Sleep(time.Second)
	}
}

// runSuite runs every step in order; later steps depend on earlier ones, so a
// failed step stops the suite.
func runSuite(t *testing.T, cfg config) {
	c := newClient(cfg.baseURL)
	if cfg.mailWait == 0 {
		cfg.mailWait = 30 * time.Second
	}
	if cfg.noMailWait == 0 {
		cfg.noMailWait = 3 * time.Second
	}
	step := func(name string, fn func(t *testing.T)) {
		t.Helper()
		if !t.Run(name, fn) {
			t.FailNow()
		}
	}

	step("health", func(t *testing.T) {
		r := c.do(t, "GET", "/api/health", nil, nil)
		if r.status != 200 || r.json(t)["status"] != "ok" {
			t.Fatalf("health = %d %.80s", r.status, r.body)
		}
	})

	step("anonymous cannot write", func(t *testing.T) {
		if r := c.do(t, "POST", "/api/events", map[string]any{"title": "x", "capacity": 1, "starts_at": time.Now().Add(time.Hour)}, nil); r.status != 401 {
			t.Fatalf("anonymous POST /api/events = %d, want 401", r.status)
		}
		if r := c.do(t, "POST", "/api/registrations/1/cancel", nil, nil); r.status != 401 {
			t.Fatalf("anonymous cancel = %d, want 401", r.status)
		}
	})

	step("public data hides who is registered", func(t *testing.T) {
		r := c.do(t, "GET", "/api/events", nil, nil)
		if r.status != 200 {
			t.Fatalf("events = %d", r.status)
		}
		events, _ := r.json(t)["events"].([]any)
		for i, e := range events {
			if i >= 5 {
				break
			}
			id := int64(e.(map[string]any)["id"].(float64))
			d := c.do(t, "GET", fmt.Sprintf("/api/events/%d", id), nil, nil)
			regs, _ := d.json(t)["registrations"].([]any)
			for _, x := range regs {
				assertPublicRegistration(t, x.(map[string]any))
			}
		}
		for _, id := range []int{1, 2, 3, 500} {
			if r := c.do(t, "GET", fmt.Sprintf("/api/registrations/%d", id), nil, nil); r.status != 404 {
				t.Fatalf("GET /api/registrations/%d without token = %d, want 404", id, r.status)
			}
		}
	})

	if cfg.adminPassword == "" {
		t.Log("no admin password configured: admin and write steps skipped")
		return
	}

	var cookie string
	step("admin login", func(t *testing.T) {
		bad := c.do(t, "POST", "/api/admin/login", map[string]string{"password": "wrong-" + randomHex(4)}, nil)
		if bad.status != 401 {
			t.Fatalf("wrong password = %d, want 401 (503 means admin is disabled on the server)", bad.status)
		}
		ok := c.do(t, "POST", "/api/admin/login", map[string]string{"password": cfg.adminPassword}, nil)
		if ok.status != 204 {
			t.Fatalf("login = %d, want 204", ok.status)
		}
		var set *http.Cookie
		for _, ck := range (&http.Response{Header: ok.header}).Cookies() {
			if ck.Name == "es_admin" {
				set = ck
			}
		}
		if set == nil || !set.HttpOnly || set.SameSite != http.SameSiteStrictMode {
			t.Fatalf("session cookie missing or not HttpOnly+SameSite=Strict: %+v", set)
		}
		if strings.HasPrefix(cfg.baseURL, "https://") && !set.Secure {
			t.Fatal("session cookie is not Secure on https")
		}
		cookie = set.Name + "=" + set.Value
		if r := c.do(t, "GET", "/api/admin/session", nil, map[string]string{"Cookie": cookie}); r.status != 200 {
			t.Fatalf("session = %d, want 200", r.status)
		}
	})

	if !cfg.writes {
		t.Log("writes disabled (set SMOKE_WRITE=1): event and registration steps skipped")
		return
	}

	admin := map[string]string{"Cookie": cookie}
	var eventID int64
	step("admin creates an event", func(t *testing.T) {
		r := c.do(t, "POST", "/api/events", map[string]any{
			"title": "smoke " + time.Now().UTC().Format("2006-01-02T15:04:05Z"), "capacity": 2,
			"starts_at": time.Now().Add(48 * time.Hour).UTC(),
		}, admin)
		if r.status != 201 {
			t.Fatalf("create event = %d %.120s", r.status, r.body)
		}
		eventID = int64(r.json(t)["id"].(float64))
	})

	type person struct {
		id    int64
		token string
		email string
	}
	signup := func(t *testing.T, name string) person {
		email := fmt.Sprintf("smoke-%s@%s", randomHex(4), cfg.mailDomain)
		r := c.do(t, "POST", fmt.Sprintf("/api/events/%d/registrations", eventID), map[string]string{"name": name, "email": email}, nil)
		if r.status != 201 {
			t.Fatalf("signup = %d %.120s", r.status, r.body)
		}
		j := r.json(t)
		tok, _ := j["access_token"].(string)
		if tok == "" {
			t.Fatal("signup response has no access_token")
		}
		return person{id: int64(j["id"].(float64)), token: tok, email: email}
	}
	status := func(t *testing.T, p person) string {
		r := c.do(t, "GET", fmt.Sprintf("/api/registrations/%d", p.id), nil, map[string]string{"X-Registration-Token": p.token})
		if r.status != 200 {
			t.Fatalf("owner lookup = %d, want 200", r.status)
		}
		s, _ := r.json(t)["status"].(string)
		return s
	}
	active := func(s string) bool { return s == "confirmed" || s == "waitlisted" || s == "promoted" }

	var alice person
	step("anonymous signup, privacy and cancel rules", func(t *testing.T) {
		alice = signup(t, "Smoke Alice")
		if !active(status(t, alice)) {
			t.Fatal("new registration is not active")
		}
		d := c.do(t, "GET", fmt.Sprintf("/api/events/%d", eventID), nil, nil)
		raw := string(d.body)
		for _, leak := range []string{"Smoke Alice", alice.email, "access_token"} {
			if strings.Contains(raw, leak) {
				t.Fatalf("public event detail leaks %q", leak)
			}
		}
		if r := c.do(t, "GET", fmt.Sprintf("/api/registrations/%d", alice.id), nil, map[string]string{"X-Registration-Token": "wrong"}); r.status != 404 {
			t.Fatalf("wrong token = %d, want 404", r.status)
		}
		if r := c.do(t, "POST", fmt.Sprintf("/api/registrations/%d/cancel", alice.id), nil, nil); r.status != 401 {
			t.Fatalf("anonymous cancel = %d, want 401", r.status)
		}
		if !active(status(t, alice)) {
			t.Fatal("anonymous cancel changed the registration")
		}
	})

	step("cancel link is emailed to the stored address only", func(t *testing.T) {
		defer cfg.mail.forget(t)
		stranger := fmt.Sprintf("stranger-%s@%s", randomHex(4), cfg.mailDomain)
		if r := c.do(t, "POST", fmt.Sprintf("/api/events/%d/cancel-link", eventID), map[string]string{"email": stranger}, nil); r.status != 202 {
			t.Fatalf("unknown email = %d, want 202", r.status)
		}
		time.Sleep(cfg.noMailWait)
		if n := len(cfg.mail.bodies(t, stranger)); n != 0 {
			t.Fatalf("a mail went to an address that is not registered (%d)", n)
		}
		if r := c.do(t, "POST", fmt.Sprintf("/api/events/%d/cancel-link", eventID), map[string]string{"email": alice.email}, nil); r.status != 202 {
			t.Fatalf("right email = %d, want 202", r.status)
		}
		token := cfg.waitForCancelToken(t, alice.email)

		// Opening the link (page, then the data behind it) must not use it up.
		if cfg.checkPage {
			if r := c.do(t, "GET", "/cancel?token="+token, nil, nil); r.status != 200 || !strings.Contains(string(r.body), "<div id=\"app\"") {
				t.Fatalf("cancel page = %d", r.status)
			}
		}
		if r := c.do(t, "GET", "/api/cancel-link/"+token, nil, nil); r.status != 200 {
			t.Fatalf("link info = %d, want 200", r.status)
		}
		if !active(status(t, alice)) {
			t.Fatal("opening the link cancelled the registration (not prefetch-safe)")
		}
		if r := c.do(t, "POST", "/api/cancel-link/"+token+"/confirm", nil, nil); r.status != 200 {
			t.Fatalf("confirm = %d, want 200", r.status)
		}
		if s := status(t, alice); s != "cancelled" {
			t.Fatalf("after confirm status = %s, want cancelled", s)
		}
		if r := c.do(t, "POST", "/api/cancel-link/"+token+"/confirm", nil, nil); r.status != 410 {
			t.Fatalf("second confirm = %d, want 410", r.status)
		}
	})

	step("signed-in cancel", func(t *testing.T) {
		bob := signup(t, "Smoke Bob")
		if r := c.do(t, "POST", fmt.Sprintf("/api/registrations/%d/cancel", bob.id), nil, admin); r.status != 200 {
			t.Fatalf("admin cancel = %d, want 200", r.status)
		}
		if s := status(t, bob); s != "cancelled" {
			t.Fatalf("status = %s, want cancelled", s)
		}
	})

	step("admin sees full records, then logs out", func(t *testing.T) {
		d := c.do(t, "GET", fmt.Sprintf("/api/events/%d", eventID), nil, admin)
		if !strings.Contains(string(d.body), "Smoke Alice") {
			t.Fatal("admin event detail lacks the registrant names")
		}
		if r := c.do(t, "POST", "/api/admin/logout", nil, admin); r.status != 204 {
			t.Fatalf("logout = %d, want 204", r.status)
		}
	})
}

// assertPublicRegistration: what an anonymous caller may learn about someone.
func assertPublicRegistration(t *testing.T, r map[string]any) {
	t.Helper()
	for k, v := range r {
		switch k {
		case "status", "waitlist_position":
		case "name", "email":
			if s, _ := v.(string); s != "" {
				t.Fatalf("public registration exposes %s=%q", k, s)
			}
		default:
			t.Fatalf("public registration has unexpected field %q", k)
		}
	}
}
