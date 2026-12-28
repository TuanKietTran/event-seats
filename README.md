# event-seats

Events with a capacity. People sign up with a name and an email, get a confirmed
seat while capacity lasts, and a waitlist position once it is full. Cancelling a
seat promotes the first person on the waitlist.

> **Status: runnable end to end.** The API, River workers, embedded Vue 3 web UI,
> tests, and local container/Compose/Kubernetes verifications are in place. See
> [Not done / next](#not-done--next) for remaining production items.

Events are created from ten booking templates (concert, cinema, theatre, match
day, festival, workshop and more). Each one sets who picks the seat, who gets a contested place, limits,
holds, booking windows and vouchers. See [docs/booking-engine.md](docs/booking-engine.md).

Crowds of up to a million bots have been sent at a copy of every template. The
recordings play at `/demo/bots`; [docs/booking-engine.md](docs/booking-engine.md#bot-runs)
says how to run them.

## Stack

- **API:** Go, chi, pgx/v5, goose (embedded migrations), `log/slog`
- **Queue:** River on the same Postgres (no extra service)
- **Web:** Vue 3, Vite, TypeScript in `/web`, embedded and served by the single Go binary
- **Run/deploy:** `Dockerfile`, `docker-compose.yml`, `render.yaml`, Kubernetes
  manifests under `deploy/k8s`

## Setup / run

### Container stack (recommended)

```sh
docker compose up --build
```

Starts Postgres 16 and the single-binary app on `http://localhost:8080` with the
Vue UI embedded. Migrations (app schema + River tables) run automatically at
start-up.

The compose stack also adds demo events, bookings and vouchers that are missing.
Start with `SEED_DEMO=false docker compose up --build` for an empty install.

### Local development

Needs Go (see `api/go.mod`), Node (see `.nvmrc`), and Docker or Podman (or an
already reachable `DATABASE_URL`). Frontend dependencies are installed
automatically via `npm ci` whenever `web/package-lock.json` changes.

```sh
make dev     # starts local Postgres (127.0.0.1:15432) if needed, Go API (:8080), and Vite (:5173); Ctrl-C stops both
make build   # builds web/dist, embeds it into api/internal/webui/dist, and builds bin/event-seats
make lint    # Go gofmt + go vet, web ESLint + vue-tsc (same targets as CI)
make test    # Go tests with -race (set DATABASE_URL to include Postgres tests)
```

Run `make db-down` to remove the local dev Postgres container (`event-seats-dev-db`).

### API endpoints

- `GET /api/health` — database and River queue readiness
- `GET /api/events` — list events with confirmed/waitlisted counts
- `POST /api/events` — create an event (`title`, `starts_at`, `capacity`, and optionally a `template` with its rules)
- `GET /api/events/{eventID}` — event details. Anonymous callers get each active registration as `{status, waitlist_position}` only: no id, and `name`/`email` are always empty strings (kept only so browser tabs running the old web bundle keep rendering). An admin session gets the full records.
- `POST /api/events/{eventID}/registrations` — sign up (`name`, `email`, and optionally a held or wanted seat, a voucher code and answers)
- templates, seat holds and vouchers: see [docs/booking-engine.md](docs/booking-engine.md#api)
- `GET /api/registrations/{registrationID}` — one registration. Needs the `X-Registration-Token` header with the `access_token` returned once by signup (or an admin session); anything else answers `404` so ids cannot be probed. Registrations created before the token existed are admin-only.
- `POST /api/events/{eventID}/cancel-link` — `{"email"}`: emails a one-time cancel link to the stored address of the matching active registration; always `202`.
- `POST /api/registrations/{registrationID}/cancel` — idempotent cancel; frees confirmed seats via `seat.released`

### Admin login

Admin writes (`POST /api/events`, `PATCH /api/events/{eventID}`) require an
admin session cookie.

- Set `ADMIN_PASSWORD`, or `ADMIN_PASSWORD_FILE` pointing at a file whose
  trimmed contents are the password (for mounted secrets). Never commit a
  real secret.
- Optional `SESSION_SECRET`; when unset the cookie signing key is derived as
  `sha256("event-seats-session:"+password)`.
- `COOKIE_SECURE=auto|true|false` (default `auto`): `Secure` is set when the
  request is over TLS or `X-Forwarded-Proto: https`.
- With no password configured admin is disabled: `POST /api/admin/login`
  answers `503 {"error":"admin_disabled"}` and protected routes answer `401`.
- `POST /api/admin/login {"password":...}` → `204` + `es_admin` cookie
  (HttpOnly, SameSite=Strict, 8h); wrong password → `401`; more than 5 failed
  attempts per minute per client IP → `429`. `POST /api/admin/logout` expires
  the cookie. `GET /api/admin/session` → `{"admin":true}` or `401`.

### Tenants

One server can host several organizers. Each has its own events, vouchers, saved
templates and admin password at `/t/<slug>` (admin at `/t/<slug>/admin`). The
site at the root address is the main tenant.

- The site owner, who signs in with `ADMIN_PASSWORD`, creates, pauses and
  resets tenants under `/admin/tenants` and may manage every tenant.
- A tenant's session is valid for that tenant only, and a new password ends it.
- The API is the same for everyone: `/api/...` for the main site,
  `/api/t/<slug>/...` for a tenant. An id of another tenant answers 404.

Requests get a store bound to one tenant, and event lookups and locks filter by
it, so a handler cannot reach across by accident. The demo tenants
`harbour-hall`, `lantern-cinemas` and `north-studio` have no password until the
owner sets one.

### Looks

A look is a page template made of smaller ones: colors, title typeface and
corners (the base theme), page layout and event list, then event header, seat
map, pictures, where booking opens and whether its steps come one at a time.
Fourteen looks ship with the app: `/looks` is a bench to choose and mix them,
`/demo` lists the demo sites that use them. Under `/admin/look` an organizer
picks one, changes any part next to a live preview and saves the mix as their own.
An event, or an event template, can name its own look; the page layout always
stays the site's.

The pictures are public domain works from the Cleveland Museum of Art's open
access collection (CC0); `web/src/look/art.json` credits each one.

## Anonymous cancel links

Attendees who signed up without an account cannot log in, so cancelling is
link-only: the API emails a one-time link instead of accepting an anonymous
cancel call.

Endpoints:

| Method | Path | Who | Behavior |
| ------ | ---- | --- | -------- |
| POST | `/api/registrations/{id}/cancel` | admin cookie | direct cancel |
| POST | `/api/registrations/{id}/cancel-link` | anonymous | always `202`; emails the link when the supplied email matches the stored address (case-insensitive); at most 3 links per registration per hour |
| GET | `/api/cancel-link/{token}` | anonymous | link preview; does not consume the token |
| POST | `/api/cancel-link/{token}/confirm` | anonymous | consumes the token, cancels the registration and promotes the waitlist exactly like a direct cancel; a second use returns `410` |

Only the SHA-256 hash of the token is stored, tokens expire after
`CANCEL_LINK_TTL`, and mail is sent to the stored address only.

Environment:

| Variable | Meaning |
| -------- | ------- |
| `SMTP_URL` | SMTP URL for sending mail; when unset, mail is disabled and links are only logged nowhere (the request still answers `202`) |
| `MAIL_FROM` | From address for cancel-link mail |
| `PUBLIC_BASE_URL` | Base URL used to build the emailed link (default `http://localhost:8080`) |
| `CANCEL_LINK_TTL` | Link lifetime, e.g. `1h` (default `1h`) |

Anonymous cancel is link-only: `POST /api/registrations/{id}/cancel` requires
the admin session cookie.

### Smoke tests

`api/internal/smoke` is an end-to-end test of a running server: health, the
anonymous/admin boundary, what the public can see (no names, emails or ids),
the one-time emailed cancel link and signed-in cancel. The same steps run two
ways:

- `go test ./...` runs them in-process against the real router and the test
  Postgres (`DATABASE_URL`), with an in-memory mailbox.
- `make smoke` runs them against a deployed instance, configured only by the
  environment: `SMOKE_BASE_URL` (required), `SMOKE_ADMIN_PASSWORD` (admin
  steps), `SMOKE_WRITE=1` (also creates one small event and a few
  registrations; there is no delete API) and `SMOKE_MAILPIT_URL` /
  `SMOKE_MAILPIT_USER` / `SMOKE_MAILPIT_PASS` (a Mailpit API that receives the
  server's mail, for the emailed-link steps). Without a password and
  `SMOKE_WRITE` it is read-only. The manual "smoke" workflow runs the same
  thing from GitHub Actions.

## Data model

- `events`: title, start, capacity, seat layout, the template it came from and its
  own copy of the booking rules, price and booking window
- `registrations`: one booked, waiting or cancelled place, with its seat, answers,
  price and discount. One booked registration per seat (partial unique index)
- `seat_holds`: seats reserved during checkout; only the hash of the token is stored
- `event_templates`: templates saved by organizers
- `vouchers`, `voucher_events`, `voucher_redemptions`: codes, where they work, who
  used them

Registration states and the transitions the code allows:

```mermaid
stateDiagram-v2
    [*] --> requested: Signup
    requested --> confirmed: seat free
    requested --> waitlisted: event full
    requested --> rejected: past event or per-person limit
    confirmed --> cancelled: Cancel (enqueues seat.released)
    waitlisted --> cancelled: Cancel
    waitlisted --> promoted: PromoteNext (seat.released)
    promoted --> confirmed: PromoteNext (enqueues registration.promoted)
    rejected --> [*]
    cancelled --> [*]
```

## Decisions and trade-offs

The signup and cancel flows are written as small sagas, with every step
idempotent on the registration id:

- **Signup:** lock the event row, validate the event, the per-person limit, the
  answers and the voucher, then reserve a seat in one transaction (confirmed if
  there is room, otherwise waitlisted if the event keeps a waitlist). The reservation is the pivot
  and is never rolled back. A `registration.notify` job is enqueued in the same
  transaction.
- **Cancel:** lock the event row, write the cancellation and (when
  a confirmed seat is released) a `seat.released` job in one transaction (outbox
  pattern). The worker promotes the person the event's conflict rule picks
  (first in by `created_at, id` in the line that counts) through `waitlisted ->
  promoted -> confirmed` and enqueues `registration.promoted` in the same transaction. If
  the event is past or nobody waits, the seat is left open.
- Notification jobs retry with backoff and are discarded after the last attempt;
  the seat or promotion is kept.

Invariants: confirmed registrations plus live holds never exceed capacity, no seat
is given twice, every line is FIFO, and a person never has more active
registrations than the event allows.

## Tests and why

Database tests run against a real Postgres (they skip without `DATABASE_URL`)
because the behaviour that matters is locking and ordering:

- `TestStateTransitions` — exhaustive check of the registration state transition table
- `TestSignupCapacityAndValidation` — capacity boundary, waitlist positions, duplicate email, unknown and past events
- `TestConcurrentSignupsRespectCapacity` — concurrent signups never exceed event capacity
- `TestCancelIdempotency` — repeated cancellation is a no-op and emits only one `seat.released` job
- `TestConflictRuleDecidesWhoGetsAFreedSeat` — the same story under both waitlist rules
- `TestNothingIsOversoldUnderMixedLoad` — holds, bookings and cancellations at once never give a seat twice or leave one idle while people wait
- `TestVouchers` — twenty people race for five uses across two events; cancelling gives a use back
- `TestFIFOPromotionViaQueue` — end-to-end cancel -> River `seat.released` -> FIFO promotion -> `registration.promoted` plus past-event compensation

```sh
make lint    # Go gofmt + go vet, web ESLint + vue-tsc
make test    # Go tests with -race (set DATABASE_URL to run Postgres tests)
make build   # build web UI, embed it, and build bin/event-seats
```

## Not done / next

- Replace simulated log notifications in `registration.notify` and
  `registration.promoted` workers with a real email provider
- Deploy to a remote cloud target (with managed Postgres, HTTPS ingress, and
  durable storage instead of `emptyDir` in `deploy/k8s`)
- Smoke-test `deploy/k8s` against a full Kubernetes cluster (manifests are
  validated with `kubectl kustomize` + `kubeconform -strict`, and the app
  deployment/ConfigMap were verified locally with `podman kube play`)
