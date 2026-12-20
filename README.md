# event-seats

Events with a capacity. People sign up with a name and an email, get a confirmed
seat while capacity lasts, and a waitlist position once it is full. Cancelling a
seat promotes the first person on the waitlist.

> **Status: runnable end to end.** The API, River workers, embedded Vue 3 web UI,
> tests, and local container/Compose/Kubernetes verifications are in place. See
> [Not done / next](#not-done--next) for remaining production items.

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
- `POST /api/events` — create an event (`title`, `starts_at`, `capacity`)
- `GET /api/events/{eventID}` — event details and registrations (with FIFO waitlist positions)
- `POST /api/events/{eventID}/registrations` — sign up (`name`, `email`)
- `GET /api/registrations/{registrationID}` — inspect a single registration
- `POST /api/registrations/{registrationID}/cancel` — idempotent cancel; frees confirmed seats via `seat.released`

## Data model

- `events(id, title, starts_at, capacity > 0, created_at)`
- `registrations(id, event_id, name, email, status, created_at, cancelled_at)`
- one active registration per email per event (partial unique index on
  `event_id, lower(email)` where `status IN ('confirmed', 'waitlisted', 'promoted')`)

Registration states and the transitions the code allows:

```mermaid
stateDiagram-v2
    [*] --> requested: Signup
    requested --> confirmed: seat free
    requested --> waitlisted: event full
    requested --> rejected: past event or duplicate email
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

- **Signup:** lock the event row `FOR UPDATE`, validate the event and active
  email uniqueness, then reserve a seat in one transaction (confirmed if there
  is room, waitlisted with a position otherwise). The reservation is the pivot
  and is never rolled back. A `registration.notify` job is enqueued in the same
  transaction.
- **Cancel:** lock the event row `FOR UPDATE`, write the cancellation and (when
  a confirmed seat is released) a `seat.released` job in one transaction (outbox
  pattern). The worker promotes the first waitlisted person (`FOR UPDATE SKIP
  LOCKED LIMIT 1`, first in by `created_at, id`) through `waitlisted -> promoted
  -> confirmed` and enqueues `registration.promoted` in the same transaction. If
  the event is past or nobody waits, the seat is left open.
- Notification jobs retry with backoff and are discarded after the last attempt;
  the seat or promotion is kept.

Invariants: confirmed registrations never exceed capacity, the waitlist is FIFO,
and a person holds at most one active registration per event.

## Tests and why

Database tests run against a real Postgres (they skip without `DATABASE_URL`)
because the behaviour that matters is locking and ordering:

- `TestStateTransitions` — exhaustive check of the registration state transition table
- `TestSignupCapacityAndValidation` — capacity boundary, waitlist positions, duplicate email, unknown and past events
- `TestConcurrentSignupsRespectCapacity` — concurrent signups never exceed event capacity
- `TestCancelIdempotency` — repeated cancellation is a no-op and emits only one `seat.released` job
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
