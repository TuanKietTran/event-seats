package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// TestTenantsAreKeptApart gives two tenants the same kind of data and then
// tries every door between them, with each other's ids and sessions.
func TestTenantsAreKeptApart(t *testing.T) {
	h, sender, pool, store, mainReg := cancelFixture(t)
	owner := sessionCookie(t, login(t, h))
	ctx := context.Background()

	type tenant struct {
		id           int64
		api          string
		cookie       *http.Cookie
		event, reg   int64
		voucher      int64
		hold, regTok string
	}
	suffix := fmt.Sprint(time.Now().UnixNano())
	starts := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	num := func(m map[string]any, key string) int64 { return int64(m[key].(float64)) }

	setUp := func(name string) tenant {
		slug := name + "-" + suffix
		password := "password of " + name
		body := fmt.Sprintf(`{"slug":%q,"name":%q,"password":%q}`, slug, name, password)
		send(t, h, nil, "POST", "/api/tenants", body, 401)
		made := send(t, h, owner, "POST", "/api/tenants", body, 201)
		send(t, h, owner, "POST", "/api/tenants", body, 409)
		if text, _ := json.Marshal(made); strings.Contains(string(text), "hash") {
			t.Errorf("the answer shows the password hash: %s", text)
		}
		x := tenant{id: num(made, "id"), api: "/api/t/" + slug}

		send(t, h, nil, "POST", x.api+"/admin/login", `{"password":"`+testPassword+`"}`, 401)
		resp := do(t, h, "POST", x.api+"/admin/login", fmt.Sprintf(`{"password":%q}`, password))
		if resp.StatusCode != 204 || len(resp.Cookies()) != 1 || resp.Cookies()[0].Path != x.api {
			t.Fatalf("tenant login = %d %v, want 204 and one cookie for %s", resp.StatusCode, resp.Cookies(), x.api)
		}
		x.cookie = resp.Cookies()[0]

		ev := send(t, h, x.cookie, "POST", x.api+"/events", fmt.Sprintf(
			`{"title":"Same title","starts_at":%q,"capacity":24,"template":"cinema","price_minor":1000}`, starts), 201)
		x.event = num(ev, "id")
		// The same code in both tenants is fine.
		x.voucher = num(send(t, h, x.cookie, "POST", x.api+"/vouchers",
			`{"code":"SHARED","kind":"percent","value":50,"all_events":true}`, 201), "id")
		x.hold = send(t, h, nil, "POST", fmt.Sprintf("%s/events/%d/holds", x.api, x.event), `{"seat":"A2"}`, 201)["hold_token"].(string)
		reg := send(t, h, nil, "POST", fmt.Sprintf("%s/events/%d/registrations", x.api, x.event),
			`{"name":"Guest","email":"guest@example.com","voucher_code":"SHARED"}`, 201)
		x.reg, x.regTok = num(reg, "id"), reg["access_token"].(string)
		send(t, h, x.cookie, "PUT", x.api+"/templates/house", `{"name":"`+name+`","kind":"general","capacity":5,"rules":{"conflict":"event_line","max_per_person":1,"voucher":"off","window":"optional"}}`, 200)
		return x
	}
	a, b := setUp("alpha"), setUp("beta")
	t.Cleanup(func() {
		for _, x := range []tenant{a, b} {
			for _, q := range []string{
				`DELETE FROM registrations WHERE event_id IN (SELECT id FROM events WHERE tenant_id = $1)`,
				`DELETE FROM vouchers WHERE tenant_id = $1`,
				`DELETE FROM event_templates WHERE tenant_id = $1`,
				`DELETE FROM events WHERE tenant_id = $1`,
				`DELETE FROM looks WHERE tenant_id = $1`,
				`DELETE FROM tenants WHERE id = $1`,
			} {
				if _, err := pool.Exec(ctx, q, x.id); err != nil {
					t.Error(err)
				}
			}
		}
	})

	// From b's site, with b's own session, nothing of a exists. The same goes
	// for a's data on the main site, seen by the owner.
	for _, from := range []struct {
		api    string
		cookie *http.Cookie
	}{{b.api, b.cookie}, {"/api", owner}} {
		event := fmt.Sprintf("%s/events/%d", from.api, a.event)
		reg := fmt.Sprintf("%s/registrations/%d", from.api, a.reg)
		for _, c := range []struct{ method, target, body string }{
			{"GET", event, ""},
			{"PATCH", event, `{"title":"Taken over"}`},
			{"POST", event + "/holds", `{"seat":"B1"}`},
			{"POST", event + "/registrations", `{"name":"X","email":"x@example.com"}`},
			{"POST", event + "/voucher-quote", `{"code":"SHARED"}`},
			{"GET", event + "/voucher-sheet", ""},
			{"GET", reg, ""},
			{"POST", reg + "/cancel", ""},
			{"PATCH", fmt.Sprintf("%s/vouchers/%d", from.api, a.voucher), `{"active":false}`},
			{"DELETE", from.api + "/holds/" + a.hold, ""},
		} {
			send(t, h, from.cookie, c.method, c.target, c.body, 404)
		}
		// A voucher cannot reach into another tenant either.
		send(t, h, from.cookie, "POST", from.api+"/vouchers",
			fmt.Sprintf(`{"code":"REACH-%s","kind":"percent","value":100,"event_ids":[%d]}`, suffix, a.event), 400)

		for _, e := range send(t, h, from.cookie, "GET", from.api+"/events", "", 200)["events"].([]any) {
			if num(e.(map[string]any), "id") == a.event {
				t.Errorf("%s lists an event of another tenant", from.api)
			}
		}
	}
	if n := len(send(t, h, b.cookie, "GET", b.api+"/vouchers", "", 200)["vouchers"].([]any)); n != 1 {
		t.Errorf("b sees %d vouchers, want its own one", n)
	}
	templates, _ := json.Marshal(send(t, h, nil, "GET", b.api+"/templates", "", 200))
	if strings.Contains(string(templates), `"alpha"`) || !strings.Contains(string(templates), `"beta"`) {
		t.Errorf("b's templates = %s", templates)
	}

	// Sessions: a's opens neither b, nor the main site, nor tenant management.
	// Renaming the cookie does not help. The owner may manage every tenant.
	renamed := *a.cookie
	renamed.Name = b.cookie.Name
	asOwner := *a.cookie
	asOwner.Name = owner.Name
	for _, c := range []*http.Cookie{a.cookie, &renamed, &asOwner} {
		send(t, h, c, "GET", b.api+"/vouchers", "", 401)
		send(t, h, c, "GET", "/api/vouchers", "", 401)
		send(t, h, c, "GET", "/api/tenants", "", 401)
		send(t, h, c, "PATCH", fmt.Sprintf("/api/tenants/%d", a.id), `{"name":"Me"}`, 401)
	}
	send(t, h, a.cookie, "GET", a.api+"/tenants", "", 404)
	send(t, h, owner, "GET", a.api+"/vouchers", "", 200)

	// A cancel link leads back to the tenant's site and only works there.
	send(t, h, nil, "POST", fmt.Sprintf("%s/events/%d/cancel-link", a.api, a.event), `{"email":"guest@example.com"}`, 202)
	link := "http://base.example" + strings.TrimPrefix(a.api, "/api") + "/cancel?token="
	_, token, found := strings.Cut(strings.Join(sender.body, "\n"), link)
	if !found {
		t.Fatalf("mail = %q, want a link starting with %s", strings.Join(sender.body, "\n"), link)
	}
	token, _, _ = strings.Cut(token, "\n")
	send(t, h, nil, "GET", b.api+"/cancel-link/"+token, "", 410)
	send(t, h, nil, "POST", b.api+"/cancel-link/"+token+"/confirm", "", 410)
	send(t, h, nil, "POST", a.api+"/cancel-link/"+token+"/confirm", "", 200)

	// The main site is untouched by all this, and background work reaches all.
	if reg, err := store.Registration(ctx, mainReg); err != nil || reg.Status != "confirmed" {
		t.Errorf("main registration = %+v, %v", reg, err)
	}
	if _, err := store.FetchEvent(ctx, a.event); err == nil {
		t.Error("the main store found a tenant's event")
	}
	if _, err := store.AllTenants().FetchEvent(ctx, a.event); err != nil {
		t.Errorf("background store: %v", err)
	}

	// Looks belong to one tenant too, and only known parts are accepted.
	look := func(change string) string {
		base := map[string]string{"name": "Night", "theme": "clay", "accent": "#86C5BD", "type": "serif", "corners": "round",
			"layout": "stage", "list": "agenda", "header": "ticket", "seats": "dots", "booking": "drawer", "flow": "page"}
		if key, value, ok := strings.Cut(change, "="); ok {
			base[key] = value
		}
		text, _ := json.Marshal(base)
		return string(text)
	}
	send(t, h, nil, "PUT", a.api+"/looks/night", look(""), 401)
	send(t, h, b.cookie, "PUT", a.api+"/looks/night", look(""), 401)
	for _, bad := range []string{"accent=red", "accent=#101010", "accent=#fff;}", "theme=neon", "layout=", "art=unknown", "theme=paper"} {
		send(t, h, a.cookie, "PUT", a.api+"/looks/night", look(bad), 400)
	}
	send(t, h, a.cookie, "PUT", a.api+"/looks/house", look(""), 400)
	send(t, h, a.cookie, "PUT", a.api+"/looks/night", look(""), 200)
	send(t, h, a.cookie, "PUT", a.api+"/look", `{"look":"night"}`, 204)
	send(t, h, b.cookie, "PUT", b.api+"/look", `{"look":"night"}`, 400)
	builtin := len(registration.BuiltinLooks())
	if site := send(t, h, nil, "GET", a.api+"/tenant", "", 200); site["look"] != "night" || len(site["looks"].([]any)) != builtin+1 {
		t.Errorf("site = %v, want the look night on top of the %d built-in ones", site, builtin)
	}
	if site := send(t, h, nil, "GET", b.api+"/tenant", "", 200); site["look"] != "" || len(site["looks"].([]any)) != builtin {
		t.Errorf("b's site = %v, want no look chosen and the %d built-in ones", site, builtin)
	}
	eventPath := fmt.Sprintf("%s/events/%d", a.api, a.event)
	if ev := send(t, h, a.cookie, "PATCH", eventPath, `{"look":"cinema"}`, 200); ev["look"] != "cinema" {
		t.Errorf("event look = %v, want cinema", ev["look"])
	}
	send(t, h, a.cookie, "PATCH", eventPath, `{"look":"nope"}`, 400)

	// A new password ends old sessions; pausing takes the site away.
	path := fmt.Sprintf("/api/tenants/%d", a.id)
	send(t, h, owner, "PATCH", path, `{"password":"short"}`, 400)
	send(t, h, owner, "PATCH", path, `{"password":"another password"}`, 200)
	send(t, h, a.cookie, "GET", a.api+"/vouchers", "", 401)
	send(t, h, owner, "PATCH", path, `{"active":false}`, 200)
	send(t, h, nil, "GET", a.api+"/events", "", 404)
	send(t, h, owner, "PATCH", "/api/tenants/1", `{"active":false}`, 400)
}
