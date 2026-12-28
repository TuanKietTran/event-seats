// A recorded bot run, as written by `bots publish` (api/cmd/bots/publish.go).

export interface Summary {
  name: string;
  template: string;
  rules: { seat_choice: string; conflict: string; max_per_person: number; hold_minutes: number; voucher: string };
  capacity: number;
  bots: number;
  peak_live: number;
  peak_in_flight: number;
  seconds: number;
  sold_out_seconds?: number;
  looks: number;
  looks_per_second: number;
  look_p99_ms: number;
  actions: Record<string, number>;
  confirmed: number;
  waiting: number;
  cancelled: number;
  promoted: number;
  errors: number;
  broken: string[];
}

export interface Reel {
  summary: Summary;
  title: string;
  kind: "seated" | "general";
  per_row: number;
  aisle: number;
  /** [ms, what, place]; what is 0 free, 1 held, 2 booked, 3 passed on. */
  moves: [number, number, number][];
  /** [ms, bots on the site, looks so far, waiting]. */
  crowd: [number, number, number, number][];
}

export interface Moment {
  ms: number;
  places: Uint8Array;
  taken: number;
  live: number;
  looks: number;
  waiting: number;
}

/**
 * Turns a position in the playback (0 to 1) into a time in the run. Most of it
 * goes to the rush; the crowd reading "sold out" and leaving takes the rest.
 */
export function timeAt(reel: Reel, position: number): number {
  const end = reel.crowd[reel.crowd.length - 1][0];
  const rush = Math.min(end, (reel.summary.sold_out_seconds ?? 0) * 1150 + 1500);
  const share = rush === end ? 1 : 0.7;
  return position <= share
    ? (position / share) * rush
    : rush + ((position - share) / (1 - share)) * (end - rush);
}

export function momentAt(reel: Reel, ms: number): Moment {
  const places = new Uint8Array(reel.summary.capacity);
  for (const [t, what, place] of reel.moves) {
    if (t > ms) break;
    places[place] = what;
  }
  let next = reel.crowd.findIndex((f) => f[0] > ms);
  if (next < 0) next = reel.crowd.length - 1;
  const a = reel.crowd[Math.max(0, next - 1)];
  const b = reel.crowd[next];
  const part = b[0] > a[0] ? Math.min(1, (ms - a[0]) / (b[0] - a[0])) : 1;
  const between = (i: 1 | 2 | 3) => Math.round(a[i] + (b[i] - a[i]) * part);
  return {
    ms,
    places,
    taken: places.reduce((n, p) => n + (p >= 2 ? 1 : 0), 0),
    live: between(1),
    looks: between(2),
    waiting: between(3),
  };
}

const LINES: Record<string, string> = {
  seat_line: "a waitlist per seat",
  event_line: "one waitlist",
  no_line: "no waitlist",
};

/** The rules of a run in a few words. */
export function describeRules({ rules }: Summary): string {
  const seats =
    rules.seat_choice === "pick" ? "Pick a seat" : rules.seat_choice === "assigned" ? "Best free seat" : "General admission";
  const code = rules.voucher === "required" ? ", code needed" : "";
  return `${seats}, ${LINES[rules.conflict]}, ${rules.max_per_person} per person${code}`;
}
