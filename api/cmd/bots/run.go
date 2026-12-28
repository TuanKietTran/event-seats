package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

const frameEvery = 250 * time.Millisecond

type voucherSpec struct {
	Code         string  `json:"code"`
	Label        string  `json:"label"`
	Kind         string  `json:"kind"`
	Value        int64   `json:"value"`
	MaxUses      *int    `json:"max_uses,omitempty"`
	MaxPerPerson int     `json:"max_per_person"`
	EventIDs     []int64 `json:"event_ids"`
}

// run is one crowd at one event. A bot is only its number: what it is like is
// derived from the number and the seed, so a million of them cost one queue
// entry each.
type run struct {
	c        *client
	opts     options
	site     string // /api/t/<slug>
	street   uint32 // where the addresses of this crowd start
	ev       registration.Event
	vouchers []voucherSpec
	start    time.Time

	live, inFlight, peakInFlight atomic.Int64
	looks, confirmed, waiting    atomic.Int64
	peakLive                     int
	soldOut                      atomic.Int64 // ms, 0 while there are places

	// regrets are the bookings whose bots will cancel once there is a line.
	regrets sync.Map // bot -> registration id
	unsure  atomic.Int64

	mu      sync.Mutex
	actions []Action
	frames  []Frame
	errs    int
	looksMs []uint16 // a sample of the look times
	writeMs []int
}

func newRun(c *client, sc Scenario, opts options) (*run, error) {
	slug := "bots-" + strconv.FormatInt(time.Now().UnixNano()%1e12, 36) + "-" + runTag
	if err := c.must("POST", "/api/tenants", http.StatusCreated, map[string]string{"slug": slug, "name": "Bots: " + sc.Name}, nil); err != nil {
		return nil, err
	}
	r := &run{c: c, opts: opts, site: "/api/t/" + slug, street: rand.Uint32()}
	now := time.Now().UTC()
	body := map[string]any{
		"title": sc.Title, "template": sc.Template, "capacity": sc.Capacity, "price_minor": 100_000,
		"starts_at":        now.Add(72 * time.Hour),
		"booking_opens_at": now.Add(-time.Minute), "booking_closes_at": now.Add(48 * time.Hour),
	}
	if sc.Rules != nil {
		body["rules"] = sc.Rules
		body["kind"] = sc.Kind
		body["flow_steps"] = sc.FlowSteps
	}
	if err := c.must("POST", r.site+"/events", http.StatusCreated, body, &r.ev); err != nil {
		return nil, err
	}
	if r.ev.Rules.Voucher != registration.VoucherOff {
		// One code for everybody, and one with too few uses to go round.
		few := max(2, sc.Capacity/10)
		r.vouchers = []voucherSpec{
			{Code: "DOORS10", Label: "Everybody", Kind: "percent", Value: 10, MaxPerPerson: 100, EventIDs: []int64{r.ev.ID}},
			{Code: "FEW50", Label: "The first few", Kind: "percent", Value: 50, MaxUses: &few, MaxPerPerson: 1, EventIDs: []int64{r.ev.ID}},
		}
		for _, v := range r.vouchers {
			if err := c.must("POST", r.site+"/vouchers", http.StatusCreated, v, nil); err != nil {
				return nil, err
			}
		}
	}
	r.start = time.Now()
	return r, nil
}

func runScenario(c *client, sc Scenario, opts options) (*Recording, error) {
	r, err := newRun(c, sc, opts)
	if err != nil {
		return nil, err
	}
	r.crowd()
	sum, err := r.finish()
	sum.Name = sc.Name
	return &Recording{Summary: sum, Event: r.ev, Vouchers: r.vouchers, Frames: r.frames, Actions: r.actions}, err
}

// crowd lets every bot in at once and returns when the last one has left.
func (r *run) crowd() {
	n := r.opts.bots
	// Both queues hold the whole crowd, so nobody ever blocks on them.
	looking := make(chan uint32, n)
	booking := make(chan uint32, n)
	done := make(chan struct{})
	r.live.Store(int64(n))
	r.peakLive = n
	r.start = time.Now()
	for b := range n {
		looking <- uint32(b)
	}
	leave := func() {
		if r.live.Add(-1) == 0 {
			close(done)
		}
	}

	// Bots that found the door busy come back after a few seconds.
	var laterMu sync.Mutex
	var later [40][]uint32 // one slot per 100 ms
	slot := 0
	comeBack := func(b uint32, rng *rand.Rand) {
		laterMu.Lock()
		i := (slot + 10 + rng.IntN(29)) % len(later)
		later[i] = append(later[i], b)
		laterMu.Unlock()
	}

	// How many of the late ones bother to join the waitlist.
	waiters := 0
	if r.ev.Rules.Conflict != registration.ConflictNoLine {
		waiters = max(10, r.ev.Capacity)
	}
	var joined, atDoor atomic.Int64
	var wg sync.WaitGroup
	for range r.opts.readers {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				case b := <-looking:
					rng := r.mind(b, uint64(r.looks.Load()))
					places, ok := r.look(b)
					if r.unsure.Load() > 0 {
						if _, regrets := r.regrets.Load(b); regrets {
							if joined.Load() >= int64(waiters) && places <= 0 || r.live.Load() <= r.unsure.Load() {
								atDoor.Add(1)
								booking <- b
							} else {
								comeBack(b, rng)
							}
							continue
						}
					}
					switch {
					case !ok:
						comeBack(b, rng)
					case places > 0 && atDoor.Load() < int64(2*r.opts.writers):
						atDoor.Add(1)
						booking <- b
					case places > 0:
						comeBack(b, rng)
					case int(joined.Add(1)) <= waiters:
						atDoor.Add(1)
						booking <- b
					default:
						leave()
					}
				}
			}
		})
	}
	for range r.opts.writers {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				case b := <-booking:
					if id, regrets := r.regrets.LoadAndDelete(b); regrets {
						r.cancel(b, id.(int64))
						r.unsure.Add(-1)
					} else {
						r.visit(b)
					}
					atDoor.Add(-1)
					if _, stays := r.regrets.Load(b); stays {
						comeBack(b, r.mind(b, 1))
					} else {
						leave()
					}
				}
			}
		})
	}
	wg.Go(func() {
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		next := time.Duration(0)
		for {
			if at := time.Since(r.start); at >= next {
				r.frame()
				next += frameEvery
			}
			select {
			case <-done:
				return
			case <-tick.C:
				laterMu.Lock()
				slot = (slot + 1) % len(later)
				back := later[slot]
				later[slot] = nil
				laterMu.Unlock()
				for _, b := range back {
					looking <- b
				}
			}
		}
	})
	wg.Wait()
	r.frame()
}

// mind is a bot's own source of chance.
func (r *run) mind(b uint32, salt uint64) *rand.Rand {
	return rand.New(rand.NewPCG(r.opts.seed<<32|uint64(b), salt))
}

func (r *run) frame() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frames = append(r.frames, Frame{
		T: int(time.Since(r.start).Milliseconds()), Live: int(r.live.Load()), Looks: int(r.looks.Load()),
		Confirmed: int(r.confirmed.Load()), Waiting: int(r.waiting.Load()),
	})
}

// timed sends a request and keeps count of how many are under way.
func (r *run) timed(method, path string, b uint32, admin bool, body, dst any) (int, time.Duration) {
	in := r.inFlight.Add(1)
	for {
		peak := r.peakInFlight.Load()
		if in <= peak || r.peakInFlight.CompareAndSwap(peak, in) {
			break
		}
	}
	t0 := time.Now()
	status, err := r.c.send(method, path, r.street+b, admin, body, dst)
	took := time.Since(t0)
	r.inFlight.Add(-1)
	if err != nil || status >= 500 {
		r.mu.Lock()
		r.errs++
		r.mu.Unlock()
	}
	return status, took
}

// look opens the event list and returns how many places it shows.
func (r *run) look(b uint32) (places int, ok bool) {
	var raw []byte
	status, took := r.timed("GET", r.site+"/events", b, false, nil, &raw)
	n := r.looks.Add(1)
	if n%64 == 0 || r.opts.bots < 10_000 {
		r.mu.Lock()
		r.looksMs = append(r.looksMs, uint16(min(took.Milliseconds(), 65535)))
		r.mu.Unlock()
	}
	if status != http.StatusOK {
		return 0, false
	}
	taken, waiting := number(raw, `"confirmed_count":`), number(raw, `"waitlisted_count":`)
	r.confirmed.Store(int64(taken))
	r.waiting.Store(int64(waiting))
	places = r.ev.Capacity - taken
	if waiting > 0 {
		places = 0
	}
	if places <= 0 {
		r.soldOut.CompareAndSwap(0, time.Since(r.start).Milliseconds())
	}
	return places, true
}

// number reads the integer after key without decoding a million documents.
func number(raw []byte, key string) int {
	_, rest, _ := bytes.Cut(raw, []byte(key))
	n := 0
	for _, c := range rest {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// visit is what a bot does once it is through the door.
func (r *run) visit(b uint32) {
	rng := r.mind(b, 0)
	code := ""
	if len(r.vouchers) > 0 && (r.ev.Rules.Voucher == registration.VoucherRequired || rng.IntN(3) == 0) {
		code = r.vouchers[0].Code
		if rng.IntN(3) == 0 {
			code = r.vouchers[1].Code
		}
	}
	bk := booking{voucher: code}
	switch rng.IntN(40) {
	case 0: // turns up without the code or the answer
		if r.ev.Rules.Voucher == registration.VoucherRequired {
			bk.voucher = ""
		}
		bk.blank = true
	case 1:
		if bk.voucher != "" {
			bk.voucher = "MADEUP"
		}
	}

	var reg registration.Registration
	for try := 0; ; try++ {
		if r.ev.Rules.SeatChoice == registration.SeatPick && !r.pick(b, rng, &bk) {
			return
		}
		var status int
		reg, status = r.book(b, bk)
		if status == http.StatusCreated {
			break
		}
		if bk.token != "" { // the checkout failed: give the seat back
			r.release(b, bk.seat, bk.token)
		}
		if try == 1 || bk.voucher != r.few() {
			return
		}
		bk = booking{voucher: r.everybody()} // the few were gone, pay more
	}

	// Some bring friends, and a few of those ask for more than allowed.
	if limit := r.ev.Rules.MaxPerPerson; rng.IntN(10) == 0 {
		for range min(limit, 1+rng.IntN(4)) {
			more := booking{voucher: r.everybody()}
			if r.ev.Rules.SeatChoice == registration.SeatPick && !r.pick(b, rng, &more) {
				break
			}
			if _, status := r.book(b, more); status != http.StatusCreated {
				if more.token != "" {
					r.release(b, more.seat, more.token)
				}
				break
			}
		}
	}
	if rng.IntN(12) == 0 {
		r.unsure.Add(1)
		r.regrets.Store(b, reg.ID)
	}
}

func (r *run) everybody() string {
	if r.ev.Rules.Voucher != registration.VoucherRequired {
		return ""
	}
	return r.vouchers[0].Code
}

func (r *run) few() string {
	if len(r.vouchers) == 0 {
		return "none"
	}
	return r.vouchers[1].Code
}

type booking struct {
	seat    string
	line    bool // ask for seat without a hold
	token   string
	voucher string
	blank   bool
}

// pick chooses a seat from the map and holds it. It reports whether the bot
// goes on to book, either the held seat or a place in line.
func (r *run) pick(b uint32, rng *rand.Rand, bk *booking) bool {
	for range 4 {
		var d struct {
			Held  []string       `json:"held_seats"`
			Taken []string       `json:"taken_seats"`
			Waits map[string]int `json:"seat_waits"`
		}
		status, _ := r.timed("GET", fmt.Sprintf("%s/events/%d", r.site, r.ev.ID), b, false, nil, &d)
		if status != http.StatusOK {
			return false
		}
		gone := make(map[string]bool, len(d.Held)+len(d.Taken))
		for _, s := range slices.Concat(d.Held, d.Taken) {
			gone[s] = true
		}
		var free []string
		for i := range r.ev.Capacity {
			if s := seatLabel(i, r.ev); !gone[s] && d.Waits[s] == 0 {
				free = append(free, s)
			}
		}
		if len(free) == 0 {
			if r.ev.Rules.Conflict == registration.ConflictNoLine {
				return false
			}
			// Waits for a good seat, or for any.
			if rng.IntN(4) > 0 {
				bk.seat, bk.line = seatLabel(rng.IntN(max(1, r.ev.Capacity/4)), r.ev), true
			}
			return true
		}
		// Everybody wants the front, so many ask for the same few seats.
		seat := free[rng.IntN(max(1, min(len(free), 60)))]
		status, token := r.hold(b, seat)
		if status == http.StatusCreated {
			if rng.IntN(12) == 0 {
				r.release(b, seat, token)
				return false
			}
			bk.seat, bk.token = seat, token
			return true
		}
	}
	return false
}

func (r *run) hold(b uint32, seat string) (int, string) {
	var h struct {
		Token string `json:"hold_token"`
	}
	status, took := r.timed("POST", fmt.Sprintf("%s/events/%d/holds", r.site, r.ev.ID), b, false, map[string]string{"seat": seat}, &h)
	r.note(Action{Bot: b, Do: "hold", Seat: seat, Status: status}, took)
	return status, h.Token
}

func (r *run) release(b uint32, seat, token string) int {
	status, took := r.timed("DELETE", r.site+"/holds/"+token, b, false, nil, nil)
	r.note(Action{Bot: b, Do: "release", Seat: seat, Status: status}, took)
	return status
}

func (r *run) book(b uint32, bk booking) (registration.Registration, int) {
	body := map[string]any{"name": fmt.Sprintf("Bot %d", b), "email": fmt.Sprintf("bot%d@example.com", b)}
	if bk.token != "" {
		body["hold_token"] = bk.token
	} else if bk.line && bk.seat != "" {
		body["seat"] = bk.seat
	}
	if bk.voucher != "" {
		body["voucher_code"] = bk.voucher
	}
	answers := registration.Answers{}
	for _, step := range r.ev.FlowSteps {
		if step.Required && !bk.blank {
			answers[step.Key] = []string{step.Options[int(b)%len(step.Options)].ID}
		}
	}
	body["answers"] = answers
	var reg registration.Registration
	status, took := r.timed("POST", fmt.Sprintf("%s/events/%d/registrations", r.site, r.ev.ID), b, false, body, &reg)
	a := Action{Bot: b, Do: "book", Seat: bk.seat, Line: bk.line, Voucher: bk.voucher, Blank: bk.blank, Status: status, Got: string(reg.Status), ID: reg.ID}
	if reg.Seat != nil {
		a.Seat = *reg.Seat
	}
	r.note(a, took)
	return reg, status
}

func (r *run) cancel(b uint32, id int64) int {
	// People cancel through a link in a mail. The organizer's button ends in
	// the same place and needs no mail server.
	status, took := r.timed("POST", fmt.Sprintf("%s/registrations/%d/cancel", r.site, id), b, true, nil, nil)
	r.note(Action{Bot: b, Do: "cancel", Status: status, ID: id}, took)
	return status
}

func (r *run) note(a Action, took time.Duration) {
	a.T = int(time.Since(r.start).Milliseconds())
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions = append(r.actions, a)
	r.writeMs = append(r.writeMs, int(took.Milliseconds()))
}

// finish checks the rules against what the organizer sees. Freed seats reach the
// waitlist through a job, so it gives them up to 20 seconds.
func (r *run) finish() (Summary, error) {
	closed := time.Now()
	took := closed.Sub(r.start)
	slices.Sort(r.looksMs)
	slices.Sort(r.writeMs)
	for {
		var d detail
		if err := r.c.must("GET", fmt.Sprintf("%s/events/%d", r.site, r.ev.ID), http.StatusOK, nil, &d); err != nil {
			return Summary{}, err
		}
		s := Summary{
			Template: r.ev.Template, Rules: r.ev.Rules, Capacity: r.ev.Capacity, Bots: r.opts.bots,
			PeakLive: r.peakLive, PeakInFlight: int(r.peakInFlight.Load()), Seconds: took.Seconds(),
			SoldOutAt: float64(r.soldOut.Load()) / 1000, Looks: int(r.looks.Load()),
			LooksPerSec: int(float64(r.looks.Load()) / took.Seconds()),
			LookP99Ms:   int(p99(r.looksMs)), WriteP99Ms: p99(r.writeMs),
			Actions: map[string]int{}, Errors: r.errs, Broken: []string{},
			Confirmed: d.count(registration.Confirmed), Waiting: d.count(registration.Waitlisted), Cancelled: d.count(registration.Cancelled),
		}
		for _, a := range r.actions {
			s.Actions[a.Do+" "+strconv.Itoa(a.Status)]++
		}
		check(r, d, &s)
		if len(s.Broken) == 0 || time.Since(closed) > 20*time.Second {
			s.SettledMs = int(time.Since(closed).Milliseconds())
			return s, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func p99[T uint16 | int](sorted []T) T {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[len(sorted)*99/100]
}

type detail struct {
	Held          []string                    `json:"held_seats"`
	Registrations []registration.Registration `json:"registrations"`
}

func (d detail) count(st registration.Status) int {
	n := 0
	for _, reg := range d.Registrations {
		if reg.Status == st {
			n++
		}
	}
	return n
}

// check lists every promise of the engine that the run broke.
func check(r *run, d detail, s *Summary) {
	broken := func(format string, args ...any) { s.Broken = append(s.Broken, fmt.Sprintf(format, args...)) }
	rules := r.ev.Rules
	if s.Errors > 0 {
		broken("%d requests failed", s.Errors)
	}
	if s.Confirmed > s.Capacity {
		broken("%d confirmed for %d places", s.Confirmed, s.Capacity)
	}
	if len(d.Held) > 0 {
		broken("%d seats still held", len(d.Held))
	}

	seats, people := map[string]int{}, map[string]int{}
	byID := map[int64]registration.Registration{}
	few := 0
	for _, reg := range d.Registrations {
		byID[reg.ID] = reg
		if reg.Status != registration.Confirmed && reg.Status != registration.Waitlisted {
			continue
		}
		people[strings.ToLower(reg.Email)]++
		if reg.DiscountMinor == reg.PriceMinor/2 {
			few++
		}
		if reg.Status == registration.Confirmed && r.ev.Kind == registration.KindSeated {
			if reg.Seat == nil {
				broken("booking %d has no seat", reg.ID)
				continue
			}
			seats[*reg.Seat]++
		}
		if rules.Voucher == registration.VoucherRequired && reg.DiscountMinor == 0 {
			broken("booking %d got in without a code", reg.ID)
		}
	}
	for seat, n := range seats {
		if n > 1 {
			broken("seat %s sold %d times", seat, n)
		}
	}
	for who, n := range people {
		if n > rules.MaxPerPerson {
			broken("%s has %d bookings, %d allowed", who, n, rules.MaxPerPerson)
		}
	}
	if len(r.vouchers) > 1 && few > *r.vouchers[1].MaxUses {
		broken("code %s used %d times, %d allowed", r.vouchers[1].Code, few, *r.vouchers[1].MaxUses)
	}

	// Every answer a bot got must still be what the organizer sees.
	cancelled := map[int64]bool{}
	for _, a := range r.actions {
		if a.Do == "cancel" && a.Status == http.StatusOK {
			cancelled[a.ID] = true
		}
	}
	var out, still []registration.Registration // off the waitlist, and still on it
	for _, a := range r.actions {
		if a.Do != "book" || a.Status != http.StatusCreated {
			continue
		}
		reg, ok := byID[a.ID]
		switch {
		case !ok:
			broken("booking %d is lost", a.ID)
		case cancelled[a.ID] != (reg.Status == registration.Cancelled):
			broken("booking %d is %s", a.ID, reg.Status)
		case cancelled[a.ID]:
		case a.Got == string(registration.Confirmed) && reg.Status != registration.Confirmed:
			broken("booking %d lost its place", a.ID)
		case a.Got == string(registration.Confirmed) && reg.Seat != nil && *reg.Seat != a.Seat:
			broken("booking %d moved from %s to %s", a.ID, a.Seat, *reg.Seat)
		case a.Got == string(registration.Waitlisted) && reg.Status == registration.Confirmed:
			s.Promoted++
			out = append(out, reg)
		case reg.Status == registration.Waitlisted:
			still = append(still, reg)
		}
	}

	if rules.Conflict == registration.ConflictNoLine {
		if s.Waiting > 0 {
			broken("%d people wait although there is no waitlist", s.Waiting)
		}
		return
	}
	// First come, first served: nobody still waiting asked before somebody
	// who got off the same line.
	free := s.Capacity - s.Confirmed
	last := map[string]registration.Registration{}
	line := func(reg registration.Registration) string {
		if rules.Conflict == registration.ConflictSeatLine && reg.WantedSeat != nil {
			return *reg.WantedSeat
		}
		return ""
	}
	for _, reg := range out {
		if l, ok := last[line(reg)]; !ok || before(l, reg) {
			last[line(reg)] = reg
		}
	}
	for _, reg := range still {
		if l, ok := last[line(reg)]; ok && before(reg, l) {
			broken("booking %d waited longer than %d, which got a place", reg.ID, l.ID)
		}
		if free > 0 && (line(reg) == "" || seats[line(reg)] == 0) {
			broken("booking %d waits although there is a place for it", reg.ID)
		}
	}
}

func before(a, b registration.Registration) bool {
	if a.CreatedAt.Equal(b.CreatedAt) {
		return a.ID < b.ID
	}
	return a.CreatedAt.Before(b.CreatedAt)
}

// seatLabel names seat i (0-based), as the seat map does.
func seatLabel(i int, ev registration.Event) string {
	row, place := i / *ev.SeatsPerRow, i%*ev.SeatsPerRow+1
	if *ev.RowLabels == registration.RowLabelsNumbers {
		return fmt.Sprintf("%d-%d", row+1, place)
	}
	name := ""
	for n := row + 1; n > 0; n = (n - 1) / 26 {
		name = string(rune('A'+(n-1)%26)) + name
	}
	return name + strconv.Itoa(place)
}
