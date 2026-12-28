// Command bots sends a crowd of bots at a running server and checks what came
// out. Every bot wants one ticket and behaves like a visitor: it looks at the
// event, comes back while the door is busy, picks a seat, checks out, joins the
// waitlist, changes its mind or leaves.
//
// Point it at a throwaway copy only. It creates one tenant per scenario and
// never cleans up.
//
//	ADMIN_PASSWORD=... bots run    -n 1000000 -out runs
//	ADMIN_PASSWORD=... bots combos -n 500     -out runs
//	ADMIN_PASSWORD=... bots replay runs/concert-1000000.json.gz ...
//	bots publish -out ../web/public/bots runs/*-1000000.json.gz
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

func main() {
	if len(os.Args) < 2 {
		fail(fmt.Errorf("usage: bots run|combos|replay|publish [flags]"))
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	base := fs.String("base", "http://127.0.0.1:18090", "server under test")
	n := fs.Int("n", 1000, "bots per scenario")
	seed := fs.Uint64("seed", 1, "decides what every bot is like")
	out := fs.String("out", "runs", "folder for the recordings")
	only := fs.String("templates", "", "comma-separated template keys; empty is all")
	readers := fs.Int("readers", 128, "requests in flight for looking")
	writers := fs.Int("writers", 48, "requests in flight for booking")
	side := fs.Int("parallel", 1, "scenarios at the same time")
	_ = fs.Parse(os.Args[2:])

	if os.Args[1] == "publish" {
		if err := publish(fs.Args(), *out); err != nil {
			fail(err)
		}
		return
	}

	c, err := newClient(*base, os.Getenv("ADMIN_PASSWORD"), *readers+*writers)
	if err != nil {
		fail(err)
	}
	opts := options{bots: *n, seed: *seed, readers: *readers, writers: *writers}

	var jobs []func() (Summary, error)
	switch os.Args[1] {
	case "run":
		for _, t := range registration.BuiltinTemplates() {
			if *only != "" && !strings.Contains(","+*only+",", ","+t.Key+",") {
				continue
			}
			jobs = append(jobs, func() (Summary, error) {
				rec, err := runScenario(c, scenarioFor(t, *n), opts)
				if err != nil {
					return Summary{}, err
				}
				return rec.Summary, rec.save(filepath.Join(*out, fmt.Sprintf("%s-%d.json.gz", t.Key, *n)))
			})
		}
	case "combos":
		for _, sc := range combos(*n) {
			jobs = append(jobs, func() (Summary, error) {
				rec, err := runScenario(c, sc, opts)
				if err != nil {
					return Summary{}, err
				}
				return rec.Summary, rec.save(filepath.Join(*out, "combos", sc.Name+".json.gz"))
			})
		}
	case "replay":
		for _, file := range fs.Args() {
			jobs = append(jobs, func() (Summary, error) { return replay(c, file) })
		}
	default:
		fail(fmt.Errorf("unknown command %q", os.Args[1]))
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	bad := 0
	slots := make(chan struct{}, *side)
	for _, job := range jobs {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			sum, err := job()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				bad++
				fmt.Println("ERROR", err)
				return
			}
			if len(sum.Broken) > 0 {
				bad++
			}
			line, _ := json.Marshal(sum)
			fmt.Println(string(line))
		}()
	}
	wg.Wait()
	if bad > 0 {
		fail(fmt.Errorf("%d of %d scenarios failed", bad, len(jobs)))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "bots:", err)
	os.Exit(1)
}

// Scenario is one event the bots fight over.
type Scenario struct {
	Name      string
	Title     string
	Template  string
	Rules     *registration.Rules
	Kind      registration.Kind
	FlowSteps []registration.FlowStep
	Capacity  int
}

// titles name the events, so a recording reads like a night out.
var titles = map[string]string{
	"concert": "Paper Lanterns, Opening Night", "cinema": "The Cartographer's Dog",
	"limited": "One-Night Print Sale", "theatre": "A Small Museum of Rain",
	"match": "Harbour v. Highlands", "festival": "Low Tide Weekend",
	"workshop": "Wheel Throwing, First Steps", "members": "Members' Preview",
	"entry": "The Rain Museum, 10:00", "custom": "Community Evening",
}

// scenarioFor sizes a template's event to the crowd: small enough to sell out,
// large enough to be worth fighting over.
func scenarioFor(t registration.Template, bots int) Scenario {
	perRow := 20
	if t.SeatsPerRow != nil {
		perRow = *t.SeatsPerRow
	}
	rows := 6
	switch {
	case bots >= 500_000:
		rows = 30
	case bots >= 10_000:
		rows = 16
	}
	return Scenario{Name: t.Key, Title: titles[t.Key], Template: t.Key, Capacity: perRow * rows}
}

// combos is every combination of the booking rules the engine accepts, with
// and without checkout questions.
func combos(bots int) []Scenario {
	type seating struct {
		kind   registration.Kind
		choice registration.SeatChoice
		lines  []registration.Conflict
	}
	all := []registration.Conflict{registration.ConflictSeatLine, registration.ConflictEventLine, registration.ConflictNoLine}
	question := []registration.FlowStep{{
		Key: "meal", Title: "Meal", Kind: registration.FlowChoice, Required: true,
		Options: []registration.FlowOption{{ID: "rice", Label: "Rice"}, {ID: "noodles", Label: "Noodles"}},
	}}
	var out []Scenario
	for _, s := range []seating{
		{registration.KindSeated, registration.SeatPick, all},
		{registration.KindSeated, registration.SeatAssigned, all[1:]},
		{registration.KindGeneral, "", all[1:]},
	} {
		for _, line := range s.lines {
			for _, voucher := range []registration.VoucherUse{registration.VoucherOff, registration.VoucherOptional, registration.VoucherRequired} {
				for _, window := range []registration.WindowUse{registration.WindowOptional, registration.WindowRequired} {
					for _, limit := range []int{1, 4} {
						for _, hold := range []int{0, 5} {
							for _, steps := range [][]registration.FlowStep{{}, question} {
								if s.choice != registration.SeatPick && hold > 0 {
									continue // nothing to hold
								}
								name := fmt.Sprintf("%s-%s-%s-%s-%s-max%d-hold%d-q%d", s.kind, orNone(string(s.choice)), line, voucher, window, limit, hold, len(steps))
								out = append(out, Scenario{
									Name: strings.ReplaceAll(name, "_", ""), Title: name, Template: registration.CustomTemplate,
									Kind: s.kind, FlowSteps: steps, Capacity: max(16, bots/12/8*8),
									Rules: &registration.Rules{SeatChoice: s.choice, Conflict: line, MaxPerPerson: limit, HoldMinutes: hold, Voucher: voucher, Window: window},
								})
							}
						}
					}
				}
			}
		}
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

type options struct {
	bots             int
	seed             uint64
	readers, writers int
}

// runTag marks the tenants of one start of the program.
var runTag = time.Now().Format("0102150405")
