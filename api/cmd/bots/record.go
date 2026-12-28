package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// Recording is everything needed to watch a run again or to send it again.
type Recording struct {
	Summary  Summary            `json:"summary"`
	Event    registration.Event `json:"event"`
	Vouchers []voucherSpec      `json:"vouchers"`
	Frames   []Frame            `json:"frames"`
	Actions  []Action           `json:"actions"`
}

// Frame is the crowd at one moment, every 250 ms.
type Frame struct {
	T         int `json:"t"` // ms since the doors opened
	Live      int `json:"live"`
	Looks     int `json:"looks"` // so far
	Confirmed int `json:"confirmed"`
	Waiting   int `json:"waiting"`
}

// Action is one request that tried to change something, in the order the
// answers came back. Looks are only counted, in the frames.
type Action struct {
	T       int    `json:"t"`
	Bot     uint32 `json:"b"`
	Do      string `json:"do"`          // hold, release, book, cancel
	Seat    string `json:"s,omitempty"` // held, asked for or received
	Line    bool   `json:"w,omitempty"` // asked to wait for Seat without holding it
	Voucher string `json:"v,omitempty"`
	Blank   bool   `json:"q,omitempty"` // left out a required answer
	Status  int    `json:"r"`           // HTTP status
	Got     string `json:"g,omitempty"` // confirmed or waitlisted
	ID      int64  `json:"id,omitempty"`
}

// Summary is the result of a run.
type Summary struct {
	Name     string             `json:"name"`
	Template string             `json:"template"`
	Rules    registration.Rules `json:"rules"`
	Capacity int                `json:"capacity"`
	Bots     int                `json:"bots"`
	// PeakLive is how many bots were on the site at the same moment: arrived,
	// had their first request queued and had not left yet.
	PeakLive int `json:"peak_live"`
	// PeakInFlight is how many of their requests the server held at once.
	PeakInFlight int     `json:"peak_in_flight"`
	Seconds      float64 `json:"seconds"`
	SoldOutAt    float64 `json:"sold_out_seconds,omitempty"`
	Looks        int     `json:"looks"`
	LooksPerSec  int     `json:"looks_per_second"`
	LookP99Ms    int     `json:"look_p99_ms"`
	WriteP99Ms   int     `json:"write_p99_ms"`

	// SettledMs is how long after the last bot left every rule held.
	SettledMs int `json:"settled_ms"`

	Actions   map[string]int `json:"actions"` // "book 201": 12
	Confirmed int            `json:"confirmed"`
	Waiting   int            `json:"waiting"`
	Cancelled int            `json:"cancelled"`
	Promoted  int            `json:"promoted"` // left the waitlist with a place
	Errors    int            `json:"errors"`   // no answer, or a 5xx
	Broken    []string       `json:"broken"`   // rules that did not hold
	Replayed  *Replayed      `json:"replayed,omitempty"`
}

// Replayed compares a run with its recording.
type Replayed struct {
	Actions int `json:"actions"`
	Same    int `json:"same"` // same status and outcome as recorded
}

func (r *Recording) save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	if err := json.NewEncoder(z).Encode(r); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	return f.Close()
}

func load(path string) (*Recording, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	var r Recording
	return &r, json.NewDecoder(z).Decode(&r)
}

// replay sends the recorded requests again, one after the other in the
// recorded order, to a fresh copy of the event.
func replay(c *client, path string) (Summary, error) {
	rec, err := load(path)
	if err != nil {
		return Summary{}, err
	}
	ev := rec.Event
	sc := Scenario{
		Name: rec.Summary.Name, Title: ev.Title, Template: ev.Template, Rules: &ev.Rules,
		Kind: ev.Kind, FlowSteps: ev.FlowSteps, Capacity: ev.Capacity,
	}
	r, err := newRun(c, sc, options{bots: rec.Summary.Bots, seed: 1})
	if err != nil {
		return Summary{}, err
	}
	res := &Replayed{Actions: len(rec.Actions)}
	holds := map[uint32]string{} // bot -> token
	ids := map[int64]int64{}     // recorded booking -> new one
	for _, a := range rec.Actions {
		status, got, id := 0, "", int64(0)
		switch a.Do {
		case "hold":
			var token string
			status, token = r.hold(a.Bot, a.Seat)
			if status == http.StatusCreated {
				holds[a.Bot] = token
			}
		case "release":
			status = r.release(a.Bot, a.Seat, holds[a.Bot])
			delete(holds, a.Bot)
		case "book":
			b := booking{seat: a.Seat, line: a.Line, token: holds[a.Bot], voucher: a.Voucher, blank: a.Blank}
			reg, st := r.book(a.Bot, b)
			status, got, id = st, string(reg.Status), reg.ID
			if st == http.StatusCreated {
				delete(holds, a.Bot)
				ids[a.ID] = id
			}
		case "cancel":
			status = r.cancel(a.Bot, ids[a.ID])
		}
		if status == a.Status && got == a.Got {
			res.Same++
		}
	}
	sum, err := r.finish()
	sum.Name, sum.Replayed = "replay of "+filepath.Base(path), res
	if err == nil && (sum.Confirmed != rec.Summary.Confirmed) {
		sum.Broken = append(sum.Broken, fmt.Sprintf("replay ended with %d confirmed, the recording with %d", sum.Confirmed, rec.Summary.Confirmed))
	}
	return sum, err
}
