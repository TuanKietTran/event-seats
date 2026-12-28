package seed

import (
	"context"
	"errors"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

const demoFilm = "The Lighthouse Keeper's Cat"

// Scenarios returns one demo event per booking template: a concert, one film
// at two branches of a cinema, and a limited event.
func Scenarios() []Event {
	return []Event{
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
	}
}

// Vouchers returns the demo codes: one for the film at every branch, and one
// for everything with only a few uses.
func Vouchers() []registration.Voucher {
	few := 10
	return []registration.Voucher{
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
