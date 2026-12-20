import { request } from "../../shared/http";
import type {
  CreateEventPayload,
  EventDetailResponse,
  EventSummary,
} from "./types";

export async function listEvents(): Promise<EventSummary[]> {
  const res = await request<{ events: EventSummary[] }>("/api/events");
  return res.events;
}

export async function createEvent(
  payload: CreateEventPayload,
): Promise<EventSummary> {
  return request<EventSummary>("/api/events", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export async function fetchEventDetail(
  eventId: number,
): Promise<EventDetailResponse> {
  return request<EventDetailResponse>(`/api/events/${eventId}`);
}
