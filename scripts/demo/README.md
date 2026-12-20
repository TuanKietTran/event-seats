# Live demo kit (temporary, this machine only)

A throwaway demo of event-seats filling up live. It runs its own Docker
compose project (`es-demo`, own Postgres volume) with the app bound to
`127.0.0.1:18090` only. SMTP is unset, so no mail leaves the machine.
Nothing here touches production or the normal dev stack.

## Run it

```sh
scripts/demo/up.sh            # build + start, wait for health
node scripts/demo/seed.mjs    # Summer Open Air Concert (5000) + Jazz Night (60)
node scripts/demo/simulate.mjs  # ~24 people, 1 hour, concert to ~86%
node scripts/demo/watch.mjs     # visible Chromium windows
```

`up.sh` takes an optional repo dir to build from (default: this worktree),
so the manager can point it at a merged tree. The generated admin password
lives only in `$DEMO_TMP_DIR/app.env` (default `/tmp/event-seats-demo`) (mode 600);
it is never printed or committed.

## What Kyle watches

- Browser window A: http://127.0.0.1:18090 on the concert event, reloading
  every 10 seconds so the capacity meter climbs.
- Browser window B: signs up through the real UI every 30-45 seconds,
  alternating the concert form and Jazz Night (picks a free seat on the map;
  once Jazz Night is full it submits the waitlist form) and shows the
  confirmation toast.
- The `simulate.mjs` terminal prints one progress line per minute.

Jazz Night fills in the first ~10 minutes, then a dozen-plus waitlist
signups arrive spread over the hour. A few percent of confirmed people
cancel (via the admin cookie, as staff would), so seats free up and
waitlisted people get promoted.

## Knobs

- `DURATION_SECONDS` (default 3600), `TARGET` (default 0.86),
  `PEOPLE` (default 24, max requests in flight) for `simulate.mjs`.
- `WATCH_SECONDS` (default 0 = until Ctrl-C),
  `WATCH_INTERVAL_SECONDS` for `watch.mjs`.

Smoke test: `DURATION_SECONDS=120 PEOPLE=8 TARGET=0.05 node scripts/demo/simulate.mjs`
with `WATCH_SECONDS=110 node scripts/demo/watch.mjs` alongside.

## Stop / clean up

Ctrl-C the simulate and watch processes, then:

```sh
scripts/demo/down.sh
```

That removes the `es-demo` project, its volumes and image, and the whole
`demo-tmp` dir (env file, compose file, puppeteer-core, browser profile,
screenshots). Everything about this demo is temporary.
