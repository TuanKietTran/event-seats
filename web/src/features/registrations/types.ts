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
}

export interface SignupNotice {
  kind: "ok" | "wait" | "err";
  text: string;
}
