package seed_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/db/migrations"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
	"github.com/TuanKietTran/event-seats/api/internal/seed"
)

// TestRunIsIdempotentAndLeavesAFullEventWithAWaitlist checks the two promises
// the seed makes: a second run adds nothing, and the demo shape is real, a full
// event with its overflow on the waitlist in sign-up order. It uses its own
// title so it never touches other tests' data.
func TestRunIsIdempotentAndLeavesAFullEventWithAWaitlist(t *testing.T) {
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
	t.Cleanup(pool.Close)
	store := registration.NewStore(pool)

	title := fmt.Sprintf("seed test %d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM registrations WHERE event_id IN (SELECT id FROM events WHERE title = $1)`, title)
		_, _ = pool.Exec(ctx, `DELETE FROM events WHERE title = $1`, title)
	})
	data := []seed.Event{{
		Title: title, StartsInDays: 2, Hour: 9, Capacity: 2,
		People: []seed.Person{
			{"A One", "a1@example.com"}, {"B Two", "b2@example.com"},
			{"C Three", "c3@example.com"}, {"D Four", "d4@example.com"},
		},
	}}
	now := time.Now().UTC()

	first, err := seed.Run(ctx, store, data, now)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if len(first.Created) != 1 || len(first.Skipped) != 0 {
		t.Fatalf("first run: created %v skipped %v, want 1 created", first.Created, first.Skipped)
	}

	second, err := seed.Run(ctx, store, data, now)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(second.Created) != 0 || len(second.Skipped) != 1 {
		t.Fatalf("second run: created %v skipped %v, want 1 skipped", second.Created, second.Skipped)
	}

	var events, regs, confirmed, waitlisted int
	err = pool.QueryRow(ctx, `
		SELECT count(DISTINCT e.id), count(r.id),
		       count(*) FILTER (WHERE r.status = 'confirmed'),
		       count(*) FILTER (WHERE r.status = 'waitlisted')
		FROM events e JOIN registrations r ON r.event_id = e.id
		WHERE e.title = $1`, title).Scan(&events, &regs, &confirmed, &waitlisted)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if events != 1 || regs != 4 || confirmed != 2 || waitlisted != 2 {
		t.Fatalf("got %d events, %d registrations, %d confirmed, %d waitlisted; want 1, 4, 2, 2",
			events, regs, confirmed, waitlisted)
	}

	rows, err := pool.Query(ctx, `
		SELECT r.email FROM registrations r JOIN events e ON e.id = r.event_id
		WHERE e.title = $1 AND r.status = 'waitlisted' ORDER BY r.created_at, r.id`, title)
	if err != nil {
		t.Fatalf("waitlist: %v", err)
	}
	defer rows.Close()
	var order []string
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			t.Fatalf("scan: %v", err)
		}
		order = append(order, email)
	}
	if len(order) != 2 || order[0] != "c3@example.com" || order[1] != "d4@example.com" {
		t.Fatalf("waitlist order %v, want [c3@example.com d4@example.com]", order)
	}
}

// TestDemoDataIsValid checks that every demo event is well formed, and that the
// data covers each case: general, seated, past, full with a waitlist, nearly empty.
func TestDemoDataIsValid(t *testing.T) {
	events := seed.Demo()
	if len(events) < 15 {
		t.Fatalf("got %d demo events, want at least 15", len(events))
	}
	titles := map[string]bool{}
	var hasGeneral, hasSeated, hasPast, hasFull, hasNearlyEmpty bool
	for _, ev := range events {
		if titles[ev.Title] {
			t.Fatalf("duplicate demo title %q", ev.Title)
		}
		titles[ev.Title] = true
		if ev.Capacity <= 0 {
			t.Fatalf("%q has capacity %d", ev.Title, ev.Capacity)
		}
		seen := map[string]bool{}
		for _, p := range ev.People {
			if seen[p.Email] {
				t.Fatalf("%q has duplicate email %s", ev.Title, p.Email)
			}
			seen[p.Email] = true
		}
		if ev.General {
			if ev.Seating != nil {
				t.Fatalf("general event %q has a seating layout", ev.Title)
			}
			hasGeneral = true
		} else {
			hasSeated = true
			if ev.Seating != nil {
				s := ev.Seating
				if s.PerRow < 1 || s.PerRow > 20 {
					t.Fatalf("%q has PerRow %d, want 1..20", ev.Title, s.PerRow)
				}
				if s.AisleAfter < 0 || s.AisleAfter > s.PerRow-1 {
					t.Fatalf("%q has AisleAfter %d with PerRow %d", ev.Title, s.AisleAfter, s.PerRow)
				}
				if s.Labels != registration.RowLabelsLetters && s.Labels != registration.RowLabelsNumbers {
					t.Fatalf("%q has row labels %q", ev.Title, s.Labels)
				}
			}
		}
		if ev.Hour < 0 || ev.Hour > 23 {
			t.Fatalf("%q has hour %d", ev.Title, ev.Hour)
		}
		if ev.Minute < 0 || ev.Minute > 59 {
			t.Fatalf("%q has minute %d", ev.Title, ev.Minute)
		}
		if ev.StartsInDays < 0 {
			hasPast = true
		}
		if len(ev.People) > ev.Capacity {
			hasFull = true
		}
		if len(ev.People) <= 3 && ev.StartsInDays >= 0 {
			hasNearlyEmpty = true
		}
	}
	for name, ok := range map[string]bool{
		"general": hasGeneral, "seated": hasSeated, "past": hasPast,
		"full with waitlist": hasFull, "nearly empty": hasNearlyEmpty,
	} {
		if !ok {
			t.Fatalf("demo data has no %s event", name)
		}
	}
}

// TestRunLoadsPastAndGeneralEvents checks that a general event and a past
// seated event with a waitlist survive the seed run, and that a second run
// changes nothing.
func TestRunLoadsPastAndGeneralEvents(t *testing.T) {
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
	t.Cleanup(pool.Close)
	store := registration.NewStore(pool)

	suffix := time.Now().UnixNano()
	generalTitle := fmt.Sprintf("seed general %d", suffix)
	pastTitle := fmt.Sprintf("seed past %d", suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM registrations WHERE event_id IN (SELECT id FROM events WHERE title = $1 OR title = $2)`, generalTitle, pastTitle)
		_, _ = pool.Exec(ctx, `DELETE FROM events WHERE title = $1 OR title = $2`, generalTitle, pastTitle)
	})
	data := []seed.Event{
		{
			Title: generalTitle, StartsInDays: 2, Hour: 9, Minute: 0, Capacity: 5, General: true,
			People: []seed.Person{
				{"A One", "ga1@example.com"}, {"B Two", "ga2@example.com"}, {"C Three", "ga3@example.com"},
			},
		},
		{
			Title: pastTitle, StartsInDays: -3, Hour: 15, Minute: 30, Capacity: 2,
			Seating: &seed.Seating{PerRow: 4, Labels: registration.RowLabelsLetters, AisleAfter: 2},
			People: []seed.Person{
				{"P Past", "pa1@example.com"}, {"Q Past", "pa2@example.com"}, {"R Past", "pa3@example.com"},
			},
		},
	}
	now := time.Now().UTC()

	first, err := seed.Run(ctx, store, data, now)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if len(first.Created) != 2 || len(first.Skipped) != 0 {
		t.Fatalf("first run: created %v skipped %v, want 2 created", first.Created, first.Skipped)
	}

	second, err := seed.Run(ctx, store, data, now)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(second.Created) != 0 || len(second.Skipped) != 2 {
		t.Fatalf("second run: created %v skipped %v, want 2 skipped", second.Created, second.Skipped)
	}

	var genID, pastID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM events WHERE title = $1`, generalTitle).Scan(&genID); err != nil {
		t.Fatalf("general id: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM events WHERE title = $1`, pastTitle).Scan(&pastID); err != nil {
		t.Fatalf("past id: %v", err)
	}

	genDetail, genRegs, err := store.EventDetail(ctx, genID)
	if err != nil {
		t.Fatalf("general detail: %v", err)
	}
	if genDetail.Kind != registration.KindGeneral {
		t.Fatalf("general event kind %q, want %q", genDetail.Kind, registration.KindGeneral)
	}
	if len(genRegs) != 3 {
		t.Fatalf("general event has %d registrations, want 3", len(genRegs))
	}

	pastDetail, pastRegs, err := store.EventDetail(ctx, pastID)
	if err != nil {
		t.Fatalf("past detail: %v", err)
	}
	if !pastDetail.IsPast {
		t.Fatal("past event is not marked IsPast")
	}
	if !pastDetail.StartsAt.Before(now) {
		t.Fatalf("past event starts at %v, before %v", pastDetail.StartsAt, now)
	}
	if len(pastRegs) != 3 {
		t.Fatalf("past event has %d registrations, want 3", len(pastRegs))
	}
	var confirmed, waitlisted int
	for _, r := range pastRegs {
		switch r.Status {
		case registration.Confirmed:
			confirmed++
		case registration.Waitlisted:
			waitlisted++
		}
	}
	if confirmed != 2 || waitlisted != 1 {
		t.Fatalf("past event: %d confirmed, %d waitlisted; want 2 and 1", confirmed, waitlisted)
	}
}

// TestDemoShape guards the promise in the README: the default data has a full
// event with people waiting, so cancelling a seat visibly promotes someone.
func TestDemoShape(t *testing.T) {
	var full bool
	titles := map[string]bool{}
	for _, ev := range seed.Demo() {
		if titles[ev.Title] {
			t.Fatalf("duplicate demo title %q", ev.Title)
		}
		titles[ev.Title] = true
		if len(ev.People) > ev.Capacity {
			full = true
		}
	}
	if !full {
		t.Fatal("demo data has no full event with a waitlist")
	}
}

// TestDemoEventsFitTheirTemplates finds demo data that its own booking rules
// would refuse, which would stop the seed halfway.
func TestDemoEventsFitTheirTemplates(t *testing.T) {
	rules := map[string]registration.Rules{"": {}}
	for _, tmpl := range registration.BuiltinTemplates() {
		rules[tmpl.Key] = tmpl.Rules
	}
	looks := map[string]bool{}
	for _, l := range registration.BuiltinLooks() {
		looks[l.Key] = true
	}
	sites := append([]seed.Tenant{{Slug: "main", Look: "house", Events: seed.Demo()}}, seed.Tenants()...)
	for _, site := range sites {
		if !looks[site.Look] {
			t.Errorf("%s: no look %q", site.Slug, site.Look)
		}
		titles := map[string]bool{}
		for _, e := range site.Events {
			r, known := rules[e.Template]
			switch {
			case !known:
				t.Errorf("%s: %q has no template %q", site.Slug, e.Title, e.Template)
			case titles[e.Title]:
				t.Errorf("%s: two events are called %q", site.Slug, e.Title)
			case r.Conflict == registration.ConflictNoLine && len(e.People) > e.Capacity:
				t.Errorf("%s: %q keeps no waitlist but has %d people for %d places", site.Slug, e.Title, len(e.People), e.Capacity)
			case r.Voucher == registration.VoucherOff && e.Voucher != "":
				t.Errorf("%s: %q takes no vouchers", site.Slug, e.Title)
			case r.Voucher == registration.VoucherRequired && e.Voucher == "":
				t.Errorf("%s: %q needs a voucher", site.Slug, e.Title)
			case r.Window == registration.WindowRequired && e.ClosesHoursBefore == 0:
				t.Errorf("%s: %q needs a booking window", site.Slug, e.Title)
			}
			titles[e.Title] = true
		}
	}
}
