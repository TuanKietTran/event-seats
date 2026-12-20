import type { EventSummary } from "../features/events/types";
import { formatDate } from "../shared/format";

export function eventDateLine(event: EventSummary): string {
  return formatDate(event.starts_at);
}

export function eventStatusLine(event: EventSummary): string {
  const kindLabel = event.kind === "general" ? "General admission" : "Seated";
  const counts = `${event.confirmed_count}/${event.capacity}`;
  const waiting =
    event.waitlisted_count > 0 ? ` · ${event.waitlisted_count} waiting` : "";
  return `${kindLabel} · ${counts}${waiting}`;
}