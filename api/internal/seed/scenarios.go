package seed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

const demoFilm = "The Lighthouse Keeper's Cat"

// Scenarios returns one demo event per booking template: a concert, one film
// at two branches of a cinema, and a limited event.
func Scenarios() []Event {
	return append([]Event{
		{
			Title: "Paper Lanterns: Winter Tour", StartsInDays: 20, Hour: 20, Capacity: 80,
			Template: "concert", Venue: "Riverside Hall", PriceMinor: 650_000,
			People: crowd(0, 31),
		},
		{
			Title: demoFilm + ", Old Quarter", StartsInDays: 2, Hour: 19, Capacity: 36,
			Template: "cinema", Series: demoFilm, Venue: "Old Quarter", PriceMinor: 95_000,
			People: crowd(12, 22),
		},
		{
			Title: demoFilm + ", West Lake", StartsInDays: 2, Hour: 21, Capacity: 24,
			Template: "cinema", Series: demoFilm, Venue: "West Lake", PriceMinor: 110_000,
			People: crowd(4, 9),
		},
		{
			Title: "One-Night Print Sale", StartsInDays: 6, Hour: 18, Capacity: 25,
			Template: "limited", Venue: "Studio 4", PriceMinor: 50_000, ClosesHoursBefore: 24,
			People: crowd(20, 17),
		},
	}, programme()...)
}

// programme is a season of events in every template on the main site.
func programme() []Event {
	out := tours([]string{"Hanoi", "Da Nang", "Hue", "Can Tho"},
		tour{"Low Tide Orchestra", 780_000}, tour{"Neon Rice Fields", 520_000}, tour{"The Borrowed Violins", 940_000})
	out = append(out, films([]string{"Old Quarter", "West Lake", "Riverside"},
		"Midnight Ferry", "A Small Museum of Rain", "Grandmother Plays Chess")...)
	out = append(out, sales("Studio 4",
		sale{"Sneaker Release: Dust Pink", 30, 30}, sale{"Chef's Table for Twelve", 12, 12},
		sale{"Rare Book Morning", 40, 23}, sale{"Rooftop Star Count", 35, 31}, sale{"Ceramics Seconds Sale", 45, 9})...)
	out = append(out, workshops("Workshop Hall",
		"Bookbinding for Beginners", "Repair Cafe", "Night Photography Walk", "Letterpress Afternoon")...)
	out = append(out, more()...)
	return append(out, past("Low Tide Orchestra in Hai Phong", "The Borrowed Violins in Da Lat")...)
}

// more has one event for each of the other templates.
func more() []Event {
	return []Event{
		{
			Title: "The Understudies", StartsInDays: 7, Hour: 12, Minute: 30, Capacity: 84,
			Template: "theatre", Venue: "Old Market Theatre", PriceMinor: 320_000, People: crowd(3, 41), Voucher: "ENCORE20",
		},
		{
			Title: "Harbour v. Highlands", StartsInDays: 11, Hour: 12, Capacity: 120, ClosesHoursBefore: 2,
			Template: "match", Venue: "Riverside Ground", PriceMinor: 150_000, People: crowd(8, 44),
			Answers: registration.Answers{"side": {"home"}},
		},
		{
			Title: "Low Tide Weekend", StartsInDays: 40, Hour: 3, Capacity: 400,
			Template: "festival", Venue: "Long Sand", PriceMinor: 1_200_000, People: crowd(0, 48), Voucher: "ENCORE20",
		},
		{
			Title: "Bread for Beginners", StartsInDays: 8, Hour: 2, Capacity: 12,
			Template: "workshop", Venue: "Workshop Hall", PriceMinor: 420_000, People: crowd(21, 15),
			Answers: registration.Answers{"level": {"first"}},
		},
		{
			Title: "Members' Preview: Winter Prints", StartsInDays: 5, Hour: 11, Capacity: 40, ClosesHoursBefore: 6,
			Template: "members", Venue: "Studio 4", PriceMinor: 60_000, People: crowd(30, 18), Voucher: "ENCORE20",
		},
		{
			Title: "The Rain Museum, 10:00", StartsInDays: 3, Hour: 3, Capacity: 40,
			Template: "entry", Venue: "The Rain Museum", PriceMinor: 80_000, People: crowd(15, 27), Voucher: "MATINEE10",
		},
	}
}

type tour struct {
	name  string
	price int64
}

// tours plays each tour in each city. The first city is sold out with people
// waiting.
func tours(cities []string, list ...tour) []Event {
	var out []Event
	for i, t := range list {
		for j, city := range cities {
			capacity, people := 60, 18+7*i+5*j
			if j == 0 {
				capacity, people = 40, 46
			}
			out = append(out, Event{
				Title: t.name + " in " + city, StartsInDays: 9 + 6*i + 3*j, Hour: 13, Capacity: capacity,
				Template: "concert", Series: t.name, Venue: city, PriceMinor: t.price,
				People: crowd(5*i+11*j, people), Voucher: "ENCORE20",
			})
		}
	}
	return out
}

// films shows each film at each branch, afternoon and evening. In the evening
// some people wait for one seat and want no other.
func films(branches []string, titles ...string) []Event {
	var out []Event
	for i, film := range titles {
		for j, branch := range branches {
			for k, show := range []string{"matinee", "evening"} {
				e := Event{
					Title:        film + ", " + branch + " " + show,
					StartsInDays: 3 + 2*i + j, Hour: 7 + 5*k, Minute: 30, Capacity: 48,
					Template: "cinema", Series: film, Venue: branch, PriceMinor: 85_000 + 15_000*int64(k),
					People: crowd(7*i+3*j+k, 12+4*i+3*j+6*k), Voucher: "MATINEE10", Snacks: true,
				}
				if k == 1 {
					e.WaitFor = []string{"A6", "A6", "A7", "B1"}[:2+j%3]
				}
				out = append(out, e)
			}
		}
	}
	return out
}

type sale struct {
	title    string
	capacity int
	people   int
}

// sales are limited events: a booking window and one place per person.
func sales(venue string, list ...sale) []Event {
	var out []Event
	for i, s := range list {
		out = append(out, Event{
			Title: s.title, StartsInDays: 5 + 3*i, Hour: 11, Capacity: s.capacity,
			Template: "limited", Venue: venue, PriceMinor: 40_000 * int64(i+1), ClosesHoursBefore: 12,
			People: crowd(9*i, s.people), Voucher: "ENCORE20",
		})
	}
	return out
}

func workshops(venue string, titles ...string) []Event {
	var out []Event
	for i, title := range titles {
		out = append(out, Event{
			Title: title, StartsInDays: 4 + 4*i, Hour: 6, Capacity: 16, People: crowd(13*i, 10+3*i), Venue: venue,
		})
	}
	return out
}

// past are concerts that are over.
func past(titles ...string) []Event {
	var out []Event
	for i, title := range titles {
		out = append(out, Event{
			Title: title, StartsInDays: -8 - 9*i, Hour: 13, Capacity: 50, Template: "concert",
			PriceMinor: 700_000, People: crowd(17*i, 44), Voucher: "ENCORE20",
		})
	}
	return out
}

// Tenant is a demo tenant with its own programme.
type Tenant struct {
	Slug, Name string
	Look       string
	Events     []Event
}

// Tenants returns the demo tenants. They have no password, so only the site
// owner can manage them until one is set.
func Tenants() []Tenant {
	return append([]Tenant{
		{"harbour-hall", "Harbour Hall", "hall", append(
			tours([]string{"Main Hall", "Dockside Stage", "Garden Terrace"},
				tour{"Copper Choir", 690_000}, tour{"Slow Weather", 450_000},
				tour{"Percussion for Nine Buckets", 380_000}, tour{"The Night Ferry Band", 820_000}),
			past("Copper Choir: Opening Night", "Harbour Hall Open Day Concert")...)},
		{"lantern-cinemas", "Lantern Cinemas", "cinema", films([]string{"Lantern Central", "Lantern Riverside", "Lantern Hillside"},
			"The Cartographer's Dog", "Eleven Umbrellas", "Last Bus to Sapa", "Midnight Ferry")},
		{"north-studio", "North Studio", "studio", append(
			sales("North Studio", sale{"Glaze Seconds Sale", 40, 33}, sale{"Indigo Dye Day", 14, 14},
				sale{"Print Fair Early Entry", 45, 28}, sale{"Supper Club: Smoke and Citrus", 18, 17}),
			workshops("North Studio", "Wheel Throwing, First Steps", "Risograph in an Afternoon",
				"Basket Weaving", "Zine Night", "Natural Inks")...)},
	}, lookTenants()...)
}

// Vouchers returns the demo codes: one for the film at every branch, and one
// for everything with only a few uses.
func Vouchers() []registration.Voucher {
	few := 10
	return []registration.Voucher{
		{Code: "ENCORE20", Label: "Season opening", Kind: registration.VoucherPercent, Value: 20, MaxPerPerson: 100, AllEvents: true},
		{Code: "MATINEE10", Label: "10,000 off any showing", Kind: registration.VoucherAmount, Value: 10_000, Currency: registration.DefaultCurrency, MaxPerPerson: 100, AllEvents: true},
		{Code: "CATNIP15", Label: "15% off the film, any branch", Kind: registration.VoucherPercent, Value: 15, Series: demoFilm},
		{Code: "FIRST10", Label: "50,000 off for the first ten", Kind: registration.VoucherAmount, Value: 50_000, Currency: registration.DefaultCurrency, MaxUses: &few, AllEvents: true},
	}
}

// RunVouchers creates the vouchers whose code does not exist yet.
func RunVouchers(ctx context.Context, store *registration.Store, vouchers []registration.Voucher) error {
	for _, v := range vouchers {
		if _, err := store.CreateVoucher(ctx, v); err != nil && !errors.Is(err, registration.ErrVoucherCodeTaken) {
			return err
		}
	}
	return nil
}

// Load brings in the whole demo data set, tenants included. Running it again
// only adds what is missing.
func Load(ctx context.Context, store *registration.Store, now time.Time) (Result, error) {
	res, err := load(ctx, store, Demo(), now)
	if err != nil {
		return res, err
	}
	for _, t := range Tenants() {
		tenant, err := store.CreateTenant(ctx, registration.NewTenant{Slug: t.Slug, Name: t.Name})
		if errors.Is(err, registration.ErrTenantSlugTaken) {
			tenant, err = store.TenantBySlug(ctx, t.Slug)
		}
		if errors.Is(err, registration.ErrTenantNotFound) {
			continue // paused by the owner
		}
		if err != nil {
			return res, err
		}
		if tenant.Look == "" { // never chosen, so nobody's choice is lost
			if err := store.For(tenant.ID).SetSiteLook(ctx, t.Look); err != nil {
				return res, err
			}
		}
		more, err := load(ctx, store.For(tenant.ID), t.Events, now)
		res.Created, res.Skipped = append(res.Created, more.Created...), append(res.Skipped, more.Skipped...)
		if err != nil {
			return res, fmt.Errorf("tenant %s: %w", t.Slug, err)
		}
	}
	return res, nil
}

func load(ctx context.Context, store *registration.Store, events []Event, now time.Time) (Result, error) {
	if err := RunVouchers(ctx, store, Vouchers()); err != nil {
		return Result{}, err
	}
	return Run(ctx, store, events, now)
}
