package seed

import (
	"context"
	"errors"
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

// programme is a season of events in every template: tours, films at several
// branches with waitlists per seat, sales with a booking window, workshops.
func programme() []Event {
	var out []Event
	add := func(e Event) { out = append(out, e) }

	for i, tour := range []struct {
		name  string
		price int64
	}{{"Low Tide Orchestra", 780_000}, {"Neon Rice Fields", 520_000}, {"The Borrowed Violins", 940_000}} {
		for j, city := range []string{"Hanoi", "Da Nang", "Hue", "Can Tho"} {
			// The first city is sold out with people waiting.
			capacity, people := 60, 18+7*i+5*j
			if j == 0 {
				capacity, people = 40, 46
			}
			add(Event{
				Title: tour.name + " in " + city, StartsInDays: 9 + 6*i + 3*j, Hour: 13, Capacity: capacity,
				Template: "concert", Series: tour.name, Venue: city, PriceMinor: tour.price,
				People: crowd(5*i+11*j, people), Voucher: "ENCORE20",
			})
		}
	}

	for i, film := range []string{"Midnight Ferry", "A Small Museum of Rain", "Grandmother Plays Chess"} {
		for j, branch := range []string{"Old Quarter", "West Lake", "Riverside"} {
			for k, show := range []struct {
				name string
				hour int
			}{{"matinee", 7}, {"evening", 12}} {
				e := Event{
					Title:        film + ", " + branch + " " + show.name,
					StartsInDays: 3 + 2*i + j, Hour: show.hour, Minute: 30, Capacity: 48,
					Template: "cinema", Series: film, Venue: branch, PriceMinor: 85_000 + 15_000*int64(k),
					People: crowd(7*i+3*j+k, 12+4*i+3*j+6*k), Voucher: "MATINEE10", Snacks: true,
				}
				if k == 1 {
					// People who want one seat and nothing else.
					e.WaitFor = []string{"A6", "A6", "A7", "B1"}[:2+j%3]
				}
				add(e)
			}
		}
	}

	for i, sale := range []struct {
		title    string
		capacity int
		people   int
	}{
		{"Sneaker Release: Dust Pink", 30, 30}, {"Chef's Table for Twelve", 12, 12},
		{"Rare Book Morning", 40, 23}, {"Rooftop Star Count", 35, 31}, {"Ceramics Seconds Sale", 45, 9},
	} {
		add(Event{
			Title: sale.title, StartsInDays: 5 + 3*i, Hour: 11, Capacity: sale.capacity,
			Template: "limited", Venue: "Studio 4", PriceMinor: 40_000 * int64(i+1), ClosesHoursBefore: 12,
			People: crowd(9*i, sale.people), Voucher: "ENCORE20",
		})
	}

	for i, title := range []string{"Bookbinding for Beginners", "Repair Cafe", "Night Photography Walk", "Letterpress Afternoon"} {
		add(Event{Title: title, StartsInDays: 4 + 4*i, Hour: 6, Capacity: 16, People: crowd(13*i, 10+3*i), Venue: "Workshop Hall"})
	}
	for i, title := range []string{"Low Tide Orchestra in Hai Phong", "The Borrowed Violins in Da Lat"} {
		add(Event{
			Title: title, StartsInDays: -8 - 9*i, Hour: 13, Capacity: 50, Template: "concert",
			PriceMinor: 700_000, People: crowd(17*i, 44), Voucher: "ENCORE20",
		})
	}
	return out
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

// Load brings in the whole demo data set. Running it again only adds what is
// missing.
func Load(ctx context.Context, store *registration.Store, now time.Time) (Result, error) {
	if err := RunVouchers(ctx, store, Vouchers()); err != nil {
		return Result{}, err
	}
	return Run(ctx, store, Demo(), now)
}
