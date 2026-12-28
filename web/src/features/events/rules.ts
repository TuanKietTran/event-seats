import { formatDate } from "../../shared/format";
import type { EventSummary, Rules } from "./types";

// What events did before rules existed. Copies saved for offline use by an
// older version of the app have no rules.
const PLAIN_RULES: Rules = {
  seat_choice: "pick",
  conflict: "event_line",
  max_per_person: 1,
  hold_minutes: 0,
  voucher: "off",
  window: "optional",
};

export function rulesOf(event: EventSummary): Rules {
  return event.rules ?? PLAIN_RULES;
}

export function canPickSeats(event: EventSummary): boolean {
  return event.kind === "seated" && rulesOf(event).seat_choice === "pick";
}

export interface BookingState {
  /** Whether the main button books or joins a waitlist right now. */
  open: boolean;
  label: string;
}

/** What the main booking button of an event says and whether it works. */
export function bookingState(event: EventSummary, now = Date.now()): BookingState {
  if (event.is_past) return { open: false, label: "Past" };
  if (event.booking_opens_at && now < Date.parse(event.booking_opens_at)) {
    return { open: false, label: `Opens ${formatDate(event.booking_opens_at)}` };
  }
  if (event.booking_closes_at && now >= Date.parse(event.booking_closes_at)) {
    return { open: false, label: "Booking closed" };
  }
  if (event.confirmed_count >= event.capacity) {
    return rulesOf(event).conflict === "no_line"
      ? { open: false, label: "Sold out" }
      : { open: true, label: "Join waitlist" };
  }
  if (event.kind === "general") return { open: true, label: "Reserve place" };
  return {
    open: true,
    label: canPickSeats(event) ? "Take any seat" : "Reserve seat",
  };
}

/**
 * The event a site opens on: the next one with a seat to pick right now, else
 * the next one with any place left, else simply the next one.
 */
export function openingEvent(list: EventSummary[]): EventSummary | undefined {
  const bookable = list.filter(
    (e) => bookingState(e).open && e.confirmed_count < e.capacity,
  );
  return bookable.find(canPickSeats) ?? bookable[0] ?? list[0];
}
