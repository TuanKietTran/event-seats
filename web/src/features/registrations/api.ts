import { request } from "../../shared/http";
import type { Registration, SignupPayload } from "./types";

export async function signupForEvent(
  eventId: number,
  payload: SignupPayload,
): Promise<Registration> {
  return request<Registration>(`/api/events/${eventId}/registrations`, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export async function cancelRegistration(
  registrationId: number,
): Promise<Registration> {
  return request<Registration>(`/api/registrations/${registrationId}/cancel`, {
    method: "POST",
  });
}
