package registration_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// scenario is an event under test with short helpers for what people do.
type scenario struct {
	t     *testing.T
	store *registration.Store
	pool  *pgxpool.Pool
	ev    registration.EventSummary
}

func newScenario(t *testing.T, template string, capacity int, change func(*registration.CreateOptions)) *scenario {
	t.Helper()
	store, pool := openTestStore(t)
	opts := registration.CreateOptions{Template: template}
	if change != nil {
		change(&opts)
	}
	ev := createEvent(t, store, pool, t.Name(), time.Now().UTC().Add(48*time.Hour), capacity, opts)
	return &scenario{t, store, pool, ev}
}

func (s *scenario) book(name, seat string) (*registration.Registration, error) {
	return s.store.Book(context.Background(), s.ev.ID, registration.BookingRequest{
		Name: name, Email: name + "@example.com", Seat: seat,
	})
}

func (s *scenario) mustBook(name, seat string, want registration.Status) *registration.Registration {
	s.t.Helper()
	reg, err := s.book(name, seat)
	if err != nil {
		s.t.Fatalf("%s books %q: %v", name, seat, err)
	}
	if reg.Status != want {
		s.t.Fatalf("%s books %q: status %s, want %s", name, seat, reg.Status, want)
	}
	return reg
}

// cancel cancels and runs the seat.released step the queue would run.
func (s *scenario) cancel(reg *registration.Registration) {
	s.t.Helper()
	if _, _, err := s.store.Cancel(context.Background(), reg.ID); err != nil {
		s.t.Fatalf("cancel %s: %v", reg.Name, err)
	}
	if _, err := s.store.PromoteNext(context.Background(), s.ev.ID); err != nil {
		s.t.Fatalf("promote: %v", err)
	}
}

func (s *scenario) wantSeat(reg *registration.Registration, seat string) {
	s.t.Helper()
	got, err := s.store.Registration(context.Background(), reg.ID)
	if err != nil {
		s.t.Fatal(err)
	}
	have := "waiting"
	if got.Status != registration.Waitlisted {
		have = string(got.Status)
		if got.Seat != nil {
			have = *got.Seat
		}
	}
	if have != seat {
		s.t.Errorf("%s has %s, want %s", reg.Name, have, seat)
	}
}

func wantErr(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: err = %v, want %v", what, err, want)
	}
}

// The same story under both conflict rules: Any joins the line first and takes
// any seat, then Fan asks for A2. When A2 comes back, the rule decides.
func TestConflictRuleDecidesWhoGetsAFreedSeat(t *testing.T) {
	for _, tc := range []struct {
		template          string
		anySeat, fanSeat  string
		fanWaitlistNumber int
	}{
		{"cinema", "waiting", "A2", 1},
		{"concert", "A2", "waiting", 2},
	} {
		t.Run(tc.template, func(t *testing.T) {
			s := newScenario(t, tc.template, 2, nil)
			s.mustBook("one", "A1", registration.Confirmed)
			two := s.mustBook("two", "A2", registration.Confirmed)
			any := s.mustBook("any", "", registration.Waitlisted)
			fan := s.mustBook("fan", "A2", registration.Waitlisted)
			if *fan.WaitlistPosition != tc.fanWaitlistNumber {
				t.Errorf("fan is #%d, want #%d", *fan.WaitlistPosition, tc.fanWaitlistNumber)
			}

			s.cancel(two)
			s.wantSeat(any, tc.anySeat)
			s.wantSeat(fan, tc.fanSeat)
		})
	}
}

func TestTakenSeatWhileOthersAreFree(t *testing.T) {
	// Concert: there is no line for one seat, so pick another.
	s := newScenario(t, "concert", 3, nil)
	s.mustBook("one", "A1", registration.Confirmed)
	_, err := s.book("two", "A1")
	wantErr(t, "taken seat", err, registration.ErrSeatTaken)

	// Cinema: wait for that seat, even though others are free. Nobody else is
	// held up by it.
	c := newScenario(t, "cinema", 3, nil)
	one := c.mustBook("one", "A1", registration.Confirmed)
	two := c.mustBook("two", "A1", registration.Waitlisted)
	c.mustBook("three", "", registration.Confirmed)
	c.cancel(one)
	c.wantSeat(two, "A1")
}

func TestLimitedEvent(t *testing.T) {
	opens, closes := time.Now().UTC().Add(time.Hour), time.Now().UTC().Add(3*time.Hour)
	s := newScenario(t, "limited", 1, func(o *registration.CreateOptions) {
		o.BookingOpensAt, o.BookingClosesAt = &opens, &closes
	})

	_, err := s.book("early", "")
	wantErr(t, "before opening", err, registration.ErrBookingNotOpen)

	s.store.SetNowFunc(func() time.Time { return opens.Add(time.Minute) })
	first := s.mustBook("first", "", registration.Confirmed)
	_, err = s.book("second", "")
	wantErr(t, "sold out", err, registration.ErrNoSeats)
	s.cancel(first)
	s.mustBook("second", "", registration.Confirmed)

	s.store.SetNowFunc(func() time.Time { return closes })
	_, err = s.book("late", "")
	wantErr(t, "after closing", err, registration.ErrBookingClosed)

	_, err = s.store.CreateEvent(context.Background(), "No window", opens.Add(48*time.Hour), 1,
		registration.CreateOptions{Template: "limited"})
	wantErr(t, "limited event without a window", err, registration.ErrInvalidInput)
}

func TestSeatHolds(t *testing.T) {
	ctx := context.Background()
	s := newScenario(t, "cinema", 2, nil)
	start := time.Now().UTC()
	s.store.SetNowFunc(func() time.Time { return start })

	h1, err := s.store.CreateSeatHold(ctx, s.ev.ID, "A1")
	if err != nil {
		t.Fatal(err)
	}
	if got := h1.ExpiresAt.Sub(start).Round(time.Second); got != 5*time.Minute {
		t.Errorf("cinema hold lasts %s, want 5m", got)
	}
	_, err = s.store.CreateSeatHold(ctx, s.ev.ID, "A1")
	wantErr(t, "second hold of A1", err, registration.ErrSeatTaken)
	_, err = s.store.CreateSeatHold(ctx, s.ev.ID, "A3")
	wantErr(t, "hold beyond capacity", err, registration.ErrInvalidInput)

	// A held seat is gone for people who book without a hold.
	s.mustBook("walkin", "", registration.Confirmed)
	waiter := s.mustBook("waiter", "", registration.Waitlisted)

	// Checking out turns the hold into the booking, once.
	req := registration.BookingRequest{Name: "holder", Email: "holder@example.com", HoldToken: h1.HoldToken}
	holder, err := s.store.Book(ctx, s.ev.ID, req)
	if err != nil || holder.Seat == nil || *holder.Seat != "A1" {
		t.Fatalf("checkout = %+v, %v, want seat A1", holder, err)
	}
	_, err = s.store.Book(ctx, s.ev.ID, req)
	wantErr(t, "hold used twice", err, registration.ErrHoldNotFound)

	// A freed seat somebody waits for cannot be held by a newcomer first.
	if _, _, err := s.store.Cancel(ctx, holder.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.store.CreateSeatHold(ctx, s.ev.ID, "A1")
	wantErr(t, "hold ahead of the waitlist", err, registration.ErrSeatTaken)
	if _, err := s.store.PromoteNext(ctx, s.ev.ID); err != nil {
		t.Fatal(err)
	}
	s.wantSeat(waiter, "A1")

	// An abandoned hold goes to the waitlist when it expires; a given-up one
	// goes there right away.
	for _, giveUp := range []bool{false, true} {
		s := newScenario(t, "concert", 1, nil)
		s.store.SetNowFunc(func() time.Time { return start })
		hold, err := s.store.CreateSeatHold(ctx, s.ev.ID, "A1")
		if err != nil {
			t.Fatal(err)
		}
		next := s.mustBook("next", "", registration.Waitlisted)
		if giveUp {
			_, err = s.store.ReleaseSeatHold(ctx, hold.HoldToken)
		} else {
			s.store.SetNowFunc(func() time.Time { return start.Add(11 * time.Minute) })
			_, err = s.store.SweepHolds(ctx)
		}
		if err != nil {
			t.Fatal(err)
		}
		s.wantSeat(next, "A1")
	}
}

func TestPersonLimitAndAnswers(t *testing.T) {
	ctx := context.Background()
	s := newScenario(t, "concert", 10, func(o *registration.CreateOptions) {
		o.FlowSteps = []registration.FlowStep{{
			Key: "meal", Title: "Meal", Kind: registration.FlowChoice, Required: true,
			Options: []registration.FlowOption{{ID: "veg", Label: "Vegetarian"}, {ID: "fish", Label: "Fish"}},
		}}
	})
	book := func(a registration.Answers) error {
		reg, err := s.store.Book(ctx, s.ev.ID, registration.BookingRequest{Name: "Fan", Email: "fan@example.com", Answers: a})
		if err == nil && (reg.Seat == nil || reg.Answers["meal"][0] != "veg") {
			t.Errorf("booking = %+v, want a seat and the answer", reg)
		}
		return err
	}
	for _, bad := range []registration.Answers{nil, {"meal": {"beef"}}, {"meal": {"veg", "fish"}}, {"meal": {"veg"}, "x": {"y"}}} {
		wantErr(t, fmt.Sprintf("answers %v", bad), book(bad), registration.ErrInvalidInput)
	}
	for i := 0; i < 4; i++ {
		if err := book(registration.Answers{"meal": {"veg"}}); err != nil {
			t.Fatalf("booking %d: %v", i+1, err)
		}
	}
	wantErr(t, "fifth booking", book(registration.Answers{"meal": {"veg"}}), registration.ErrPersonLimit)
}

func TestTemplatesAreCopiedIntoEvents(t *testing.T) {
	ctx := context.Background()
	store, pool := openTestStore(t)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM event_templates WHERE key = 'test-gala'`) })

	gala := registration.Template{
		Key: "test-gala", Name: "Gala", Kind: registration.KindGeneral, Capacity: 30,
		Rules: registration.Rules{
			Conflict: registration.ConflictEventLine, MaxPerPerson: 2,
			Voucher: registration.VoucherRequired, Window: registration.WindowOptional,
		},
	}
	if _, err := store.SaveTemplate(ctx, gala); err != nil {
		t.Fatal(err)
	}
	ev := createEvent(t, store, pool, "Gala night", time.Now().UTC().Add(time.Hour), 0, registration.CreateOptions{Template: "test-gala"})
	if ev.Capacity != 30 || ev.Rules != gala.Rules || ev.Kind != registration.KindGeneral {
		t.Errorf("event = %+v, want the template's values", ev.Event)
	}

	gala.Rules.MaxPerPerson = 5
	if _, err := store.SaveTemplate(ctx, gala); err != nil {
		t.Fatal(err)
	}
	if got, err := store.FetchEvent(ctx, ev.ID); err != nil || got.Rules.MaxPerPerson != 2 {
		t.Errorf("event follows the template after it was created: %+v, %v", got.Rules, err)
	}

	gala.Key = "cinema"
	_, err := store.SaveTemplate(ctx, gala)
	wantErr(t, "overwriting a built-in template", err, registration.ErrInvalidInput)
	gala.Key, gala.Rules.Conflict = "test-gala", registration.ConflictSeatLine
	_, err = store.SaveTemplate(ctx, gala)
	wantErr(t, "a line per seat without seats", err, registration.ErrInvalidInput)
}

func TestVouchers(t *testing.T) {
	ctx := context.Background()
	price := func(o *registration.CreateOptions) { o.PriceMinor, o.Series = 90_000, t.Name() }
	a, b := newScenario(t, "cinema", 40, price), newScenario(t, "cinema", 40, price)
	other := newScenario(t, "cinema", 40, func(o *registration.CreateOptions) { o.PriceMinor = 90_000 })

	code := fmt.Sprintf("FILM-%d", a.ev.ID)
	const uses = 5
	v, err := a.store.CreateVoucher(ctx, registration.Voucher{
		Code: code, Kind: registration.VoucherPercent, Value: 15, MaxUses: intPtr(uses), Series: t.Name(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = a.pool.Exec(ctx, `DELETE FROM voucher_redemptions WHERE voucher_id = $1`, v.ID)
		_, _ = a.pool.Exec(ctx, `DELETE FROM vouchers WHERE id = $1`, v.ID)
	})
	book := func(s *scenario, name string) (*registration.Registration, error) {
		return s.store.Book(ctx, s.ev.ID, registration.BookingRequest{Name: name, Email: name + "@example.com", Voucher: code})
	}

	// Twenty people race for five uses across two screenings.
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := map[*scenario][]*registration.Registration{}
	for i := 0; i < 20; i++ {
		s := []*scenario{a, b}[i%2]
		wg.Go(func() {
			reg, err := book(s, fmt.Sprintf("racer%d", i))
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				won[s] = append(won[s], reg)
			} else if !errors.Is(err, registration.ErrVoucherUsedUp) {
				t.Errorf("racer %d: %v", i, err)
			}
		})
	}
	wg.Wait()
	if n := len(won[a]) + len(won[b]); n != uses {
		t.Fatalf("%d bookings used the voucher, want %d", n, uses)
	}
	_, err = book(other, "outsider")
	wantErr(t, "voucher of another series", err, registration.ErrVoucherInvalid)

	// Cancelling gives the use back, and the sheet shows both sides of it.
	s := a
	if len(won[a]) == 0 {
		s = b
	}
	first := won[s][0]
	if first.DiscountMinor != 13_500 {
		t.Errorf("discount = %d, want 13500", first.DiscountMinor)
	}
	s.cancel(first)
	if _, err := book(s, "patient"); err != nil {
		t.Errorf("booking with the returned use: %v", err)
	}
	sheet, err := s.store.VoucherSheet(ctx, s.ev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheet.Vouchers) != 1 || sheet.Vouchers[0].Used != uses || sheet.Vouchers[0].UsedHere != len(won[s]) ||
		sheet.Vouchers[0].DiscountHereMinor != int64(len(won[s]))*13_500 || len(sheet.Entries) != len(won[s])+1 {
		t.Errorf("sheet = %+v with %d entries, want %d used here", sheet.Vouchers, len(sheet.Entries), len(won[s]))
	}
	for _, e := range sheet.Entries {
		if (e.ReleasedAt != nil) != (e.RegistrationID == first.ID) {
			t.Errorf("entry %+v: only the cancelled booking should be released", e)
		}
	}
}

func TestLayoutEditKeepsPromisedSeats(t *testing.T) {
	ctx := context.Background()
	s := newScenario(t, "concert", 60, nil) // rows of 20
	s.mustBook("back", "C5", registration.Confirmed)
	for what, p := range map[string]registration.EventPatch{
		"renaming rows":  {RowLabels: labelPtr(registration.RowLabelsNumbers)},
		"shorter rows":   {SeatsPerRow: intPtr(15)},
		"dropping row C": {Capacity: intPtr(40)},
	} {
		_, err := s.store.UpdateEvent(ctx, s.ev.ID, p)
		wantErr(t, what, err, registration.ErrSeatsAssigned)
	}
	if _, err := s.store.UpdateEvent(ctx, s.ev.ID, registration.EventPatch{Capacity: intPtr(45), AisleAfter: intPtr(5)}); err != nil {
		t.Errorf("an edit that keeps C5: %v", err)
	}
}

// Whatever people do at the same time, no seat is given twice, the event is
// never oversold and nobody waits next to a seat they could have.
func TestNothingIsOversoldUnderMixedLoad(t *testing.T) {
	for _, template := range []string{"concert", "cinema"} {
		t.Run(template, func(t *testing.T) {
			ctx := context.Background()
			const capacity = 12
			s := newScenario(t, template, capacity, nil)
			seat := func() string { return fmt.Sprintf("A%d", rand.IntN(capacity)+1) }
			expected := func(err error) bool {
				for _, ok := range []error{registration.ErrSeatTaken, registration.ErrNoSeats, registration.ErrHoldNotFound} {
					if errors.Is(err, ok) {
						return true
					}
				}
				return err == nil
			}

			var wg sync.WaitGroup
			for p := 0; p < 30; p++ {
				wg.Go(func() {
					for i := 0; i < 6; i++ {
						req := registration.BookingRequest{Name: "P", Email: fmt.Sprintf("p%d-%d@example.com", p, i)}
						switch rand.IntN(3) {
						case 0:
							hold, err := s.store.CreateSeatHold(ctx, s.ev.ID, seat())
							if !expected(err) {
								t.Errorf("hold: %v", err)
							}
							if err != nil {
								continue
							}
							if rand.IntN(3) == 0 {
								if _, err := s.store.ReleaseSeatHold(ctx, hold.HoldToken); err != nil {
									t.Errorf("release: %v", err)
								}
								continue
							}
							req.HoldToken = hold.HoldToken
						case 1:
							req.Seat = seat()
						}
						reg, err := s.store.Book(ctx, s.ev.ID, req)
						if !expected(err) {
							t.Errorf("book: %v", err)
						}
						if err == nil && rand.IntN(2) == 0 {
							if _, _, err := s.store.Cancel(ctx, reg.ID); err != nil {
								t.Errorf("cancel: %v", err)
							}
							if _, err := s.store.PromoteNext(ctx, s.ev.ID); err != nil {
								t.Errorf("promote: %v", err)
							}
						}
					}
				})
			}
			wg.Wait()

			ev, regs, err := s.store.EventDetail(ctx, s.ev.ID)
			if err != nil {
				t.Fatal(err)
			}
			taken := map[string]bool{}
			waitingAny := false
			for _, r := range regs {
				if r.Status == registration.Confirmed {
					if r.Seat == nil || taken[*r.Seat] {
						t.Errorf("registration %d confirmed on seat %v: missing or given twice", r.ID, r.Seat)
						continue
					}
					taken[*r.Seat] = true
				}
				waitingAny = waitingAny || r.Status == registration.Waitlisted && r.WantedSeat == nil
			}
			if ev.ConfirmedCount > capacity {
				t.Errorf("%d confirmed for %d seats", ev.ConfirmedCount, capacity)
			}
			oneLine := template == "concert"
			if ev.ConfirmedCount < capacity && (waitingAny || oneLine && ev.WaitlistedCount > 0) {
				t.Errorf("%d of %d seats booked while people wait for any seat", ev.ConfirmedCount, capacity)
			}
			for _, r := range regs {
				if r.Status == registration.Waitlisted && r.WantedSeat != nil && !oneLine && !taken[*r.WantedSeat] {
					t.Errorf("registration %d waits for %s, which is free", r.ID, *r.WantedSeat)
				}
			}
		})
	}
}
