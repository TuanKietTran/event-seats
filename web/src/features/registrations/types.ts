export type RegistrationStatus =
  | "requested"
  | "confirmed"
  | "waitlisted"
  | "rejected"
  | "cancelled"
  | "promoted";

export interface Registration {
  id: number;
  event_id: number;
  name: string;
  email: string;
  status: RegistrationStatus;
  seat?: string;
  wanted_seat?: string;
  answers?: Record<string, string[]>;
  price_minor: number;
  discount_minor: number;
  waitlist_position?: number;
  created_at: string;
  cancelled_at: string | null;
}

// What anonymous visitors get for every registration: that a place is taken
// or held, and the waitlist position. Never a name, email or id.
export interface PublicRegistration {
  status: RegistrationStatus;
  waitlist_position?: number;
}

export interface CancelLinkInfo {
  event_title: string;
  name: string;
  status: RegistrationStatus;
}

export interface SignupPayload {
  name: string;
  email: string;
  /** Books the seat of a hold. */
  hold_token?: string;
  /** Waits for one particular seat. */
  seat?: string;
  voucher_code?: string;
  answers?: Record<string, string[]>;
}

export interface SeatHold {
  hold_token: string;
  seat: string;
  expires_at: string;
}

export interface VoucherQuote {
  label: string;
  price_minor: number;
  discount_minor: number;
  total_minor: number;
  currency: string;
}

export interface SignupNotice {
  kind: "ok" | "wait" | "err";
  text: string;
}
