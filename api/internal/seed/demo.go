package seed

import (
	"strings"

	"github.com/TuanKietTran/event-seats/api/internal/registration"
)

// demoNames is the pool of demo people. Emails are derived from the names, so
// the pool must not repeat a name.
var demoNames = []string{
	"Odessa Pimm", "Bartholomew Finch", "Juniper Vance", "Tobias Quill",
	"Marigold Sato", "Felix Okonkwo-Bell", "Wren Castellano", "Rupert Nakamura",
	"Saffron Lindqvist", "Mortimer Dube", "Pip Alvarado", "Clementine Hartigan",
	"Dashiell Moreau", "Ottoline Brandt", "Barnaby Chukwu", "Seraphina Voss",
	"Ignatius Lopez", "Thistle Armitage", "Casimir Duarte", "Briar Kowalski",
	"Lucien Marsh", "Posy Adeyemi", "Fitz Thorne", "Marlowe Ishikawa",
	"Hattie Bergstrom", "Orson Delacroix", "Tamsin Oyelaran", "Gideon Pruitt",
	"Poppy Raghavan", "Evander Holt", "Nell Fairweather", "Augustin Ferreira",
	"Linnea Sorensen", "Kit Abernathy", "Rosalind Mbeki", "Jasper Quigley",
	"Wilhelmina Cho", "Theo Banerjee", "Ember Castellanos", "Leopold Nwosu",
	"Maisie Dragomir", "Silas Tran-Hale", "Beatrix Oduya", "Hugo Lindgren",
	"Cordelia Pak", "Ambrose Kaya", "Dahlia Ferreira", "Rafferty Boyle",
}

// crowd returns n people from the pool starting at index start and wrapping
// around. n must not exceed the pool size, so the emails inside one event stay
// unique.
func crowd(start, n int) []Person {
	people := make([]Person, 0, n)
	for i := 0; i < n; i++ {
		name := demoNames[(start+i)%len(demoNames)]
		email := strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.com"
		people = append(people, Person{Name: name, Email: email})
	}
	return people
}

// Showcase returns the extra demo events on top of the base set in Demo.
func Showcase() []Event {
	// Future seated events: some full with a waitlist, some with seats left.
	seated := []Event{
		{
			Title:        "Doomsday Bake-Off",
			StartsInDays: 3,
			Hour:         19,
			Minute:       30,
			Capacity:     24,
			Seating:      &Seating{PerRow: 6, Labels: registration.RowLabelsLetters, AisleAfter: 3},
			People:       crowd(0, 28),
		},
		{
			Title:        "Secret Words Night",
			StartsInDays: 5,
			Hour:         20,
			Minute:       0,
			Capacity:     16,
			Seating:      &Seating{PerRow: 8, Labels: registration.RowLabelsNumbers, AisleAfter: 4},
			People:       crowd(10, 2),
		},
		{
			Title:        "Interpretive Dance of the Tax Code",
			StartsInDays: 6,
			Hour:         18,
			Minute:       0,
			Capacity:     12,
			Seating:      &Seating{PerRow: 4, Labels: registration.RowLabelsLetters, AisleAfter: 2},
			People:       crowd(20, 15),
		},
		{
			Title:        "The Last Cheese Wheel Auction",
			StartsInDays: 9,
			Hour:         17,
			Minute:       0,
			Capacity:     18,
			Seating:      &Seating{PerRow: 6, Labels: registration.RowLabelsLetters, AisleAfter: 3},
			People:       crowd(5, 11),
		},
		{
			Title:        "Rubber Duck Debugging Championship",
			StartsInDays: 12,
			Hour:         14,
			Minute:       0,
			Capacity:     20,
			Seating:      &Seating{PerRow: 5, Labels: registration.RowLabelsNumbers},
			People:       crowd(30, 19),
		},
	}

	// Future general admission events.
	general := []Event{
		{
			Title:        "The Great Pigeon Summit",
			StartsInDays: 4,
			Hour:         11,
			Minute:       0,
			Capacity:     30,
			General:      true,
			People:       crowd(7, 34),
		},
		{
			Title:        "Cryptid Watch Potluck",
			StartsInDays: 8,
			Hour:         18,
			Minute:       0,
			Capacity:     20,
			General:      true,
			People:       crowd(15, 25),
		},
		{
			Title:        "Grumpy Wizards Open Mic",
			StartsInDays: 10,
			Hour:         19,
			Minute:       0,
			Capacity:     40,
			General:      true,
			People:       crowd(25, 18),
		},
		{
			Title:        "Whisper Disco",
			StartsInDays: 15,
			Hour:         21,
			Minute:       0,
			Capacity:     60,
			General:      true,
			People:       crowd(3, 41),
		},
		{
			Title:        "Midnight Pancake Symposium",
			StartsInDays: 18,
			Hour:         22,
			Minute:       30,
			Capacity:     25,
			General:      true,
			People:       crowd(12, 3),
		},
		{
			Title:        "Llama Karaoke for Beginners",
			StartsInDays: 21,
			Hour:         16,
			Minute:       0,
			Capacity:     35,
			General:      true,
			People:       crowd(40, 1),
		},
	}

	// Past events: they exist so the list has something in the past section.
	past := []Event{
		{
			Title:        "Apocalypse Garden Party",
			StartsInDays: -12,
			Hour:         15,
			Minute:       0,
			Capacity:     16,
			Seating:      &Seating{PerRow: 4, Labels: registration.RowLabelsLetters, AisleAfter: 2},
			People:       crowd(8, 19),
		},
		{
			Title:        "Haunted Spreadsheet Hour",
			StartsInDays: -5,
			Hour:         17,
			Minute:       0,
			Capacity:     30,
			General:      true,
			People:       crowd(18, 22),
		},
		{
			Title:        "Retro Toaster Appreciation Night",
			StartsInDays: -30,
			Hour:         19,
			Minute:       0,
			Capacity:     20,
			Seating:      &Seating{PerRow: 5, Labels: registration.RowLabelsNumbers},
			People:       crowd(28, 17),
		},
		{
			Title:        "Open Mic for Sentient Houseplants",
			StartsInDays: -2,
			Hour:         18,
			Minute:       30,
			Capacity:     15,
			General:      true,
			People:       crowd(35, 6),
		},
	}

	return append(append(seated, general...), past...)
}
