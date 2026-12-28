import type { EventSummary, EventTemplate } from "../features/events/types";
import { request } from "../shared/http";

export interface Voucher {
  id: number;
  code: string;
  label: string;
  kind: "percent" | "amount";
  value: number;
  currency: string;
  max_uses: number | null;
  max_per_person: number;
  valid_until: string | null;
  active: boolean;
  all_events: boolean;
  series: string;
  event_ids: number[];
  used: number;
}

export interface VoucherSheet {
  vouchers: (Voucher & { used_here: number; discount_here_minor: number })[];
  entries: {
    code: string;
    registration_id: number;
    name: string;
    seat: string | null;
    discount_minor: number;
    released_at: string | null;
  }[];
}

export function patchEvent(
  id: number,
  patch: Record<string, unknown>,
): Promise<EventSummary> {
  return request<EventSummary>(`/api/events/${id}`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

export function saveTemplate(
  template: Omit<EventTemplate, "builtin">,
): Promise<EventTemplate> {
  return request<EventTemplate>(
    `/api/templates/${encodeURIComponent(template.key)}`,
    { method: "PUT", body: JSON.stringify(template) },
  );
}

export function voucherSheetUrl(eventId: number): string {
  return `/api/events/${eventId}/voucher-sheet`;
}

export function fetchVoucherSheet(eventId: number): Promise<VoucherSheet> {
  return request<VoucherSheet>(voucherSheetUrl(eventId));
}

export function createVoucher(
  voucher: Partial<Voucher> & Pick<Voucher, "code" | "kind" | "value">,
): Promise<Voucher> {
  return request<Voucher>("/api/vouchers", {
    method: "POST",
    body: JSON.stringify(voucher),
  });
}

export function setVoucherActive(id: number, active: boolean): Promise<Voucher> {
  return request<Voucher>(`/api/vouchers/${id}`, {
    method: "PATCH",
    body: JSON.stringify({ active }),
  });
}
