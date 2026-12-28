package seed

import (
	"fmt"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// show is one line of a demo site's programme, repeated on each of its days.
// A run of several days is a series.
type show struct {
	title, venue string
	days         []int
	hour         int // UTC
	capacity     int
	people       int // on the first day; later days sell fewer
	price        int64
}

// season is a programme in one booking template. Everybody gives the same
// answers at checkout, for the templates that ask something.
func season(template string, closesHoursBefore int, answers registration.Answers, list ...show) []Event {
	var out []Event
	for i, s := range list {
		for j, day := range s.days {
			e := Event{
				Title: s.title, StartsInDays: day, Hour: s.hour, Capacity: s.capacity,
				Template: template, Venue: s.venue, PriceMinor: s.price, ClosesHoursBefore: closesHoursBefore,
				People: crowd(7*i+11*j, max(3, s.people-6*j)), Answers: answers, Voucher: "ENCORE20",
			}
			if template == "match" || template == "workshop" { // they take no codes
				e.Voucher = ""
			}
			if len(s.days) > 1 {
				e.Series = s.title
				e.Title += fmt.Sprintf(", day %d", j+1)
				if template == "theatre" || template == "concert" {
					e.Title = s.title + []string{", first night", ", second night", ", third night", ", last night"}[j]
				}
			}
			out = append(out, e)
		}
	}
	return out
}

// lookTenants are demo sites that each show one of the built-in looks with a
// programme it suits.
func lookTenants() []Tenant {
	var (
		home  = registration.Answers{"side": {"home"}}
		first = registration.Answers{"level": {"first"}}
	)
	return []Tenant{
		{"old-market-theatre", "Old Market Theatre", "playhouse", season("theatre", 0, nil,
			show{"The Understudies", "Main stage", []int{4, 5, 6, 7}, 12, 84, 41, 320_000},
			show{"A Door in the Wrong Wall", "Main stage", []int{12, 13, 14}, 12, 84, 33, 320_000},
			show{"Letters Nobody Posted", "The Loft", []int{9, 10}, 13, 36, 40, 240_000},
			show{"The Tailor's Apology", "The Loft", []int{18, 19}, 13, 36, 21, 240_000},
			show{"Mister Umbrella Goes Home", "Main stage", []int{23}, 3, 84, 38, 180_000})},
		{"riverside-ground", "Riverside Ground", "terrace", season("match", 2, home,
			show{"Riverside v. Highlands", "Riverside Ground", []int{3}, 12, 120, 48, 150_000},
			show{"Riverside v. Salt Town", "Riverside Ground", []int{10}, 12, 120, 37, 150_000},
			show{"Riverside Women v. Old Port", "Riverside Ground", []int{12}, 9, 120, 44, 120_000},
			show{"Riverside v. North Bank", "Riverside Ground", []int{17}, 12, 120, 29, 150_000},
			show{"Youth Cup, Semi-final", "Training Ground", []int{20}, 2, 40, 46, 50_000},
			show{"Riverside v. Lantern Hill", "Riverside Ground", []int{24}, 12, 120, 22, 150_000},
			show{"Riverside Women v. Mill Lane", "Riverside Ground", []int{26}, 9, 120, 18, 120_000},
			show{"City Cup Final", "Riverside Ground", []int{38}, 12, 160, 48, 260_000})},
		{"long-sand", "Long Sand", "field", append(season("festival", 0, nil,
			show{"Low Tide Weekend", "Long Sand", []int{40}, 3, 400, 48, 1_200_000},
			show{"The Slow Food Field", "Upper Meadow", []int{41}, 4, 200, 36, 350_000},
			show{"Kites Before Breakfast", "The Dunes", []int{42}, 0, 80, 41, 90_000}),
			season("concert", 0, nil,
				show{"Low Tide Orchestra", "Driftwood Stage", []int{40}, 12, 60, 46, 480_000},
				show{"Neon Rice Fields", "Driftwood Stage", []int{41}, 13, 60, 39, 480_000},
				show{"The Borrowed Violins", "Lighthouse Stage", []int{42}, 11, 40, 47, 420_000},
				show{"Percussion for Nine Buckets", "Lighthouse Stage", []int{41}, 9, 40, 17, 260_000})...)},
		{"rain-museum", "The Rain Museum", "museum", append(season("entry", 0, nil,
			show{"Morning Entry", "All galleries", []int{2, 3, 4, 5}, 3, 40, 34, 80_000},
			show{"Afternoon Entry", "All galleries", []int{2, 3, 4, 5}, 7, 40, 28, 80_000}),
			season("members", 6, nil,
				show{"Late Opening: Umbrellas of the City", "East Wing", []int{4}, 12, 40, 26, 60_000},
				show{"Curator's Walk: Forty Kinds of Drizzle", "West Wing", []int{9}, 10, 20, 18, 60_000})...)},
		{"hilltop-observatory", "Hilltop Observatory", "observatory", append(season("entry", 0, nil,
			show{"Saturn Through the Big Lens", "Main dome", []int{3, 4}, 12, 24, 27, 160_000},
			show{"The Winter Triangle", "Roof terrace", []int{7}, 13, 40, 31, 120_000},
			show{"Moonrise Picnic", "South lawn", []int{16}, 11, 60, 35, 140_000}),
			season("workshop", 0, first,
				show{"Photograph the Night Sky", "Classroom", []int{6}, 11, 12, 15, 380_000},
				show{"Build a Pocket Telescope", "Classroom", []int{14}, 2, 12, 9, 420_000})...)},
		{"paper-mill", "Paper Mill Press", "press", append(season("workshop", 0, first,
			show{"Set a Page by Hand", "Composing room", []int{4, 11}, 2, 10, 13, 450_000},
			show{"Marbled Endpapers", "Wet studio", []int{6, 13}, 6, 12, 11, 390_000},
			show{"Linocut in Three Colors", "Press room", []int{8}, 2, 14, 14, 420_000},
			show{"Sew a Notebook", "Bindery", []int{15}, 6, 16, 8, 290_000}),
			season("limited", 24, nil,
				show{"Misprint Sale", "Front shop", []int{9}, 3, 45, 45, 20_000})...)},
		{"ferry-line", "Ferry Line", "ferry", season("entry", 0, nil,
			show{"Sunset Crossing", "Pier 1", []int{2, 3, 4, 5}, 10, 60, 48, 110_000},
			show{"First Boat to the Islands", "Pier 3", []int{3, 4, 5}, 0, 48, 33, 140_000},
			show{"Night Market Boat", "Pier 1", []int{6, 13}, 12, 60, 42, 180_000},
			show{"Whale Watch", "Pier 2", []int{8, 15}, 1, 30, 36, 520_000})},
		{"glasshouse", "Glasshouse Gardens", "glasshouse", append(season("entry", 0, nil,
			show{"The Palm House at Dawn", "Palm House", []int{3, 4}, 0, 30, 32, 90_000},
			show{"Orchid Week", "Orchid Room", []int{8, 9, 10}, 3, 50, 41, 120_000},
			show{"Supper Among the Ferns", "Fern House", []int{12}, 12, 36, 39, 680_000}),
			season("workshop", 0, first,
				show{"Prune Without Fear", "Potting shed", []int{5}, 2, 12, 10, 260_000},
				show{"Pressed Flowers", "Potting shed", []int{11}, 7, 14, 16, 240_000},
				show{"A Terrarium to Take Home", "Potting shed", []int{17}, 7, 14, 6, 350_000})...)},
		{"low-ceiling", "Low Ceiling", "basement", append(season("concert", 0, nil,
			show{"Copper Choir, Unplugged", "The Cellar", []int{3}, 14, 40, 45, 250_000},
			show{"Slow Weather", "The Cellar", []int{5, 6}, 14, 40, 37, 250_000},
			show{"Nine Hours of One Chord", "The Cellar", []int{12}, 11, 40, 12, 180_000},
			show{"The Night Ferry Band", "The Cellar", []int{19, 20}, 14, 40, 46, 300_000}),
			season("limited", 6, nil,
				show{"Open Decks", "Back room", []int{8}, 13, 30, 30, 50_000})...)},
		{"long-table", "Long Table", "table", season("limited", 24, nil,
			show{"Supper Club: Smoke and Citrus", "The Kitchen", []int{4, 11, 18}, 12, 24, 24, 750_000},
			show{"Twelve Courses, No Forks", "The Kitchen", []int{7}, 12, 16, 16, 950_000},
			show{"Sunday Pho, Shared Pots", "The Yard", []int{6, 13}, 3, 40, 31, 180_000},
			show{"Bread and Butter Breakfast", "The Yard", []int{9}, 0, 30, 14, 120_000},
			show{"Plum Week Dinner", "The Kitchen", []int{16}, 12, 24, 18, 820_000})},
	}
}
