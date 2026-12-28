# Booking engine

A concert, a film showing and a limited event are the same thing with different
rules: a number of places, people who want them, and a decision about who gets
one. The engine has one booking path. What differs between scenarios is data.

## Templates and rules

A **template** is a scenario: seat layout, capacity, rules and extra checkout
steps. Creating an event copies the template's values into the event, and any
value can be overridden. Changing a template later never changes an existing
event.

| Rule | Values | Meaning |
| --- | --- | --- |
| `seat_choice` | `pick`, `assigned` | The booker picks a seat, or gets the first free one. Empty for general admission. |
| `conflict` | `seat_line`, `event_line`, `no_line` | Who gets a contested place, see below. |
| `max_per_person` | 1 to 10 | Active bookings (confirmed or waiting) per email. |
| `hold_minutes` | 0 to 60 | How long a picked seat stays reserved during checkout. 0 uses `HOLD_TTL`. |
| `voucher` | `off`, `optional`, `required` | Whether a booking takes, or needs, a voucher code. |
| `window` | `optional`, `required` | Whether the event must have opening and closing times. |

| Template | Kind | Conflict | Per person | Hold | Window |
| --- | --- | --- | --- | --- | --- |
| `concert` | seated, pick | `event_line` | 4 | 10 min | optional |
| `cinema` | seated, pick | `seat_line` | 8 | 5 min | optional |
| `limited` | general | `no_line` | 1 | none | required |
| `theatre` | seated, assigned | `event_line` | 6 | none | optional |
| `match` | seated, pick | `seat_line` | 4 | 3 min | required |
| `festival` | general | `event_line` | 6 | none | optional |
| `workshop` | general | `event_line` | 1 | none | optional |
| `members` | seated, pick, code required | `no_line` | 2 | 10 min | required |
| `entry` | general | `event_line` | 8 | none | optional |
| `custom` | seated, pick | `event_line` | 1 | server default | optional |

`custom` is also what an event gets when no template is named. Organizers can
save their own templates next to these.

An event also has a `series` and a `venue`. A cinema chain is one series (the
film) at many venues (the branches), with one event per showing.

## Who gets a contested place

Every rule is first come, first served. They differ in which line counts.

- **`seat_line`**: each seat has its own waitlist. A freed seat goes to the
  first person waiting for that seat, then to the first person waiting for any
  seat. If nobody waits, it is open again.
- **`event_line`**: one waitlist. Any freed place goes to whoever joined first.
  They get the seat they asked for if it is free, otherwise the first free one.
- **`no_line`**: no waitlist. Sold out means sold out, and a returned place goes
  to the next person who books.

"First" is decided under a lock on the event row, so it holds across replicas:
the time of a booking is taken once the lock is held. At most two requests per
event and replica wait for that lock with a database connection in hand; the
others wait before taking one, so a rush on one event leaves the rest of the site
responsive. Freed seats reach the waitlist through a job queue of their own.
Four rules follow from it:

1. A held seat counts as gone, for bookings and for promotions.
2. A free seat that somebody already has a claim to cannot be held or booked by
   a newcomer.
3. Cancelled bookings, released holds, expired holds and added capacity all pass
   through the same step (`settleTx`), which is the only way off a waitlist.
   Expired holds are swept every 10 seconds.
4. An edit that would rename or remove a seat somebody has, holds or waits for
   is refused.

A hold made while booking was open can still be checked out after it closes.

## Vouchers

A voucher takes a percentage or an amount off the price of one place. It works
in listed events, in every event of a series, or everywhere. It can have a total
limit, a limit per person and a validity period.

- A use is taken when the booking is made, also for a waitlisted booking, and is
  given back when the booking is cancelled.
- The voucher row is locked while it is used, so the last use goes to one person
  even when bookings for different events race for it.
- With the rule `required`, only people with a valid code can book. A 0% voucher
  works as an invitation.
- Code and value cannot change after creation. Uses, end date, events and the
  active flag can.

Each event has a **voucher sheet**: the codes that work there, how often each
was used there, the discount given, and one line per booking that used a code.
It is available as JSON and CSV.

Prices are whole numbers in the currency's minor unit. The engine records the
price and discount of a booking. It does not take payments.

## API

Admin routes need the admin session cookie.

| Route | Who | Does |
| --- | --- | --- |
| `GET /api/templates` | anyone | Built-in and saved templates |
| `PUT /api/templates/{key}`, `DELETE ...` | admin | Save or delete a template |
| `POST /api/events` | admin | Takes `template`, `rules`, `series`, `venue`, `price_minor`, `currency`, `booking_opens_at`, `booking_closes_at` |
| `PATCH /api/events/{id}` | admin | The same fields except `template`; `null` clears a time |
| `GET /api/events/{id}` | anyone | Adds `held_seats`, `taken_seats`, and `seat_waits` (people waiting per seat) |
| `POST /api/events/{id}/holds` | anyone | `{"seat"}`, returns `hold_token` and `expires_at` |
| `DELETE /api/holds/{token}` | holder | Gives the seat up |
| `POST /api/events/{id}/registrations` | anyone | `name`, `email`, and optionally `hold_token` or `seat`, `voucher_code`, `answers` |
| `POST /api/events/{id}/voucher-quote` | anyone | `{"code"}`, returns the price with the discount |
| `GET /api/events/{id}/voucher-sheet` | admin | The sheet; `?format=csv` downloads it |
| `GET`, `POST /api/vouchers`, `PATCH /api/vouchers/{id}` | admin | Manage vouchers |

`answers` maps a step key to a list: `{"snacks": ["popcorn", "drink"]}`.

## Tenants

Events, vouchers and saved templates belong to one tenant; bookings, holds and
redemptions belong to it through their event. A voucher for "all events" means
all events of its tenant, and two tenants may use the same code. Background work
(promotion, hold sweeps, mail) starts from an event id and covers all tenants.

## Looks

A look is a page template made of ten smaller ones:

| Part | Variants |
| --- | --- |
| `theme` | 10 dark, 4 light |
| `type` | 10 typefaces for titles, all with Vietnamese letters |
| `corners` | 4 |
| `layout` | list at either side, event first, list on top, two facing pages, picture at the side |
| `list` | rows, agenda, showtimes, covers, calendar, departure board, index by series |
| `header` | plain, poster, ticket, over a picture, picture with a label, playbill, big date |
| `art` | none, or one of 9 collections of pictures |
| `seats` | chairs, dots, blocks, curved rows, numbers |
| `booking`, `flow` | dialog, drawer or whole page; in steps or on one page |

`internal/registration/looks.go` lists the parts and the 14 built-in looks.
A saved look is only a choice among them plus an accent color, never CSS or
markup, so a tenant cannot put code on a page. To add a variant: extend that
list, `PARTS` in `web/src/look/look.ts` (a test compares the two), and either a
component in `parts.ts` or rules in `themes.css` and `pages.css`.

`/looks` lets anybody choose and mix looks; `/demo` lists a demo site for each.
`?look=museum` on any site previews a look without changing the site.

Events of one series share a picture. The pictures are in `web/public/art`,
with titles, artists and sources in `web/src/look/art.json`. All are public
domain works from the Cleveland Museum of Art's open access collection (CC0).
The typefaces are under the SIL Open Font License.

`PUT /look` chooses the site's look, `PUT /looks/{key}` saves one, `GET /tenant`
returns all of them with the site's choice, and `look` on an event or a template
overrides it.

## Bot runs

`api/cmd/bots` sends a crowd at a running server and checks the rules above
against what the organizer sees. It only talks to a local or `.internal`
address, creates a tenant per scenario and does not clean up, so give it a
throwaway database.

```sh
export ADMIN_PASSWORD=...            # of the copy under test
cd api
go run ./cmd/bots run -n 1000000     # each template, one after the other
go run ./cmd/bots combos -n 500      # each of the 240 rule combinations
go run ./cmd/bots replay runs/concert-1000000.json.gz
go run ./cmd/bots publish -out ../web/public/bots runs/*-1000000.json.gz
```

Every run is recorded: each request that tried to change something with its
answer, and the size of the crowd every 250 ms. `replay` sends a recording again,
in order, to a fresh event. `/demo/bots` plays the published ones.

All bots of a run are on the site at the same moment, but at most 176 of their
requests are under way at once (`-readers`, `-writers`); the others wait for
their turn, as they would behind a proxy.

## Limits

- One booking is one place. Four tickets are four bookings under one email.
- A hold belongs to whoever has its token. Holds are limited per address, not
  per person.
