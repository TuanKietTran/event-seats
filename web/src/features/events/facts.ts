import { formatDate, formatMoney } from "../../shared/format";
import { dateParts } from "./dates";
import type { EventSummary } from "./types";

/** "12 left", "Full, 3 waiting", or nothing for past events. */
export function leftLabel(e: EventSummary): string {
  if (e.is_past) return "";
  const n = e.capacity - e.confirmed_count;
  if (n > 0) return `${n} left`;
  return e.waitlisted_count > 0 ? `Full, ${e.waitlisted_count} waiting` : "Full";
}

/** What the larger headers list about an event, as name and value. */
export function factsOf(e: EventSummary): [string, string][] {
  const at = dateParts(e.starts_at);
  const left = e.capacity - e.confirmed_count;
  const out: [string, string][] = [
    ["Date", `${at.weekday} ${at.day} ${at.month}`],
    ["Starts", at.time],
  ];
  if (e.venue) out.push(["Venue", e.venue]);
  if (e.price_minor > 0) out.push(["Price", formatMoney(e.price_minor, e.currency)]);
  if (e.is_past) out.push(["Status", "Past"]);
  else out.push(["Available", left > 0 ? `${left} of ${e.capacity}` : "Sold out"]);
  if (e.waitlisted_count > 0) out.push(["Waiting", String(e.waitlisted_count)]);
  if (e.booking_closes_at && !e.is_past) out.push(["Book until", formatDate(e.booking_closes_at)]);
  return out;
}

/** The programme as the lists show it: what is coming, and what is over. */
export function sectionsOf(events: EventSummary[]) {
  return [
    { past: false, events: events.filter((e) => !e.is_past) },
    { past: true, events: events.filter((e) => e.is_past) },
  ].filter((s) => s.events.length > 0);
}
