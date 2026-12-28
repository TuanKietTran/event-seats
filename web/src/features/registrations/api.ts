import { request } from "../../shared/http";
import type {
  CancelLinkInfo,
  Registration,
  SeatHold,
  SignupPayload,
  VoucherQuote,
} from "./types";

export async function signupForEvent(
  eventId: number,
  payload: SignupPayload,
): Promise<Registration> {
  return request<Registration>(`/api/events/${eventId}/registrations`, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export async function holdSeat(
  eventId: number,
  seat: string,
): Promise<SeatHold> {
  return request<SeatHold>(`/api/events/${eventId}/holds`, {
    method: "POST",
    body: JSON.stringify({ seat }),
  });
}

export async function releaseHold(token: string): Promise<void> {
  await request(`/api/holds/${encodeURIComponent(token)}`, {
    method: "DELETE",
  });
}

export async function quoteVoucher(
  eventId: number,
  code: string,
): Promise<VoucherQuote> {
  return request<VoucherQuote>(`/api/events/${eventId}/voucher-quote`, {
    method: "POST",
    body: JSON.stringify({ code }),
  });
}

export async function cancelRegistration(
  registrationId: number,
): Promise<Registration> {
  return request<Registration>(`/api/registrations/${registrationId}/cancel`, {
    method: "POST",
  });
}

// Public flow: the API always answers 202 so it cannot enumerate
// registrations; callers must not show email-specific errors.
export async function sendCancelLink(
  registrationId: number,
  email: string,
): Promise<void> {
  await request<{ status: string }>(
    `/api/registrations/${registrationId}/cancel-link`,
    {
      method: "POST",
      body: JSON.stringify({ email }),
    },
  );
}

// Public flow by event: the visitor names the event and the signup email,
// never a registration id (anonymous callers cannot see ids). Always 202.
export async function sendCancelLinkForEvent(
  eventId: number,
  email: string,
): Promise<void> {
  await request<{ status: string }>(`/api/events/${eventId}/cancel-link`, {
    method: "POST",
    body: JSON.stringify({ email }),
  });
}

export async function fetchCancelLink(
  token: string,
): Promise<CancelLinkInfo> {
  return request<CancelLinkInfo>(
    `/api/cancel-link/${encodeURIComponent(token)}`,
  );
}

export async function confirmCancelLink(token: string): Promise<Registration> {
  return request<Registration>(
    `/api/cancel-link/${encodeURIComponent(token)}/confirm`,
    { method: "POST" },
  );
}
