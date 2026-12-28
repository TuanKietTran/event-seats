import type { PublicRegistration } from "../registrations/types";

export interface EventSummary {
  id: number;
  title: string;
  starts_at: string;
  capacity: number;
  created_at: string;
  confirmed_count: number;
  waitlisted_count: number;
  is_past: boolean;
  kind: EventKind;
  seats_per_row: number | null;
  row_labels: RowLabel | null;
  aisle_after: number | null;
  template: string;
  rules: Rules;
  flow_steps: FlowStep[];
  series: string;
  venue: string;
  price_minor: number;
  currency: string;
  booking_opens_at: string | null;
  booking_closes_at: string | null;
  /** Key of the event's own look; "" follows the site. */
  look: string;
}

/** The booking rules of an event. See docs/booking-engine.md. */
export interface Rules {
  seat_choice: "pick" | "assigned" | "";
  conflict: "seat_line" | "event_line" | "no_line";
  max_per_person: number;
  hold_minutes: number;
  voucher: "off" | "optional" | "required";
  window: "optional" | "required";
}

export interface FlowStep {
  key: string;
  title: string;
  kind: "choice" | "multi" | "text";
  required: boolean;
  options?: { id: string; label: string }[];
}

export interface EventTemplate {
  key: string;
  name: string;
  description: string;
  builtin: boolean;
  kind: EventKind;
  seats_per_row: number | null;
  row_labels: RowLabel | null;
  aisle_after: number | null;
  capacity: number;
  rules: Rules;
  flow_steps: FlowStep[];
  look: string;
}

/** Seat labels by state. Never says who. */
export interface SeatMap {
  held_seats: string[];
  taken_seats: string[];
  seat_waits: Record<string, number>;
}

export interface EventDetailResponse extends SeatMap {
  event: EventSummary;
  registrations: PublicRegistration[];
}

export type EventKind = "seated" | "general";

export type RowLabel = "letters" | "numbers";

export interface EventLayout {
  seats_per_row: number;
  row_labels: RowLabel;
  aisle_after: number;
}

export interface CreateEventPayload {
  title: string;
  starts_at: string;
  capacity: number;
  kind?: EventKind;
  seats_per_row?: number;
  row_labels?: RowLabel;
  aisle_after?: number;
  template?: string;
  series?: string;
  venue?: string;
  price_minor?: number;
  currency?: string;
  booking_opens_at?: string;
  booking_closes_at?: string;
}
