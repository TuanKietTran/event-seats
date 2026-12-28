package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// Reel is a recording cut down to what the /bots page draws.
type Reel struct {
	Summary Summary `json:"summary"`
	Title   string  `json:"title"`
	Kind    string  `json:"kind"`
	PerRow  int     `json:"per_row"`
	Aisle   int     `json:"aisle"`
	// Moves are [ms, what, place]: 0 frees a place, 1 holds it, 2 books it,
	// 3 passes it on to somebody from the waitlist.
	Moves [][3]int `json:"moves"`
	// Crowd is [ms, bots on the site, looks so far, waiting].
	Crowd [][4]int `json:"crowd"`
}

const (
	free = iota
	held
	booked
	passedOn
)

// publish writes one reel per recording and an index of all of them.
func publish(files []string, out string) error {
	var index []Summary
	for _, file := range files {
		rec, err := load(file)
		if err != nil {
			return err
		}
		reel, err := cut(rec)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if err := writeJSON(filepath.Join(out, rec.Summary.Name+".json"), reel); err != nil {
			return err
		}
		index = append(index, rec.Summary)
	}
	return writeJSON(filepath.Join(out, "index.json"), index)
}

func writeJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func cut(rec *Recording) (*Reel, error) {
	ev := rec.Event
	r := &Reel{Summary: rec.Summary, Title: ev.Title, Kind: string(ev.Kind)}
	at := map[string]int{}
	if ev.Kind == registration.KindSeated {
		r.PerRow, r.Aisle = *ev.SeatsPerRow, *ev.AisleAfter
		for i := range ev.Capacity {
			at[seatLabel(i, ev)] = i
		}
	}
	state := make([]int, ev.Capacity)
	move := func(t, what, place int) {
		state[place] = what
		r.Moves = append(r.Moves, [3]int{t, what, place})
	}
	// A general event has no seats, so its places fill up in order.
	open := func() int {
		for i, s := range state {
			if s == free {
				return i
			}
		}
		return -1
	}
	waiting := 0
	places := map[int64]int{} // confirmed booking -> place
	inLine := map[int64]bool{}
	for _, a := range rec.Actions {
		switch {
		case a.Do == "hold" && a.Status == http.StatusCreated:
			move(a.T, held, at[a.Seat])
		case a.Do == "release" && a.Status == http.StatusNoContent, a.Do == "release" && a.Status == http.StatusOK:
			move(a.T, free, at[a.Seat])
		case a.Do == "book" && a.Got == string(registration.Confirmed):
			place := open()
			if ev.Kind == registration.KindSeated {
				place = at[a.Seat]
			}
			if place < 0 {
				continue // counted below
			}
			places[a.ID] = place
			move(a.T, booked, place)
		case a.Do == "book" && a.Got == string(registration.Waitlisted):
			inLine[a.ID] = true
			waiting++
		case a.Do == "cancel" && inLine[a.ID]:
			waiting--
		case a.Do == "cancel" && a.Status == http.StatusOK:
			place, ok := places[a.ID]
			if !ok {
				continue
			}
			if waiting > 0 {
				waiting--
				move(a.T, passedOn, place)
			} else {
				move(a.T, free, place)
			}
		}
	}
	taken := 0
	for _, s := range state {
		if s == booked || s == passedOn {
			taken++
		}
	}
	// Answers can arrive out of order, so allow for the few under way.
	if diff := taken - rec.Summary.Confirmed; diff < -2 || diff > 2 {
		return nil, fmt.Errorf("the reel ends with %d places taken, the run with %d", taken, rec.Summary.Confirmed)
	}

	// Every frame until it sold out, then about a hundred.
	calm := int(rec.Summary.SoldOutAt*1000) + 5000
	every := max(1, len(rec.Frames)/100)
	for i, f := range rec.Frames {
		if f.T <= calm || i%every == 0 || i == len(rec.Frames)-1 {
			r.Crowd = append(r.Crowd, [4]int{f.T, f.Live, f.Looks, f.Waiting})
		}
	}
	// The last bot left before the last returned places were given out.
	r.Crowd[len(r.Crowd)-1][3] = rec.Summary.Waiting
	return r, nil
}
