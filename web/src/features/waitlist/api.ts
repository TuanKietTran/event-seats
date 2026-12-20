import { request } from "../../shared/http";
import type { Registration } from "../registrations/types";

export async function fetchWaitlistEntry(
  registrationId: number,
): Promise<Registration> {
  return request<Registration>(`/api/registrations/${registrationId}`);
}

export async function cancelWaitlistEntry(
  registrationId: number,
): Promise<Registration> {
  return request<Registration>(`/api/registrations/${registrationId}/cancel`, {
    method: "POST",
  });
}
