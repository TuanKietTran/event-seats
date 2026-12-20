package smoke

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// TestSmokeRemote runs the suite against a deployed instance. It is skipped
// unless SMOKE_BASE_URL is set.
//
//	SMOKE_BASE_URL         e.g. https://seats.mashallow.cloud
//	SMOKE_ADMIN_PASSWORD   enables the admin steps (optional)
//	SMOKE_WRITE=1          also creates one small event and a few registrations
//	                       (needs SMOKE_ADMIN_PASSWORD; there is no delete API,
//	                       so only do this on instances where that is fine)
//	SMOKE_MAILPIT_URL, SMOKE_MAILPIT_USER, SMOKE_MAILPIT_PASS
//	                       a Mailpit API to read the cancel mail (needed for the
//	                       emailed-link steps; the server must send to it)
//	SMOKE_MAIL_DOMAIN      domain of the generated addresses (default mail-test.invalid)
//
// Secrets come from the environment only and are never printed.
func TestSmokeRemote(t *testing.T) {
	base := os.Getenv("SMOKE_BASE_URL")
	if base == "" {
		t.Skip("SMOKE_BASE_URL not set")
	}
	cfg := config{
		baseURL:       base,
		adminPassword: os.Getenv("SMOKE_ADMIN_PASSWORD"),
		writes:        os.Getenv("SMOKE_WRITE") == "1",
		mailDomain:    envOr("SMOKE_MAIL_DOMAIN", "mail-test.invalid"),
		checkPage:     true,
	}
	if cfg.writes && cfg.adminPassword == "" {
		t.Fatal("SMOKE_WRITE=1 needs SMOKE_ADMIN_PASSWORD")
	}
	if u := os.Getenv("SMOKE_MAILPIT_URL"); u != "" {
		cfg.mail = &mailpit{base: strings.TrimRight(u, "/"), user: os.Getenv("SMOKE_MAILPIT_USER"), pass: os.Getenv("SMOKE_MAILPIT_PASS"), ids: map[string]bool{}}
	} else {
		cfg.mail = noMail{}
		if cfg.writes {
			t.Log("no SMOKE_MAILPIT_URL: the emailed-link step will fail; run with a mailbox or without SMOKE_WRITE")
		}
	}
	if u, err := url.Parse(base); err == nil {
		t.Logf("smoke test against %s", u.Host)
	}
	runSuite(t, cfg)
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// noMail is the mailbox of a run that has no way to read mail.
type noMail struct{}

func (noMail) bodies(*testing.T, string) []string { return nil }
func (noMail) forget(*testing.T)                  {}

// mailpit reads mail through Mailpit's HTTP API.
type mailpit struct {
	base, user, pass string
	ids              map[string]bool
}

func (m *mailpit) request(t *testing.T, method, path string, body io.Reader) []byte {
	t.Helper()
	req, err := http.NewRequest(method, m.base+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if m.user != "" || m.pass != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(m.user+":"+m.pass)))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("mailbox %s: %v", path, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		t.Fatalf("mailbox %s = %d", path, res.StatusCode)
	}
	return b
}

func (m *mailpit) bodies(t *testing.T, address string) []string {
	var found struct {
		Messages []struct{ ID string } `json:"messages"`
	}
	if err := json.Unmarshal(m.request(t, "GET", "/api/v1/search?query="+url.QueryEscape("to:"+address), nil), &found); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, msg := range found.Messages {
		m.ids[msg.ID] = true
		var one struct{ Text, HTML string }
		if err := json.Unmarshal(m.request(t, "GET", "/api/v1/message/"+url.PathEscape(msg.ID), nil), &one); err != nil {
			t.Fatal(err)
		}
		out = append(out, one.Text+"\n"+one.HTML)
	}
	return out
}

// forget deletes only the messages this run saw.
func (m *mailpit) forget(t *testing.T) {
	if len(m.ids) == 0 {
		return
	}
	ids := make([]string, 0, len(m.ids))
	for id := range m.ids {
		ids = append(ids, id)
	}
	b, _ := json.Marshal(map[string]any{"IDs": ids})
	m.request(t, "DELETE", "/api/v1/messages", strings.NewReader(string(b)))
	m.ids = map[string]bool{}
}
