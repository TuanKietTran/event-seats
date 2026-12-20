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
}

export interface EventDetailResponse {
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
}
